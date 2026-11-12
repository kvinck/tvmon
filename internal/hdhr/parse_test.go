package hdhr

import "testing"

// Inputs below are verbatim output captured from an HDHomeRun FLEX 4K
// (firmware 20261107).

func TestParseTunerStatus(t *testing.T) {
	st, err := ParseTunerStatus("ch=atsc3:587000000:0 lock=atsc3 ss=100(-33dBm) snq=45(15.9dB) seq=0 bps=0 pps=0")
	if err != nil {
		t.Fatal(err)
	}
	if st.Channel != "atsc3:587000000:0" || !st.Locked() || st.Idle() {
		t.Errorf("channel/lock = %q/%q", st.Channel, st.Lock)
	}
	if st.SignalDBm != -33 || st.SNRdB != 15.9 || st.SNQPct != 45 || st.SEQPct != 0 {
		t.Errorf("measurements = %+v", st)
	}

	idle, err := ParseTunerStatus("ch=none lock=none ss=0(-128dBm) snq=0(0.0dB) seq=0 bps=0 pps=0")
	if err != nil {
		t.Fatal(err)
	}
	if !idle.Idle() || idle.Locked() {
		t.Errorf("idle tuner reported idle=%v locked=%v", idle.Idle(), idle.Locked())
	}
}

func TestParseDebug(t *testing.T) {
	d, err := ParseDebug(`tun: ch=8vsb:551000000 lock=8vsb:551000000 ss=100(-10dBm) snq=100(30.3dB) seq=100 dbg=13-214/2000
dev: bps=19636224 resync=0 overflow=0
ts:  bps=4602240 te=3 crc=7
net: bps=0 pps=0 err=0 stop=0
`)
	if err != nil {
		t.Fatal(err)
	}
	want := DebugInfo{DemodBPS: 19636224, TransportErrors: 3, CRCErrors: 7}
	if d != want {
		t.Errorf("got %+v, want %+v", d, want)
	}
}

func TestParsePLPInfo(t *testing.T) {
	info, err := ParsePLPInfo(`0: sfi=0 mod=qam64 cod=11/15 layer=core ti=hti lls=1 lock=0
16: sfi=0 mod=qpsk cod=2/15 layer=core ti=hti lls=0
1: sfi=1 mod=qam256 cod=11/15 layer=core ti=hti lls=0
bsid=0x021c
`)
	if err != nil {
		t.Fatal(err)
	}
	if info.BSID == nil || *info.BSID != 0x021c {
		t.Fatalf("bsid = %v", info.BSID)
	}
	if len(info.PLPs) != 3 {
		t.Fatalf("got %d PLPs", len(info.PLPs))
	}
	p0, p16, p1 := info.PLPs[0], info.PLPs[1], info.PLPs[2]
	if p0.Locked == nil || *p0.Locked {
		t.Errorf("PLP 0 should be selected and unlocked, got %v", p0.Locked)
	}
	if p16.Locked != nil {
		t.Errorf("PLP 16 is not selected; lock should be unknown")
	}
	if p1.ID != 1 || p1.Subframe != 1 || p1.Modulation != "qam256" || p1.CodeRate != "11/15" || p1.LLS {
		t.Errorf("PLP 1 = %+v", p1)
	}
}

func TestParseStreamInfo(t *testing.T) {
	info, err := ParseStreamInfo(`3: 145.100 WBFFMob
5003: 111.1 WBAL (encrypted)
9: 54.2 Antenna
tsid=0x0580
`)
	if err != nil {
		t.Fatal(err)
	}
	if info.TSID == nil || *info.TSID != 0x0580 {
		t.Fatalf("tsid = %v", info.TSID)
	}
	want := []Service{
		{Program: 3, VChannel: "145.100", Name: "WBFFMob"},
		{Program: 5003, VChannel: "111.1", Name: "WBAL", Encrypted: true},
		{Program: 9, VChannel: "54.2", Name: "Antenna"},
	}
	if len(info.Services) != len(want) {
		t.Fatalf("got %d services", len(info.Services))
	}
	for i := range want {
		if info.Services[i] != want[i] {
			t.Errorf("service %d = %+v, want %+v", i, info.Services[i], want[i])
		}
	}

	empty, err := ParseStreamInfo("none\n")
	if err != nil || empty.TSID != nil || len(empty.Services) != 0 {
		t.Errorf("none should parse as empty, got %+v %v", empty, err)
	}
}

func TestChannelCenterHz(t *testing.T) {
	// Centers from the FCC band plan (e.g. channel 6 is 82-88 MHz).
	for ch, hz := range map[int]int64{27: 551_000_000, 33: 587_000_000, 2: 57_000_000, 6: 85_000_000, 7: 177_000_000, 13: 213_000_000} {
		got, ok := ChannelCenterHz(ch)
		if !ok || got != hz {
			t.Errorf("RF %d = %d, want %d", ch, got, hz)
		}
		back, ok := ChannelForHz(hz)
		if !ok || back != ch {
			t.Errorf("ChannelForHz(%d) = %d", hz, back)
		}
	}
	if _, ok := ChannelCenterHz(37); ok {
		t.Error("RF 37 is not a us-bcast channel after the repack")
	}
}
