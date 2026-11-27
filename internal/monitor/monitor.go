// Package monitor drives the tuners: band scans that discover transmitters,
// a periodic survey that samples each known transmitter, and live aim
// sessions for antenna alignment.
package monitor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"tvmon/internal/atsc1"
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
	// ReserveATSC1 and ReserveATSC3 are how many idle tuners able to
	// receive each standard background work leaves free for other clients,
	// such as a DVR. An idle ATSC 3.0 tuner counts toward both.
	ReserveATSC1 int
	ReserveATSC3 int
}

type Monitor struct {
	dev         *hdhr.Device
	store       *store.Store
	tunerCount  int
	atsc3Tuners map[int]bool
	interval    time.Duration
	dwell       time.Duration
	reserve1    int
	reserve3    int
	scanReq     chan struct{}
	surveyReq   chan struct{}

	// reserveMu makes checking the reserve and claiming a tuner one step
	// across background workers, so two cannot both take the last spare.
	reserveMu sync.Mutex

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
	transport     map[int64]atsc1.Snapshot
	transportBusy map[int64]context.CancelFunc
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
		reserve1:      cfg.ReserveATSC1,
		reserve3:      cfg.ReserveATSC3,
		scanReq:       make(chan struct{}, 1),
		surveyReq:     make(chan struct{}, 1),
		activity:      "idle",
		holders:       map[int]string{},
		signaling:     map[int64]atsc3.Snapshot{},
		signalingBusy: map[int64]bool{},
		transport:     map[int64]atsc1.Snapshot{},
		transportBusy: map[int64]context.CancelFunc{},
	}
}

type ScanProgress struct {
	// Done counts RF channels whose result is recorded.
	Done  int `json:"done"`
	Total int `json:"total"`
	// Probing lists the RF channels being probed right now, in order.
	Probing []int `json:"probing"`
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
		p.Probing = slices.Clone(p.Probing)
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
// interval. Scans and surveys take turns, and each spreads its work across
// every idle tuner.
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

// bandScan probes every us-bcast RF channel for ATSC 1.0 and then 3.0 on
// all idle tuners at once, records what was found, and adds locked channels
// as transmitters.
func (m *Monitor) bandScan(ctx context.Context) error {
	scanID, err := m.store.BeginScan(ctx, time.Now())
	if err != nil {
		return err
	}
	total := hdhr.LastRFChannel - hdhr.FirstRFChannel + 1
	m.updateScan(func(s *ScanProgress) { *s = ScanProgress{Total: total, Probing: []int{}} })

	p := newPool()
	for ch := hdhr.FirstRFChannel; ch <= hdhr.LastRFChannel; ch++ {
		p.add(m.probeJob(p, scanID, ch, []hdhr.Standard{hdhr.ATSC1, hdhr.ATSC3}))
	}
	left := p.run(ctx, m.tunerCount, m.ATSC3Capable)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(left) > 0 {
		slog.Warn("band scan skipped channels: every suitable tuner busy or reserved", "channels", len(left))
	}
	return m.store.FinishScan(ctx, scanID, time.Now())
}

// probeJob looks for a transmitter on RF channel ch in each of stds. A tuner
// without ATSC 3.0 support probes only ATSC 1.0 and, finding nothing, queues
// the ATSC 3.0 probe for a tuner that has it.
func (m *Monitor) probeJob(p *pool, scanID int64, ch int, stds []hdhr.Standard) job {
	return job{
		name:  fmt.Sprintf("probe RF %d", ch),
		atsc3: !slices.Contains(stds, hdhr.ATSC1),
		run: func(ctx context.Context, tuner int) error {
			try, rest := stds, []hdhr.Standard(nil)
			if !m.atsc3Tuners[tuner] {
				try = []hdhr.Standard{hdhr.ATSC1}
				rest = slices.DeleteFunc(slices.Clone(stds), func(s hdhr.Standard) bool { return s == hdhr.ATSC1 })
			}
			l, err := m.lockTuner(ctx, tuner, "band scan")
			if err != nil {
				return err
			}
			defer m.release(l)

			m.updateScan(func(s *ScanProgress) {
				s.Probing = append(s.Probing, ch)
				slices.Sort(s.Probing)
			})
			defer m.updateScan(func(s *ScanProgress) {
				s.Probing = slices.DeleteFunc(s.Probing, func(c int) bool { return c == ch })
			})

			point, found, err := m.probe(ctx, l, ch, try)
			if err != nil {
				return err
			}
			if found == nil && len(rest) > 0 {
				p.add(m.probeJob(p, scanID, ch, rest))
				return nil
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
			m.updateScan(func(s *ScanProgress) { s.Done++ })
			return nil
		},
	}
}

// updateScan changes the band scan's progress and the activity shown for it.
func (m *Monitor) updateScan(f func(*ScanProgress)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.scan == nil {
		m.scan = &ScanProgress{}
	}
	f(m.scan)
	m.activity = fmt.Sprintf("band scan: %d/%d channels", m.scan.Done, m.scan.Total)
}

func (m *Monitor) probe(ctx context.Context, l lease, ch int, stds []hdhr.Standard) (store.ScanPoint, *store.TransmitterUpdate, error) {
	freq, _ := hdhr.ChannelCenterHz(ch)
	point := store.ScanPoint{RFChannel: ch, FreqHz: freq}
	for _, std := range stds {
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

// surveyProgress counts finished survey work for the activity shown in the UI.
type surveyProgress struct {
	m                                    *Monitor
	mu                                   sync.Mutex
	total, sampled, details, detailsDone int
}

func (p *surveyProgress) update(f func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f()
	text := fmt.Sprintf("survey: %d/%d sampled", p.sampled, p.total)
	if p.details > 0 {
		text += fmt.Sprintf(", station details %d/%d", p.detailsDone, p.details)
	}
	p.m.setActivity("%s", text)
}

// survey samples every known transmitter on all idle tuners at once, then
// captures transport or signaling details for each transmitter that locked.
func (m *Monitor) survey(ctx context.Context) {
	txs, err := m.store.Transmitters(ctx)
	if err != nil {
		slog.Error("load transmitters", "err", err)
		return
	}
	prog := &surveyProgress{m: m, total: len(txs)}
	prog.update(func() {})
	p := newPool()
	for _, tx := range txs {
		p.add(job{
			name:  fmt.Sprintf("sample RF %d", tx.RFChannel),
			atsc3: tx.Standard == hdhr.ATSC3,
			run: func(ctx context.Context, tuner int) error {
				smp, err := m.sample(ctx, tx, tuner)
				if errors.Is(err, errTunerBusy) {
					return err
				}
				prog.update(func() { prog.sampled++ })
				if err != nil || !smp.Locked {
					return err
				}
				prog.update(func() { prog.details++ })
				p.add(m.detailsJob(tx, smp.PLPs, prog))
				return nil
			},
		})
	}
	if left := p.run(ctx, m.tunerCount, m.ATSC3Capable); len(left) > 0 && ctx.Err() == nil {
		// Not a reception failure, so nothing is recorded for them.
		slog.Info("skipped survey work: every suitable tuner busy or reserved", "jobs", len(left))
	}
	if ctx.Err() != nil {
		return
	}
	now := time.Now()
	m.mu.Lock()
	m.lastSurvey = &now
	m.activity = "idle"
	m.mu.Unlock()
}

const readingEvery = 500 * time.Millisecond

func (m *Monitor) detailsJob(tx store.Transmitter, plps []hdhr.PLP, prog *surveyProgress) job {
	atsc3 := tx.Standard == hdhr.ATSC3
	return job{
		name:  fmt.Sprintf("station details RF %d", tx.RFChannel),
		atsc3: atsc3,
		run: func(ctx context.Context, tuner int) error {
			choice := tunerChoice{tuners: []int{tuner}, background: true}
			var err error
			if atsc3 {
				_, err = m.refreshSignaling(ctx, tx.FreqHz, plps, choice)
			} else {
				_, err = m.refreshTransport(ctx, tx.FreqHz, choice)
			}
			if errors.Is(err, ErrNoTuner) {
				return errTunerBusy
			}
			prog.update(func() { prog.detailsDone++ })
			if errors.Is(err, ErrSignalingBusy) || errors.Is(err, ErrTransportBusy) {
				return nil // someone refreshed it from the UI
			}
			return err
		},
	}
}

// sample measures a transmitter on tuner and records the sample.
func (m *Monitor) sample(ctx context.Context, tx store.Transmitter, tuner int) (store.Sample, error) {
	l, err := m.lockTuner(ctx, tuner, "survey")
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
