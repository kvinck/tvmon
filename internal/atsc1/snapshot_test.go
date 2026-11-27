package atsc1

import (
	"bytes"
	"context"
	"encoding/binary"
	"slices"
	"testing"
	"time"

	"github.com/k-danil/go-astits/v3/psi"
	"github.com/k-danil/go-astits/v3/ts"
)

func TestAnalyzeTransportSnapshot(t *testing.T) {
	const tsid = 1403
	pat := testSection(tablePAT, tsid, []byte{0, 1, 0xe0, 0x30})
	pmt := testSection(tablePMT, 1, []byte{
		0xe0, 0x31, 0xf0, 0, // PCR PID and no program descriptors
		0x02, 0xe0, 0x31, 0xf0, 0, // MPEG-2 video
		0x81, 0xe0, 0x34, 0xf0, 6, 0x0a, 4, 's', 'p', 'a', 0, // AC-3 audio, Spanish
	})
	badPMT := slices.Clone(pmt)
	badPMT[len(badPMT)-1] ^= 1

	channel := make([]byte, 32)
	for i, char := range "WJZ-TV" {
		binary.BigEndian.PutUint16(channel[i*2:], uint16(char))
	}
	copy(channel[14:], []byte{0xf0, 13 << 2, 1}) // major 13, minor 1
	binary.BigEndian.PutUint16(channel[22:], tsid)
	binary.BigEndian.PutUint16(channel[24:], 1)
	binary.BigEndian.PutUint16(channel[28:], 42)
	tvct := testSection(tableTVCT, tsid, append(append([]byte{0, 1}, channel...), 0xfc, 0))

	videoStart := []byte{0, 0, 1, 0xe0, 0, 0, 0x80, 0, 0, 0, 0, 1, 0xb3, 0x78, 0x04}
	videoEnd := []byte{0x38, 0x34, 0, 0, 0x20, 0, 0, 1, 0xb5, 0x14, 0x82, 0, 1, 0, 0}
	continuation := testPacket(0x31, 2, false, videoEnd)
	firstClock := testPCR(0x31, 0, ts.ClockWrap-ts.ClockHz/2)
	lastClock := testPCR(0x31, 4, ts.ClockHz/2)
	errorPacket := testPacket(0x34, 0, false, []byte{0})
	errorPacket[1] |= 0x80
	// The second TVCT packet finishes the split section header and body,
	// then starts a new PSIP section in the same payload.
	tvctEnd := append(append([]byte{byte(len(tvct) - 2)}, tvct[2:]...), testSection(0xcd, 0, []byte{0})...)
	packets := [][]byte{
		testPacket(0, 0, true, append([]byte{0}, pat...)),
		testPacket(0x30, 0, true, append([]byte{0}, badPMT...)),
		testPacket(0x30, 1, true, append([]byte{0}, pmt...)),
		testPacket(psipPID, 0, true, append([]byte{0}, tvct[:2]...)),
		testPacket(psipPID, 1, true, tvctEnd),
		firstClock,
		testPacket(0x31, 1, true, videoStart),
		continuation, continuation, // a legitimate duplicate
		testPacket(0x31, 4, false, []byte{0}), // continuity gap
		lastClock,                             // adaptation only keeps counter 4
		errorPacket,
		testPacket(nullPID, 0, false, []byte{0}),
	}

	got, err := Analyze(t.Context(), bytes.NewReader(bytes.Join(packets, nil)), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if got.TSID != tsid || len(got.Programs) != 1 || got.Packets != int64(len(packets)) {
		t.Fatalf("transport summary = %+v", got)
	}
	if got.CRCFailures != 1 || got.TransportErrors != 1 || got.ContinuityErrors != 1 {
		t.Errorf("errors = (CRC %d, TEI %d, continuity %d), want one of each",
			got.CRCFailures, got.TransportErrors, got.ContinuityErrors)
	}
	if got.Bitrate != 5*188*8 { // five packet positions apart and one second across the PCR wrap
		t.Errorf("bitrate = %d, want %d", got.Bitrate, 5*188*8)
	}
	program := got.Programs[0]
	if program.Channel != "13.1" || program.Name != "WJZ-TV" || program.SourceID == nil || *program.SourceID != 42 ||
		program.PMTPID != 0x30 || program.PCRPID == nil || *program.PCRPID != 0x31 || program.Packets != 9 {
		t.Errorf("program = %+v", program)
	}
	if len(program.Streams) != 2 {
		t.Fatalf("streams = %+v", program.Streams)
	}
	video := program.Streams[0].Video
	if video == nil || video.Width != 1920 || video.Height != 1080 || video.Progressive == nil || *video.Progressive {
		t.Errorf("split video headers = %+v, want 1080i", video)
	}
	if language := program.Streams[1].Languages; !slices.Equal(language, []string{"spa"}) {
		t.Errorf("audio language = %v, want spa", language)
	}
	if !slices.ContainsFunc(got.Tables, func(table Table) bool { return table.Name == "STT" && table.Sections == 1 }) {
		t.Errorf("missing second section from the TVCT continuation packet: %+v", got.Tables)
	}
}

func TestAnalyzeRequiresAProgramAssociationTable(t *testing.T) {
	data := bytes.Repeat(testPacket(nullPID, 0, false, []byte{0}), 8)
	if _, err := Analyze(context.Background(), bytes.NewReader(data), time.Time{}); err == nil {
		t.Fatal("accepted a stream without any PAT programs")
	}
}

func TestAC3FormatWithHeadersSplitAcrossPackets(t *testing.T) {
	p := mediaProbe{streamType: psi.StreamTypeAC3Audio}
	p.feed(true, []byte{0, 0, 1, 0xbd})
	p.feed(false, []byte{0, 0, 0x80, 0, 1, 0xff, 0x0b})
	p.feed(false, []byte{0x77, 0, 0, 28, 0x40, 0xe1, 0})
	if p.audio == nil || p.audio.ChannelLayout != "5.1" || p.audio.SampleRate != 48000 || p.audio.HeaderBPS != 384000 {
		t.Fatalf("audio = %+v, want AC-3 5.1 at 48 kHz, 384 kb/s", p.audio)
	}
}

func testSection(id byte, extension uint16, body []byte) []byte {
	length := 5 + len(body) + 4
	data := []byte{id, 0xb0 | byte(length>>8), byte(length), byte(extension >> 8), byte(extension), 0xc1, 0, 0}
	data = append(data, body...)
	return binary.BigEndian.AppendUint32(data, ts.ComputeCRC32(data))
}

func testPacket(pid uint16, cc byte, start bool, payload []byte) []byte {
	packet := bytes.Repeat([]byte{0xff}, 188)
	packet[0], packet[1], packet[2], packet[3] = 0x47, byte(pid>>8), byte(pid), 0x30|cc
	if start {
		packet[1] |= 0x40
	}
	packet[4] = byte(183 - len(payload))
	packet[5] = 0
	copy(packet[len(packet)-len(payload):], payload)
	return packet
}

func testPCR(pid uint16, cc byte, pcr ts.ClockReference) []byte {
	packet := testPacket(pid, cc, false, nil)
	packet[3], packet[5] = 0x20|cc, 0x10
	pcr.PutPCR(packet[6:])
	return packet
}
