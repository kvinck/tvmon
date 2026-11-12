package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"tvmon/internal/hdhr"
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "tvmon.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// A survey visit can lock before PSIP/SLT arrive; such a visit must refresh
// last-seen without erasing the identity learned earlier.
func TestRecordTransmitterKeepsIdentityWhenUpdateLacksIt(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	tsid := 0x0580
	t0 := time.Unix(1_800_000_000, 0)
	full := TransmitterUpdate{
		FreqHz: 539_000_000, Standard: hdhr.ATSC3, TSID: &tsid, L1Detail: "AAAA", Seen: t0,
		Services: []hdhr.Service{{Program: 5002, VChannel: "145.1", Name: "WBFF"}},
	}
	if err := s.RecordTransmitter(ctx, full); err != nil {
		t.Fatal(err)
	}
	later := TransmitterUpdate{FreqHz: 539_000_000, Standard: hdhr.ATSC3, Seen: t0.Add(time.Hour)}
	if err := s.RecordTransmitter(ctx, later); err != nil {
		t.Fatal(err)
	}

	txs, err := s.Transmitters(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 1 {
		t.Fatalf("got %d transmitters", len(txs))
	}
	tx := txs[0]
	if tx.RFChannel != 25 || tx.TSID == nil || *tx.TSID != tsid || tx.L1Detail != "AAAA" || len(tx.Services) != 1 {
		t.Errorf("identity lost: %+v", tx)
	}
	if !tx.FirstSeen.Equal(t0) || !tx.LastSeen.Equal(t0.Add(time.Hour)) {
		t.Errorf("first/last seen = %v/%v", tx.FirstSeen, tx.LastSeen)
	}
}

// Health depends on telling "selected and failed" apart from "not selected".
func TestSamplePLPLockSurvivesRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	if err := s.RecordTransmitter(ctx, TransmitterUpdate{FreqHz: 587_000_000, Standard: hdhr.ATSC3, Seen: time.Unix(1, 0)}); err != nil {
		t.Fatal(err)
	}
	in := Sample{
		FreqHz: 587_000_000, Time: time.Unix(100, 0), Locked: true, SNRdB: 15.4,
		PLPs: []hdhr.PLP{
			{ID: 0, Modulation: "qam64", CodeRate: "11/15", Locked: new(false)},
			{ID: 16, Modulation: "qpsk", CodeRate: "2/15"},
		},
	}
	if err := s.AddSample(ctx, in); err != nil {
		t.Fatal(err)
	}
	out, err := s.Samples(ctx, 587_000_000, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || len(out[0].PLPs) != 2 {
		t.Fatalf("got %+v", out)
	}
	if p := out[0].PLPs[0]; p.Locked == nil || *p.Locked {
		t.Errorf("PLP 0 lock = %v, want selected and unlocked", p.Locked)
	}
	if p := out[0].PLPs[1]; p.Locked != nil {
		t.Errorf("PLP 16 lock = %v, want not selected", *p.Locked)
	}
}

// Forgetting a transmitter must delete its history, including PLP rows;
// otherwise reused sample IDs pick up stale PLP data.
func TestDeleteTransmitterRemovesHistory(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	const freq = 587_000_000
	if err := s.RecordTransmitter(ctx, TransmitterUpdate{FreqHz: freq, Standard: hdhr.ATSC3, Seen: time.Unix(1, 0)}); err != nil {
		t.Fatal(err)
	}
	smp := Sample{FreqHz: freq, Time: time.Unix(100, 0), PLPs: []hdhr.PLP{{ID: 0, Locked: new(true)}}}
	if err := s.AddSample(ctx, smp); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTransmitter(ctx, freq); err != nil {
		t.Fatal(err)
	}
	// Re-adding and sampling again must not collide with or inherit old PLP rows.
	if err := s.RecordTransmitter(ctx, TransmitterUpdate{FreqHz: freq, Standard: hdhr.ATSC3, Seen: time.Unix(200, 0)}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddSample(ctx, Sample{FreqHz: freq, Time: time.Unix(300, 0)}); err != nil {
		t.Fatal(err)
	}
	out, err := s.Samples(ctx, freq, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || len(out[0].PLPs) != 0 {
		t.Errorf("history survived delete: %+v", out)
	}
}
