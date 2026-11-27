package atsc1

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/k-danil/go-astits/v3/descriptor"
	"github.com/k-danil/go-astits/v3/psi"
	"github.com/k-danil/go-astits/v3/ts"
)

const (
	tablePAT  = 0x00
	tableCAT  = 0x01
	tablePMT  = 0x02
	tableMGT  = 0xc7
	tableTVCT = 0xc8
)

var tableNames = map[uint8]string{
	tablePAT: "PAT", tableCAT: "CAT", tablePMT: "PMT", tableMGT: "MGT",
	tableTVCT: "TVCT", 0xc9: "CVCT", 0xca: "RRT", 0xcb: "EIT", 0xcc: "ETT",
	0xcd: "STT", 0xd3: "DCCT", 0xd4: "DCCSCT",
}

// sectionBuffer assembles long sections, including sections split over
// packets and a pointer field that finishes one section before the next.
type sectionBuffer struct {
	data []byte
}

func (s *sectionBuffer) reset() { s.data = s.data[:0] }

func (s *sectionBuffer) feed(start bool, payload []byte, emit func([]byte)) {
	if !start {
		if len(s.data) != 0 {
			s.consume(payload, emit)
		}
		return
	}
	pointer := int(payload[0])
	payload = payload[1:]
	if pointer > len(payload) {
		s.reset()
		return
	}
	if len(s.data) != 0 {
		s.consume(payload[:pointer], emit)
	}
	s.reset()
	for payload = payload[pointer:]; len(payload) != 0 && payload[0] != 0xff; {
		payload = s.consume(payload, emit)
	}
}

// consume finishes at most one section and returns bytes after it.
func (s *sectionBuffer) consume(data []byte, emit func([]byte)) []byte {
	if len(s.data) < 3 {
		n := min(3-len(s.data), len(data))
		s.data = append(s.data, data[:n]...)
		data = data[n:]
		if len(s.data) < 3 {
			return nil
		}
	}
	length := 3 + int(binary.BigEndian.Uint16(s.data[1:])&0x0fff)
	n := min(length-len(s.data), len(data))
	s.data = append(s.data, data[:n]...)
	if len(s.data) != length {
		return nil
	}
	emit(s.data)
	s.reset()
	return data[n:]
}

type sectionKey struct {
	pid, extension uint16
	id, number     uint8
}

type programMap struct {
	pid, pcrPID uint16
	streams     []Stream
}

func (a *analyzer) readSection(pid uint16, data []byte) {
	id := data[0]
	name, known := tableNames[id]
	if !known || len(data) < 12 || data[1]&0x80 == 0 {
		return
	}
	stats := a.tables[id]
	if stats == nil {
		stats = &Table{ID: id, Name: name}
		a.tables[id] = stats
	}
	if ts.ComputeCRC32(data) != 0 {
		stats.CRCFailures++
		a.snapshot.CRCFailures++
		return
	}
	stats.Sections++
	if data[5]&1 == 0 {
		return // announced for future use
	}
	switch id {
	case tablePAT, tablePMT, tableMGT, tableTVCT:
	default:
		return
	}
	extension := binary.BigEndian.Uint16(data[3:])
	key := sectionKey{pid: pid, extension: extension, id: id, number: data[6]}
	crc := binary.BigEndian.Uint32(data[len(data)-4:])
	if prev, ok := a.sections[key]; ok && prev == crc {
		return
	}
	a.sections[key] = crc
	version := (data[5] >> 1) & 0x1f
	switch id {
	case tablePAT, tablePMT:
		a.readProgramTable(pid, data, version)
	case tableMGT:
		if pid == psipPID {
			a.readMGT(data[8 : len(data)-4])
		}
	case tableTVCT:
		if pid == psipPID {
			a.readTVCT(extension, version, data[8:len(data)-4])
		}
	}
}

func (a *analyzer) readProgramTable(pid uint16, data []byte, version uint8) {
	// psi.Parse expects the pointer field at the start of a section unit.
	unit, err := psi.Parse(append([]byte{0}, data...))
	if err != nil || len(unit.Sections) != 1 || unit.Sections[0].Syntax == nil {
		return
	}
	switch table := unit.Sections[0].Syntax.Data.(type) {
	case *psi.PAT:
		if pid != 0 {
			return
		}
		if a.snapshot.TSID != table.TransportStreamID || a.snapshot.PATVersion != version {
			clear(a.pat)
			clear(a.patPIDs)
		}
		a.snapshot.TSID, a.snapshot.PATVersion = table.TransportStreamID, version
		for _, program := range table.Programs {
			if program.ProgramNumber != 0 {
				a.pat[program.ProgramNumber] = program.ProgramMapID
				a.patPIDs[program.ProgramMapID] = true
			}
		}
	case *psi.PMT:
		if wanted, ok := a.pat[table.ProgramNumber]; !ok || pid != wanted {
			return
		}
		pmt := programMap{pid: pid, pcrPID: table.PCRPID}
		for _, es := range table.ElementaryStreams {
			stream := Stream{PID: es.ElementaryPID, Type: uint8(es.StreamType), Codec: es.StreamType.String()}
			for _, d := range es.ElementaryStreamDescriptors {
				if iso, ok := d.(*descriptor.ISO639LanguageAndAudioType); ok {
					for _, item := range iso.Items {
						if lang := languageCode(item.Language[:]); lang != "" {
							stream.Languages = append(stream.Languages, lang)
						}
					}
				} else if d.Tag() == 0x86 { // ATSC caption_service_descriptor
					stream.Captions = readCaptions(d.Append(nil)[2:])
				}
			}
			pmt.streams = append(pmt.streams, stream)
			switch es.StreamType {
			case psi.StreamTypeMPEG2Video, psi.StreamTypeAC3Audio:
				if probe := a.media[stream.PID]; probe == nil || probe.streamType != es.StreamType {
					a.media[stream.PID] = &mediaProbe{streamType: es.StreamType}
				}
			}
		}
		a.pmts[table.ProgramNumber] = pmt
	}
}

func readCaptions(data []byte) []Caption {
	if len(data) < 1 {
		return nil
	}
	var captions []Caption
	for n, entry := data[0]&31, data[1:]; n > 0 && len(entry) >= 6; n, entry = n-1, entry[6:] {
		caption := Caption{Language: languageCode(entry[:3]), Digital: entry[3]&0x80 != 0}
		if caption.Digital {
			caption.Number = entry[3] & 0x3f
		} else {
			caption.Number = (entry[3] & 1) + 1
		}
		captions = append(captions, caption)
	}
	return captions
}

// readMGT discovers the PIDs for additional PSIP tables. EIT and ETT
// instances are labeled with their guide window when the MGT identifies it.
func (a *analyzer) readMGT(data []byte) {
	if len(data) < 3 || data[0] != 0 {
		return
	}
	count := binary.BigEndian.Uint16(data[1:])
	data = data[3:]
	pids := make(map[uint16]string)
	for range count {
		if len(data) < 11 {
			return
		}
		kind := binary.BigEndian.Uint16(data)
		pid := binary.BigEndian.Uint16(data[2:]) & 0x1fff
		size := 11 + int(binary.BigEndian.Uint16(data[9:])&0x0fff)
		if size > len(data) {
			return
		}
		if pid != psipPID && pid != nullPID {
			switch {
			case kind >= 0x100 && kind < 0x180:
				pids[pid] = fmt.Sprintf("EIT-%d", kind-0x100)
			case kind >= 0x200 && kind < 0x280:
				pids[pid] = fmt.Sprintf("ETT-%d", kind-0x200)
			case kind == 4:
				pids[pid] = "Channel ETT"
			default:
				pids[pid] = "ATSC PSIP"
			}
		}
		data = data[size:]
	}
	a.guidePIDs = pids
}

type channel struct {
	number, name string
	sourceID     uint16
	languages    map[uint16]string
}

// readTVCT decodes the terrestrial channel records and their service
// location descriptors (ATSC A/65, sections 6.3 and 6.9).
func (a *analyzer) readTVCT(tsid uint16, version uint8, data []byte) {
	if len(data) < 2 || data[0] != 0 {
		return
	}
	if a.vctTSID != tsid || a.vctVersion != version {
		clear(a.channels)
		a.vctTSID, a.vctVersion = tsid, version
	}
	for n, entry := data[1], data[2:]; n > 0 && len(entry) >= 32; n-- {
		size := 32 + int(binary.BigEndian.Uint16(entry[30:])&0x03ff)
		if size > len(entry) {
			return
		}
		program := binary.BigEndian.Uint16(entry[24:])
		if program != 0 && binary.BigEndian.Uint16(entry[22:]) == tsid {
			var shortName [7]uint16
			for i := range shortName {
				shortName[i] = binary.BigEndian.Uint16(entry[2*i:])
			}
			major := binary.BigEndian.Uint16(entry[14:]) >> 2 & 0x03ff
			minor := binary.BigEndian.Uint16(entry[15:]) & 0x03ff
			a.channels[program] = channel{
				number:    strconv.Itoa(int(major)) + "." + strconv.Itoa(int(minor)),
				name:      strings.TrimRight(string(utf16.Decode(shortName[:])), "\x00 "),
				sourceID:  binary.BigEndian.Uint16(entry[28:]),
				languages: serviceLanguages(entry[32:size]),
			}
		}
		entry = entry[size:]
	}
}

func serviceLanguages(descriptors []byte) map[uint16]string {
	for len(descriptors) >= 2 {
		size := 2 + int(descriptors[1])
		if size > len(descriptors) {
			break
		}
		if descriptors[0] == 0xa1 && size >= 5 {
			languages := make(map[uint16]string)
			for n, es := descriptors[4], descriptors[5:size]; n > 0 && len(es) >= 6; n, es = n-1, es[6:] {
				if lang := languageCode(es[3:6]); lang != "" {
					languages[binary.BigEndian.Uint16(es[1:3])&0x1fff] = lang
				}
			}
			return languages
		}
		descriptors = descriptors[size:]
	}
	return nil
}

func languageCode(data []byte) string {
	for _, b := range data {
		if b < 'a' || b > 'z' {
			return ""
		}
	}
	return string(data)
}
