package hdhr

import (
	"fmt"
	"strconv"
	"strings"
)

// Standard is the broadcast standard carried on an RF channel.
type Standard string

const (
	ATSC1 Standard = "atsc1"
	ATSC3 Standard = "atsc3"
)

// Modulation is the device's modulation name used when tuning.
func (s Standard) Modulation() string {
	if s == ATSC3 {
		return "atsc3"
	}
	return "8vsb"
}

// TunerStatus is a parsed /tuner<n>/status line, for example
// "ch=8vsb:551000000 lock=8vsb ss=100(-10dBm) snq=100(30.3dB) seq=100 bps=4602240 pps=0".
type TunerStatus struct {
	Channel   string  `json:"channel"`
	Lock      string  `json:"lock"`
	SignalPct int     `json:"signalPct"`
	SignalDBm float64 `json:"signalDbm"`
	SNQPct    int     `json:"snqPct"`
	SNRdB     float64 `json:"snrDb"`
	SEQPct    int     `json:"seqPct"`
	BPS       int64   `json:"bps"`
	PPS       int64   `json:"pps"`
}

// Idle reports whether no client has tuned this tuner.
func (s TunerStatus) Idle() bool { return s.Channel == "none" }

// Locked reports whether the demodulator has locked onto a signal.
func (s TunerStatus) Locked() bool { return s.Lock != "" && s.Lock != "none" }

func ParseTunerStatus(raw string) (TunerStatus, error) {
	var st TunerStatus
	for _, field := range strings.Fields(raw) {
		key, val, ok := strings.Cut(field, "=")
		if !ok {
			continue
		}
		var err error
		switch key {
		case "ch":
			st.Channel = val
		case "lock":
			st.Lock = val
		case "ss":
			st.SignalPct, st.SignalDBm, err = parsePctWithUnit(val, "dBm")
		case "snq":
			st.SNQPct, st.SNRdB, err = parsePctWithUnit(val, "dB")
		case "seq":
			st.SEQPct, err = strconv.Atoi(val)
		case "bps":
			st.BPS, err = strconv.ParseInt(val, 10, 64)
		case "pps":
			st.PPS, err = strconv.ParseInt(val, 10, 64)
		}
		if err != nil {
			return TunerStatus{}, fmt.Errorf("hdhr: status field %q: %w", field, err)
		}
	}
	if st.Channel == "" {
		return TunerStatus{}, fmt.Errorf("hdhr: status missing channel: %q", raw)
	}
	return st, nil
}

// parsePctWithUnit parses "100(-10dBm)" into 100 and -10.
func parsePctWithUnit(val, unit string) (int, float64, error) {
	pctStr, rest, hasMeasure := strings.Cut(val, "(")
	pct, err := strconv.Atoi(pctStr)
	if err != nil {
		return 0, 0, err
	}
	if !hasMeasure {
		return pct, 0, nil
	}
	measure, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSuffix(rest, ")"), unit), 64)
	if err != nil {
		return 0, 0, err
	}
	return pct, measure, nil
}

// DebugInfo holds the counters from /tuner<n>/debug that are not already in
// the status line.
type DebugInfo struct {
	// DemodBPS is the raw demodulated payload rate of the RF channel.
	DemodBPS int64 `json:"demodBps"`
	// TransportErrors and CRCErrors count MPEG-TS errors for ATSC 1.0.
	TransportErrors int64 `json:"transportErrors"`
	CRCErrors       int64 `json:"crcErrors"`
}

func ParseDebug(raw string) (DebugInfo, error) {
	var d DebugInfo
	for line := range strings.Lines(raw) {
		section, rest, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		for _, field := range strings.Fields(rest) {
			key, val, ok := strings.Cut(field, "=")
			if !ok {
				continue
			}
			var dst *int64
			switch {
			case section == "dev" && key == "bps":
				dst = &d.DemodBPS
			case section == "ts" && key == "te":
				dst = &d.TransportErrors
			case section == "ts" && key == "crc":
				dst = &d.CRCErrors
			default:
				continue
			}
			n, err := strconv.ParseInt(val, 10, 64)
			if err != nil {
				return DebugInfo{}, fmt.Errorf("hdhr: debug field %s %q: %w", section, field, err)
			}
			*dst = n
		}
	}
	return d, nil
}

// PLP describes one ATSC 3.0 Physical Layer Pipe from /tuner<n>/plpinfo.
type PLP struct {
	ID              int    `json:"id"`
	Subframe        int    `json:"subframe"`
	Modulation      string `json:"modulation"`
	CodeRate        string `json:"codeRate"`
	Layer           string `json:"layer"`
	TimeInterleaver string `json:"timeInterleaver"`
	LLS             bool   `json:"lls"`
	// Locked is nil when the PLP is not selected for decoding.
	Locked *bool `json:"locked"`
}

type PLPInfo struct {
	// BSID is the ATSC 3.0 broadcast stream ID; nil when not reported.
	BSID *int  `json:"bsid"`
	PLPs []PLP `json:"plps"`
}

// ParsePLPInfo parses lines such as
// "0: sfi=0 mod=qam64 cod=11/15 layer=core ti=hti lls=1 lock=0" and "bsid=0x021c".
func ParsePLPInfo(raw string) (PLPInfo, error) {
	info := PLPInfo{PLPs: []PLP{}}
	for line := range strings.Lines(raw) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if v, ok := strings.CutPrefix(line, "bsid="); ok {
			bsid, err := strconv.ParseInt(v, 0, 32)
			if err != nil {
				return PLPInfo{}, fmt.Errorf("hdhr: plpinfo bsid %q: %w", v, err)
			}
			b := int(bsid)
			info.BSID = &b
			continue
		}
		idStr, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		id, err := strconv.Atoi(idStr)
		if err != nil {
			return PLPInfo{}, fmt.Errorf("hdhr: plpinfo id %q: %w", idStr, err)
		}
		p := PLP{ID: id}
		for _, field := range strings.Fields(rest) {
			key, val, ok := strings.Cut(field, "=")
			if !ok {
				continue
			}
			switch key {
			case "sfi":
				p.Subframe, err = strconv.Atoi(val)
			case "mod":
				p.Modulation = val
			case "cod":
				p.CodeRate = val
			case "layer":
				p.Layer = val
			case "ti":
				p.TimeInterleaver = val
			case "lls":
				p.LLS = val == "1"
			case "lock":
				locked := val == "1"
				p.Locked = &locked
			}
			if err != nil {
				return PLPInfo{}, fmt.Errorf("hdhr: plpinfo field %q: %w", field, err)
			}
		}
		info.PLPs = append(info.PLPs, p)
	}
	return info, nil
}

// Service is one program (ATSC 1.0) or service (ATSC 3.0) from /tuner<n>/streaminfo.
type Service struct {
	Program   int    `json:"program"`
	VChannel  string `json:"vchannel"`
	Name      string `json:"name"`
	Encrypted bool   `json:"encrypted"`
}

type StreamInfo struct {
	// TSID is the ATSC 1.0 transport stream ID or, for ATSC 3.0, the BSID.
	// Nil when not yet received.
	TSID     *int      `json:"tsid"`
	Services []Service `json:"services"`
}

// ParseStreamInfo parses lines such as "3: 2.1 WMAR-HD",
// "5003: 111.1 WBAL (encrypted)" and "tsid=0x0577". A value of "none" means
// nothing has been received yet.
func ParseStreamInfo(raw string) (StreamInfo, error) {
	info := StreamInfo{Services: []Service{}}
	for line := range strings.Lines(raw) {
		line = strings.TrimSpace(line)
		if line == "" || line == "none" {
			continue
		}
		if v, ok := strings.CutPrefix(line, "tsid="); ok {
			tsid, err := strconv.ParseInt(v, 0, 32)
			if err != nil {
				return StreamInfo{}, fmt.Errorf("hdhr: streaminfo tsid %q: %w", v, err)
			}
			t := int(tsid)
			info.TSID = &t
			continue
		}
		progStr, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		prog, err := strconv.Atoi(progStr)
		if err != nil {
			return StreamInfo{}, fmt.Errorf("hdhr: streaminfo program %q: %w", progStr, err)
		}
		svc := Service{Program: prog}
		rest = strings.TrimSpace(rest)
		// Trailing "(flag)" groups such as "(encrypted)" or "(no data)".
		for strings.HasSuffix(rest, ")") {
			open := strings.LastIndex(rest, "(")
			if open < 0 {
				break
			}
			if rest[open+1:len(rest)-1] == "encrypted" {
				svc.Encrypted = true
			}
			rest = strings.TrimSpace(rest[:open])
		}
		svc.VChannel, svc.Name, _ = strings.Cut(rest, " ")
		svc.Name = strings.TrimSpace(svc.Name)
		info.Services = append(info.Services, svc)
	}
	return info, nil
}
