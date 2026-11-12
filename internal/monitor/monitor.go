// Package monitor drives the tuners: band scans that discover transmitters,
// a periodic survey that samples each known transmitter, and live aim
// sessions for antenna alignment.
package monitor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"tvmon/internal/atsc3"
	"tvmon/internal/hdhr"
	"tvmon/internal/store"
)

type Config struct {
	TunerCount  int
	ATSC3Tuners []int
	// Interval is the pause between surveys of all transmitters.
	Interval time.Duration
	// Dwell is how long each transmitter is measured during a survey.
	Dwell time.Duration
}

type Monitor struct {
	dev         *hdhr.Device
	store       *store.Store
	tunerCount  int
	atsc3Tuners map[int]bool
	interval    time.Duration
	dwell       time.Duration
	scanReq     chan struct{}
	surveyReq   chan struct{}

	mu         sync.Mutex
	activity   string
	scan       *ScanProgress
	lastSurvey *time.Time
	nextSurvey *time.Time
	holders    map[int]string
	aim        *aimSession
	// signaling holds each ATSC 3.0 transmitter's latest snapshot.
	signaling     map[int64]atsc3.Snapshot
	signalingBusy map[int64]bool
}

func New(dev *hdhr.Device, st *store.Store, cfg Config) *Monitor {
	atsc3Tuners := map[int]bool{}
	for _, t := range cfg.ATSC3Tuners {
		atsc3Tuners[t] = true
	}
	return &Monitor{
		dev:           dev,
		store:         st,
		tunerCount:    cfg.TunerCount,
		atsc3Tuners:   atsc3Tuners,
		interval:      cfg.Interval,
		dwell:         cfg.Dwell,
		scanReq:       make(chan struct{}, 1),
		surveyReq:     make(chan struct{}, 1),
		activity:      "idle",
		holders:       map[int]string{},
		signaling:     map[int64]atsc3.Snapshot{},
		signalingBusy: map[int64]bool{},
	}
}

type ScanProgress struct {
	RFChannel int `json:"rfChannel"`
	Done      int `json:"done"`
	Total     int `json:"total"`
}

type Status struct {
	Activity        string        `json:"activity"`
	Scan            *ScanProgress `json:"scan"`
	LastSurvey      *time.Time    `json:"lastSurvey"`
	NextSurvey      *time.Time    `json:"nextSurvey"`
	IntervalSeconds int           `json:"intervalSeconds"`
	DwellSeconds    int           `json:"dwellSeconds"`
	TunerCount      int           `json:"tunerCount"`
	ATSC3Tuners     []int         `json:"atsc3Tuners"`
}

func (m *Monitor) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	atsc3 := []int{}
	for t := range m.tunerCount {
		if m.atsc3Tuners[t] {
			atsc3 = append(atsc3, t)
		}
	}
	s := Status{
		Activity:        m.activity,
		LastSurvey:      m.lastSurvey,
		NextSurvey:      m.nextSurvey,
		IntervalSeconds: int(m.interval / time.Second),
		DwellSeconds:    int(m.dwell / time.Second),
		TunerCount:      m.tunerCount,
		ATSC3Tuners:     atsc3,
	}
	if m.scan != nil {
		p := *m.scan
		s.Scan = &p
	}
	return s
}

// Holder names what this application is using a tuner for, or "" if nothing.
func (m *Monitor) Holder(tuner int) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.holders[tuner]
}

func (m *Monitor) ATSC3Capable(tuner int) bool { return m.atsc3Tuners[tuner] }

func (m *Monitor) setHolder(tuner int, holder string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if holder == "" {
		delete(m.holders, tuner)
	} else {
		m.holders[tuner] = holder
	}
}

func (m *Monitor) setActivity(format string, args ...any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.activity = fmt.Sprintf(format, args...)
}

// RequestScan queues a band scan. It reports false if one is already queued.
func (m *Monitor) RequestScan() bool { return trySignal(m.scanReq) }

// RequestSurvey queues an immediate survey. It reports false if one is already queued.
func (m *Monitor) RequestSurvey() bool { return trySignal(m.surveyReq) }

func trySignal(ch chan struct{}) bool {
	select {
	case ch <- struct{}{}:
		return true
	default:
		return false
	}
}

// Run scans when no transmitters are known yet, then surveys every
// interval. Scan and survey requests are handled here so that only one of
// them uses a tuner at a time.
func (m *Monitor) Run(ctx context.Context) {
	m.releaseStaleLocks()
	txs, err := m.store.Transmitters(ctx)
	if err != nil {
		slog.Error("load transmitters", "err", err)
	} else if len(txs) == 0 {
		m.runScan(ctx)
	}
	for ctx.Err() == nil {
		m.survey(ctx)
		next := time.Now().Add(m.interval)
		m.mu.Lock()
		m.nextSurvey = &next
		m.mu.Unlock()

		timer := time.NewTimer(m.interval)
		select {
		case <-ctx.Done():
		case <-timer.C:
		case <-m.surveyReq:
		case <-m.scanReq:
			m.runScan(ctx)
		}
		timer.Stop()
	}
}

// releaseStaleLocks frees tuners still locked by this host, which happens
// when a previous run was killed before it could release its lockkeys. The
// device records only the owner's IP address, so this assumes no other
// program on this host locks tuners.
func (m *Monitor) releaseStaleLocks() {
	ip, err := m.dev.LocalIP()
	if err != nil || ip == "" {
		slog.Warn("cannot determine local IP; skipping stale lock check", "err", err)
		return
	}
	for t := range m.tunerCount {
		owner, err := m.dev.Get(hdhr.TunerItem(t, "lockkey"))
		if err != nil || owner != ip {
			continue
		}
		if err := m.dev.ForceReleaseLock(t); err != nil {
			slog.Warn("release stale tuner lock", "tuner", t, "err", err)
			continue
		}
		slog.Warn("released tuner lock left by a previous run", "tuner", t)
	}
}

func (m *Monitor) runScan(ctx context.Context) {
	if err := m.bandScan(ctx); err != nil && ctx.Err() == nil {
		slog.Error("band scan failed", "err", err)
	}
	m.mu.Lock()
	m.scan = nil
	m.activity = "idle"
	m.mu.Unlock()
}

// bandScan probes every us-bcast RF channel for ATSC 1.0 and then 3.0,
// records what was found, and adds locked channels as transmitters.
func (m *Monitor) bandScan(ctx context.Context) error {
	l, err := m.acquire(hdhr.ATSC3, "band scan")
	if err != nil {
		return err
	}
	defer m.release(l)

	scanID, err := m.store.BeginScan(ctx, time.Now())
	if err != nil {
		return err
	}
	total := hdhr.LastRFChannel - hdhr.FirstRFChannel + 1
	for ch := hdhr.FirstRFChannel; ch <= hdhr.LastRFChannel; ch++ {
		done := ch - hdhr.FirstRFChannel
		m.mu.Lock()
		m.scan = &ScanProgress{RFChannel: ch, Done: done, Total: total}
		m.activity = fmt.Sprintf("band scan: RF %d (%d/%d)", ch, done+1, total)
		m.mu.Unlock()

		point, found, err := m.probe(ctx, l, ch)
		if err != nil {
			return err
		}
		if err := m.store.AddScanPoint(ctx, scanID, point); err != nil {
			return err
		}
		if found != nil {
			slog.Info("found transmitter", "rf", ch, "standard", found.Standard, "services", len(found.Services))
			if err := m.store.RecordTransmitter(ctx, *found); err != nil {
				return err
			}
		}
	}
	return m.store.FinishScan(ctx, scanID, time.Now())
}

func (m *Monitor) probe(ctx context.Context, l lease, ch int) (store.ScanPoint, *store.TransmitterUpdate, error) {
	freq, _ := hdhr.ChannelCenterHz(ch)
	point := store.ScanPoint{RFChannel: ch, FreqHz: freq}
	for _, std := range []hdhr.Standard{hdhr.ATSC1, hdhr.ATSC3} {
		if err := m.dev.Tune(l.tuner, channelString(std, freq, nil), l.key); err != nil {
			return point, nil, err
		}
		st, err := m.waitLock(ctx, l.tuner, lockTimeout(std))
		if err != nil {
			return point, nil, err
		}
		point.SignalDBm, point.SNRdB = st.SignalDBm, st.SNRdB
		if !st.Locked() {
			continue
		}
		if err := sleep(ctx, settleTime(std)); err != nil {
			return point, nil, err
		}
		if st, err = m.dev.TunerStatus(l.tuner); err != nil {
			return point, nil, err
		}
		point.SignalDBm, point.SNRdB = st.SignalDBm, st.SNRdB
		point.Standard = &std
		upd := &store.TransmitterUpdate{FreqHz: freq, Standard: std, Seen: time.Now()}
		if err := m.readIdentity(ctx, l.tuner, std, upd, 4*time.Second); err != nil {
			return point, nil, err
		}
		return point, upd, nil
	}
	return point, nil, nil
}

// readIdentity fills TSID/BSID, services and L1 signaling, waiting up to
// timeout for the service tables (PSIP or SLT) to arrive.
func (m *Monitor) readIdentity(ctx context.Context, tuner int, std hdhr.Standard, upd *store.TransmitterUpdate, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		si, err := m.dev.StreamInfo(tuner)
		if err != nil {
			return err
		}
		upd.TSID = si.TSID
		upd.Services = si.Services
		if len(si.Services) > 0 || time.Now().After(deadline) {
			break
		}
		if err := sleep(ctx, 500*time.Millisecond); err != nil {
			return err
		}
	}
	if std != hdhr.ATSC3 {
		return nil
	}
	info, err := m.dev.PLPInfo(tuner)
	if err != nil {
		return err
	}
	if info.BSID != nil {
		upd.TSID = info.BSID
	}
	upd.L1Detail, err = m.dev.L1Detail(tuner)
	return err
}

func (m *Monitor) survey(ctx context.Context) {
	txs, err := m.store.Transmitters(ctx)
	if err != nil {
		slog.Error("load transmitters", "err", err)
		return
	}
	for i, tx := range txs {
		if ctx.Err() != nil {
			return
		}
		m.setActivity("survey: RF %d (%d/%d)", tx.RFChannel, i+1, len(txs))
		smp, err := m.sample(ctx, tx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Warn("sample failed", "rf", tx.RFChannel, "err", err)
			continue
		}
		if tx.Standard != hdhr.ATSC3 || !smp.Locked {
			continue
		}
		m.setActivity("signaling: RF %d (%d/%d)", tx.RFChannel, i+1, len(txs))
		if _, err := m.RefreshSignaling(ctx, tx.FreqHz, smp.PLPs); err != nil && ctx.Err() == nil {
			slog.Warn("read signaling", "rf", tx.RFChannel, "err", err)
		}
	}
	now := time.Now()
	m.mu.Lock()
	m.lastSurvey = &now
	m.activity = "idle"
	m.mu.Unlock()
}

const readingEvery = 500 * time.Millisecond

// sample measures a transmitter and records the sample. The returned sample
// is zero when nothing was recorded.
func (m *Monitor) sample(ctx context.Context, tx store.Transmitter) (store.Sample, error) {
	l, err := m.acquire(tx.Standard, "survey")
	if errors.Is(err, ErrNoTuner) {
		// Not a reception failure, so no sample is recorded.
		slog.Info("skipping sample: all suitable tuners busy", "rf", tx.RFChannel)
		return store.Sample{}, nil
	}
	if err != nil {
		return store.Sample{}, err
	}
	defer m.release(l)

	start := time.Now()
	if _, err := m.tune(ctx, l, tx.Standard, tx.FreqHz); err != nil {
		return store.Sample{}, err
	}

	smp := store.Sample{FreqHz: tx.FreqHz, Time: start, Tuner: l.tuner, Locked: true, SEQMinPct: 100}
	n := max(1, int(m.dwell/readingEvery))
	for i := range n {
		if i > 0 {
			if err := sleep(ctx, readingEvery); err != nil {
				return store.Sample{}, err
			}
		}
		st, err := m.dev.TunerStatus(l.tuner)
		if err != nil {
			return store.Sample{}, err
		}
		// A lock dropped at any point in the dwell counts as no lock.
		smp.Locked = smp.Locked && st.Locked()
		smp.SignalDBm += st.SignalDBm / float64(n)
		smp.SNRdB += st.SNRdB / float64(n)
		smp.SEQPct += float64(st.SEQPct) / float64(n)
		if i == 0 || st.SNRdB < smp.SNRMinDB {
			smp.SNRMinDB = st.SNRdB
		}
		smp.SEQMinPct = min(smp.SEQMinPct, st.SEQPct)
	}

	dbg, err := m.dev.TunerDebug(l.tuner)
	if err != nil {
		return store.Sample{}, err
	}
	smp.DemodBPS = dbg.DemodBPS

	if smp.Locked {
		upd := store.TransmitterUpdate{FreqHz: tx.FreqHz, Standard: tx.Standard, Seen: start}
		if err := m.readIdentity(ctx, l.tuner, tx.Standard, &upd, 0); err != nil {
			return store.Sample{}, err
		}
		if err := m.store.RecordTransmitter(ctx, upd); err != nil {
			return store.Sample{}, err
		}
	}

	if tx.Standard == hdhr.ATSC3 {
		info, err := m.dev.PLPInfo(l.tuner)
		if err != nil {
			return store.Sample{}, err
		}
		smp.PLPs = info.PLPs
		if smp.Locked && len(info.PLPs) > 0 {
			smp.PLPs, smp.DemodBPS, err = m.measurePLPs(ctx, l, tx.FreqHz, info.PLPs)
			if err != nil {
				return store.Sample{}, err
			}
		}
	}
	return smp, m.store.AddSample(ctx, smp)
}
