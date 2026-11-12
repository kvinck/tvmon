package hdhr

import (
	"encoding/base64"
	"errors"
	"fmt"
)

// l1BasicBytes is the fixed size of ATSC 3.0 L1-Basic signaling (200 bits).
const l1BasicBytes = 25

// L1Basic is the decoded ATSC 3.0 L1-Basic signaling (ATSC A/322 table 9.2)
// that the device reports, base64 encoded, in /tuner<n>/l1detail. The blob
// is L1-Basic followed by L1-Detail; only L1-Basic is decoded.
type L1Basic struct {
	Version         int  `json:"version"`
	LLSFlag         bool `json:"llsFlag"`
	ReturnChannel   bool `json:"returnChannel"`
	MIMOPilot       bool `json:"mimoScatteredPilot"`
	NumSubframes    int  `json:"numSubframes"`
	PreambleSymbols int  `json:"preambleSymbols"`
	// PreambleReducedCarriers and FirstSubframe.ReducedCarriers are the
	// Cred_coeff index (0 = no carrier reduction).
	PreambleReducedCarriers int           `json:"preambleReducedCarriers"`
	TimeInfo                string        `json:"timeInfo"`
	PAPRReduction           string        `json:"paprReduction"`
	FrameLengthMode         string        `json:"frameLengthMode"`
	L1DetailBytes           int           `json:"l1DetailBytes"`
	L1DetailFECType         int           `json:"l1DetailFecType"`
	FirstSubframe           L1BasicSubfrm `json:"firstSubframe"`
}

// L1BasicSubfrm holds the first-subframe parameters carried in L1-Basic.
type L1BasicSubfrm struct {
	MIMO            bool   `json:"mimo"`
	MISO            string `json:"miso"`
	FFTSize         string `json:"fftSize"`
	ReducedCarriers int    `json:"reducedCarriers"`
	GuardInterval   string `json:"guardInterval"`
	OFDMSymbols     int    `json:"ofdmSymbols"`
	PilotPattern    string `json:"pilotPattern"`
	PilotBoost      int    `json:"pilotBoost"`
}

var (
	timeInfoNames = [...]string{"none", "ms", "us", "ns"}
	paprNames     = [...]string{"none", "tone reservation", "ACE", "tone reservation + ACE"}
	misoNames     = [...]string{"none", "64-tap", "256-tap", "reserved"}
	fftNames      = [...]string{"8K", "16K", "32K", "reserved"}
	guardNames    = [...]string{
		"reserved", "GI1_192", "GI2_384", "GI3_512", "GI4_768", "GI5_1024", "GI6_1536",
		"GI7_2048", "GI8_2432", "GI9_3072", "GI10_3648", "GI11_4096", "GI12_4864",
		"reserved", "reserved", "reserved",
	}
	pilotNames = [...]string{
		"SP3_2", "SP3_4", "SP4_2", "SP4_4", "SP6_2", "SP6_4", "SP8_2", "SP8_4",
		"SP12_2", "SP12_4", "SP16_2", "SP16_4", "SP24_2", "SP24_4", "SP32_2", "SP32_4",
	}
)

// DecodeL1Detail decodes the base64 /tuner<n>/l1detail value.
func DecodeL1Detail(b64 string) (L1Basic, error) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return L1Basic{}, fmt.Errorf("hdhr: l1detail base64: %w", err)
	}
	return DecodeL1Basic(raw)
}

func DecodeL1Basic(b []byte) (L1Basic, error) {
	if len(b) < l1BasicBytes {
		return L1Basic{}, errors.New("hdhr: L1-Basic shorter than 25 bytes")
	}
	r := bitReader{b: b}
	var l L1Basic
	l.Version = r.read(3)
	l.MIMOPilot = r.read(1) == 1
	l.LLSFlag = r.read(1) == 1
	l.TimeInfo = timeInfoNames[r.read(2)]
	l.ReturnChannel = r.read(1) == 1
	l.PAPRReduction = paprNames[r.read(2)]
	if r.read(1) == 0 {
		l.FrameLengthMode = "time-aligned"
		r.read(10 + 13) // frame length, excess samples per symbol
	} else {
		l.FrameLengthMode = "symbol-aligned"
		r.read(16 + 7) // time offset, additional samples
	}
	l.NumSubframes = r.read(8) + 1
	l.PreambleSymbols = r.read(3) + 1
	l.PreambleReducedCarriers = r.read(3)
	r.read(2) // L1-Detail content tag
	l.L1DetailBytes = r.read(13)
	l.L1DetailFECType = r.read(3)
	r.read(2 + 19) // additional parity mode, total cells

	sf := &l.FirstSubframe
	sf.MIMO = r.read(1) == 1
	sf.MISO = misoNames[r.read(2)]
	sf.FFTSize = fftNames[r.read(2)]
	sf.ReducedCarriers = r.read(3)
	sf.GuardInterval = guardNames[r.read(4)]
	sf.OFDMSymbols = r.read(11) + 1
	sp := r.read(5)
	// The high bit selects the MISO pilot variant of the same pattern.
	sf.PilotPattern = pilotNames[sp&0x0f]
	if sp&0x10 != 0 {
		sf.PilotPattern += " (MISO)"
	}
	sf.PilotBoost = r.read(3)
	return l, nil
}

type bitReader struct {
	b   []byte
	pos int
}

// read returns the next n (<= 32) bits, most significant bit first.
func (r *bitReader) read(n int) int {
	v := 0
	for range n {
		bit := (r.b[r.pos/8] >> (7 - r.pos%8)) & 1
		v = v<<1 | int(bit)
		r.pos++
	}
	return v
}
