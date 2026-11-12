package analysis

import (
	"testing"

	"tvmon/internal/hdhr"
	"tvmon/internal/store"
)

func plp(id int, locked *bool) hdhr.PLP {
	return hdhr.PLP{ID: id, Modulation: "qam64", CodeRate: "11/15", Locked: locked}
}

func TestSampleHealth(t *testing.T) {
	cases := []struct {
		name string
		s    store.Sample
		want Health
	}{
		{"no lock", store.Sample{Locked: false, SEQMinPct: 100}, Failed},
		{"8vsb clean", store.Sample{Locked: true, SEQMinPct: 100}, Good},
		{"8vsb symbol errors", store.Sample{Locked: true, SEQMinPct: 87}, Degraded},
		// Seen on a real 587 MHz broadcast at 15.4 dB: PHY lock, PLP 0 does not decode.
		{"3.0 PHY lock but no PLP decodes", store.Sample{Locked: true, SEQMinPct: 0,
			PLPs: []hdhr.PLP{plp(0, new(false)), plp(16, nil)}}, Failed},
		{"3.0 one of two selected PLPs decodes", store.Sample{Locked: true, SEQMinPct: 100,
			PLPs: []hdhr.PLP{plp(0, new(true)), plp(1, new(false))}}, Degraded},
		{"3.0 all selected decode; unselected ignored", store.Sample{Locked: true, SEQMinPct: 100,
			PLPs: []hdhr.PLP{plp(0, new(true)), plp(16, nil)}}, Good},
		// The device reports SEQ 0 for some fully decoding ATSC 3.0 PLP selections.
		{"3.0 decodes; SEQ ignored", store.Sample{Locked: true, SEQMinPct: 0,
			PLPs: []hdhr.PLP{plp(16, new(true))}}, Good},
	}
	for _, tc := range cases {
		if got := SampleHealth(tc.s); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestSummarizeBracketsPLPThreshold(t *testing.T) {
	samples := []store.Sample{
		{Locked: true, SEQMinPct: 100, SNRdB: 18.0, PLPs: []hdhr.PLP{plp(0, new(true))}},
		{Locked: true, SEQMinPct: 100, SNRdB: 16.5, PLPs: []hdhr.PLP{plp(0, new(true))}},
		{Locked: true, SEQMinPct: 0, SNRdB: 15.9, PLPs: []hdhr.PLP{plp(0, new(false))}},
		{Locked: true, SEQMinPct: 0, SNRdB: 15.1, PLPs: []hdhr.PLP{plp(0, new(false))}},
		{Locked: false, SNRdB: 0},
	}
	sum := Summarize(samples)
	if sum.Good != 2 || sum.Failed != 3 || sum.Degraded != 0 {
		t.Errorf("counts good/degraded/failed = %d/%d/%d", sum.Good, sum.Degraded, sum.Failed)
	}
	// The unlocked sample's 0 dB reading must not drag the SNR range down.
	if sum.SNR == nil || sum.SNR.Min != 15.1 || sum.SNR.Max != 18.0 {
		t.Errorf("snr range = %+v", sum.SNR)
	}
	if len(sum.PLPs) != 1 {
		t.Fatalf("plps = %+v", sum.PLPs)
	}
	p := sum.PLPs[0]
	if p.Selected != 4 || p.Locked != 2 {
		t.Errorf("selected/locked = %d/%d", p.Selected, p.Locked)
	}
	if p.MinLockSNR == nil || *p.MinLockSNR != 16.5 || p.MaxFailSNR == nil || *p.MaxFailSNR != 15.9 {
		t.Errorf("threshold bracket = %v..%v", p.MaxFailSNR, p.MinLockSNR)
	}
}
