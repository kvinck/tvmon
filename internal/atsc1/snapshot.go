// Package atsc1 analyzes a sample of an ATSC 1.0 MPEG transport stream.
package atsc1

import (
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"slices"
	"time"

	"github.com/k-danil/go-astits/v3/ts"
)

const (
	nullPID = 0x1fff
	psipPID = 0x1ffb
)

type Snapshot struct {
	Captured         time.Time `json:"captured"`
	TSID             uint16    `json:"tsid"`
	PATVersion       uint8     `json:"patVersion"`
	Programs         []Program `json:"programs"`
	PIDs             []PID     `json:"pids"`
	Tables           []Table   `json:"tables"`
	Packets          int64     `json:"packets"`
	Bitrate          int64     `json:"bitrate"` // bits per second, zero without a usable PCR clock
	ContinuityErrors int       `json:"continuityErrors"`
	TransportErrors  int       `json:"transportErrors"`
	CRCFailures      int       `json:"crcFailures"`
}

type Program struct {
	Number   uint16   `json:"number"`
	Channel  string   `json:"channel,omitempty"`
	Name     string   `json:"name,omitempty"`
	SourceID *uint16  `json:"sourceId,omitempty"`
	PMTPID   uint16   `json:"pmtPid"`
	PCRPID   *uint16  `json:"pcrPid,omitempty"`
	Streams  []Stream `json:"streams"`
	Packets  int64    `json:"packets"`
}

type Stream struct {
	PID       uint16    `json:"pid"`
	Type      uint8     `json:"type"`
	Codec     string    `json:"codec"`
	Languages []string  `json:"languages,omitempty"`
	Captions  []Caption `json:"captions,omitempty"`
	Video     *Video    `json:"video,omitempty"`
	Audio     *Audio    `json:"audio,omitempty"`
}

type Caption struct {
	Language string `json:"language"`
	Digital  bool   `json:"digital"`
	Number   uint8  `json:"number"` // CEA-708 service number or CEA-608 field (1 or 2)
}

type PID struct {
	ID      uint16 `json:"id"`
	Label   string `json:"label,omitempty"`
	Packets int64  `json:"packets"`
}

type Table struct {
	ID          uint8  `json:"id"`
	Name        string `json:"name"`
	Sections    int    `json:"sections"` // valid sections, including repetitions
	CRCFailures int    `json:"crcFailures"`
}

type analyzer struct {
	snapshot   Snapshot
	pids       map[uint16]*pidState
	tables     map[uint8]*Table
	pat        map[uint16]uint16 // program number -> PMT PID
	patPIDs    map[uint16]bool
	pmts       map[uint16]programMap
	guidePIDs  map[uint16]string
	channels   map[uint16]channel
	vctTSID    uint16
	vctVersion uint8
	sections   map[sectionKey]uint32
	media      map[uint16]*mediaProbe
}

type pidState struct {
	PID
	hasCounter bool
	counter    uint8
	lastPacket []byte
	repeated   bool
	section    sectionBuffer
	clock      pcrClock
}

// Analyze reports the programs in the current PAT and counts bandwidth and
// errors in the packets delivered by the tuner. Incomplete final sections are
// expected at the end of a sample.
func Analyze(ctx context.Context, r io.Reader, captured time.Time) (Snapshot, error) {
	a := analyzer{
		snapshot: Snapshot{Captured: captured},
		pids:     make(map[uint16]*pidState), tables: make(map[uint8]*Table),
		pat: make(map[uint16]uint16), patPIDs: make(map[uint16]bool), pmts: make(map[uint16]programMap),
		guidePIDs: make(map[uint16]string), channels: make(map[uint16]channel),
		sections: make(map[sectionKey]uint32), media: make(map[uint16]*mediaProbe),
	}
	reader, err := ts.NewPacketBuffer(ctx, r, ts.PacketBufferConfig{
		PacketSize: ts.PacketSize, ZeroCopyBatch: 64, SkipErrLimit: 16,
	})
	if err != nil {
		return Snapshot{}, err
	}
	var packet ts.Packet
	for {
		err := reader.Next(&packet)
		if errors.Is(err, ts.ErrNoMorePackets) {
			break
		}
		if err != nil {
			return Snapshot{}, err
		}
		a.readPacket(&packet)
	}
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	if len(a.pat) == 0 {
		return Snapshot{}, errors.New("no programs found in the ATSC 1.0 transport stream")
	}
	return a.finish(), nil
}

func (a *analyzer) readPacket(packet *ts.Packet) {
	h := packet.Header
	state := a.pids[h.PID]
	if state == nil {
		state = &pidState{PID: PID{ID: h.PID}}
		a.pids[h.PID] = state
	}
	state.Packets++
	a.snapshot.Packets++
	probe := a.media[h.PID]
	if h.TransportErrorIndicator {
		a.snapshot.TransportErrors++
		state.clearPayload(probe)
		state.clock.reset()
		return
	}
	if h.PID == nullPID {
		return
	}
	af := packet.AdaptationField
	if state.hasCounter && h.HasPayload && h.ContinuityCounter == state.counter &&
		!state.repeated && state.duplicates(packet) {
		state.repeated = true
		return
	}
	if h.HasAdaptationField && af.DiscontinuityIndicator {
		state.clearPayload(probe)
		state.clock.reset()
	}
	if state.hasCounter {
		expected := state.counter
		if h.HasPayload {
			expected = (expected + 1) & 15
		}
		if h.ContinuityCounter != expected {
			a.snapshot.ContinuityErrors++
			state.clearPayload(probe)
		}
	}
	state.hasCounter, state.counter = true, h.ContinuityCounter
	state.repeated = false
	if h.HasAdaptationField && af.HasPCR {
		state.clock.observe(af.PCR, packet.Offset)
	}
	if !h.HasPayload {
		state.lastPacket = state.lastPacket[:0]
		return
	}
	state.lastPacket = append(state.lastPacket[:0], packet.Raw()...)
	if h.TransportScramblingControl != 0 || len(packet.Payload) == 0 {
		state.section.reset()
		if probe != nil {
			probe.reset()
		}
		return
	}
	if h.PID == 0 || h.PID == 1 || h.PID == psipPID || a.patPIDs[h.PID] || a.guidePIDs[h.PID] != "" {
		state.section.feed(h.PayloadUnitStartIndicator, packet.Payload, func(section []byte) {
			a.readSection(h.PID, section)
		})
	} else if probe != nil {
		probe.feed(h.PayloadUnitStartIndicator, packet.Payload)
	}
}

func (p *pidState) duplicates(packet *ts.Packet) bool {
	data := packet.Raw()
	if bytes.Equal(p.lastPacket, data) {
		return true
	}
	// A single duplicate may carry a different PCR. When present, its
	// six bytes follow the four-byte header, adaptation length and flags.
	return packet.Header.HasAdaptationField && packet.AdaptationField.HasPCR &&
		len(p.lastPacket) >= 12 && len(data) >= 12 &&
		bytes.Equal(p.lastPacket[:6], data[:6]) && bytes.Equal(p.lastPacket[12:], data[12:])
}

func (p *pidState) clearPayload(probe *mediaProbe) {
	p.hasCounter = false
	p.lastPacket = p.lastPacket[:0]
	p.section.reset()
	if probe != nil {
		probe.reset()
	}
}

type pcrClock struct {
	active                  bool
	first, last             ts.ClockReference
	firstOffset, lastOffset int64
	bestTicks               ts.ClockReference
	bestBytes               int64
}

func (c *pcrClock) reset() { c.active = false }

func (c *pcrClock) observe(clock ts.ClockReference, offset int64) {
	if !c.active || clock.Diff(c.last) <= 0 || clock.Diff(c.last) > ts.ClockHz {
		c.active, c.first, c.firstOffset = true, clock, offset
	}
	c.last, c.lastOffset = clock, offset
	if span := c.last.Diff(c.first); span > c.bestTicks {
		c.bestTicks, c.bestBytes = span, c.lastOffset-c.firstOffset
	}
}

func (a *analyzer) finish() Snapshot {
	s := a.snapshot
	s.Programs = make([]Program, 0, len(a.pat))
	s.PIDs = make([]PID, 0, len(a.pids))
	s.Tables = make([]Table, 0, len(a.tables))

	labels := map[uint16]string{0: "PAT", 1: "CAT", psipPID: "ATSC PSIP", nullPID: "Null packets"}
	maps.Copy(labels, a.guidePIDs)
	var best pcrClock
	for _, number := range slices.Sorted(maps.Keys(a.pat)) {
		p := Program{Number: number, PMTPID: a.pat[number], Streams: []Stream{}}
		if ch, ok := a.channels[number]; ok && a.vctTSID == s.TSID {
			p.Channel, p.Name, p.SourceID = ch.number, ch.name, &ch.sourceID
		}
		labels[p.PMTPID] = "PMT"
		pids := map[uint16]bool{p.PMTPID: true}
		if pmt, ok := a.pmts[number]; ok && pmt.pid == p.PMTPID {
			if pmt.pcrPID != nullPID {
				p.PCRPID = &pmt.pcrPID
				pids[pmt.pcrPID] = true
				if labels[pmt.pcrPID] == "" {
					labels[pmt.pcrPID] = "PCR"
				}
				if state := a.pids[pmt.pcrPID]; state != nil && state.clock.bestTicks > best.bestTicks {
					best = state.clock
				}
			}
			for _, stream := range pmt.streams {
				pids[stream.PID] = true
				labels[stream.PID] = stream.Codec
				if len(stream.Languages) == 0 && a.vctTSID == s.TSID {
					if language := a.channels[number].languages[stream.PID]; language != "" {
						stream.Languages = []string{language}
					}
				}
				if probe := a.media[stream.PID]; probe != nil && uint8(probe.streamType) == stream.Type {
					stream.Audio, stream.Video = probe.audio, probe.video
				}
				p.Streams = append(p.Streams, stream)
			}
		}
		for pid := range pids {
			if state := a.pids[pid]; state != nil {
				p.Packets += state.Packets
			}
		}
		s.Programs = append(s.Programs, p)
	}
	if best.bestTicks >= ts.ClockHz/2 {
		s.Bitrate = int64(float64(best.bestBytes) * 8 * ts.ClockHz / float64(best.bestTicks))
	}
	for _, id := range slices.Sorted(maps.Keys(a.pids)) {
		p := a.pids[id].PID
		p.Label = labels[id]
		s.PIDs = append(s.PIDs, p)
	}
	for _, id := range slices.Sorted(maps.Keys(a.tables)) {
		s.Tables = append(s.Tables, *a.tables[id])
	}
	return s
}
