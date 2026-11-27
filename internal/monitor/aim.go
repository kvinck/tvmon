package monitor

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"tvmon/internal/hdhr"
)

const (
	aimEvery = time.Second
	// aimIdleTimeout frees the tuner when no browser has polled recently,
	// so a closed tab does not hold a tuner indefinitely.
	aimIdleTimeout = 2 * time.Minute
	aimMaxReadings = 600
)

type AimReading struct {
	Time   time.Time        `json:"time"`
	Status hdhr.TunerStatus `json:"status"`
	PLPs   []hdhr.PLP       `json:"plps"`
}

type AimState struct {
	FreqHz    int64         `json:"freqHz"`
	RFChannel int           `json:"rfChannel"`
	Standard  hdhr.Standard `json:"standard"`
	Tuner     int           `json:"tuner"`
	Started   time.Time     `json:"started"`
	Readings  []AimReading  `json:"readings"`
}

type aimSession struct {
	state    AimState
	lastPoll time.Time
	cancel   context.CancelFunc
	done     chan struct{}
}

// StartAim dedicates a tuner to one transmitter and records a reading every
// second, replacing any running aim session.
func (m *Monitor) StartAim(ctx context.Context, std hdhr.Standard, freqHz int64) error {
	m.StopAim()
	rf, _ := hdhr.ChannelForHz(freqHz)
	l, err := m.acquire(std, "aim")
	if err != nil {
		return err
	}
	if err := m.tuneForAim(ctx, l, std, freqHz); err != nil {
		m.release(l)
		return err
	}
	loopCtx, cancel := context.WithCancel(context.Background())
	sess := &aimSession{
		state:    AimState{FreqHz: freqHz, RFChannel: rf, Standard: std, Tuner: l.tuner, Started: time.Now(), Readings: []AimReading{}},
		lastPoll: time.Now(),
		cancel:   cancel,
		done:     make(chan struct{}),
	}
	m.mu.Lock()
	m.aim = sess
	m.mu.Unlock()
	go m.aimLoop(loopCtx, l, sess)
	return nil
}

// tuneForAim tunes the transmitter and, for ATSC 3.0, selects the first PLP
// group so that an enhanced-layer PLP is decoded together with its core.
func (m *Monitor) tuneForAim(ctx context.Context, l lease, std hdhr.Standard, freqHz int64) error {
	if err := m.dev.Tune(l.tuner, channelString(std, freqHz, nil), l.key); err != nil {
		return err
	}
	st, err := m.waitLock(ctx, l.tuner, lockTimeout(std))
	if err != nil || std != hdhr.ATSC3 || !st.Locked() {
		return err
	}
	info, err := m.dev.PLPInfo(l.tuner)
	if err != nil {
		return err
	}
	if groups := PLPGroups(info.PLPs); len(groups) > 0 && len(groups[0]) > 1 {
		return m.dev.Tune(l.tuner, channelString(std, freqHz, groups[0]), l.key)
	}
	return nil
}

// StopAim ends the aim session, if any, and waits until its tuner is released.
func (m *Monitor) StopAim() {
	m.mu.Lock()
	sess := m.aim
	m.aim = nil
	m.mu.Unlock()
	if sess != nil {
		sess.cancel()
		<-sess.done
	}
}

// Aim returns a copy of the current aim session, or nil when none is running.
func (m *Monitor) Aim() *AimState {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.aim == nil {
		return nil
	}
	m.aim.lastPoll = time.Now()
	s := m.aim.state
	s.Readings = slices.Clone(s.Readings)
	return &s
}

// endAim clears sess as the current session unless StopAim or StartAim
// already replaced it.
func (m *Monitor) endAim(sess *aimSession) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.aim == sess {
		m.aim = nil
	}
}

func (m *Monitor) aimLoop(ctx context.Context, l lease, sess *aimSession) {
	defer close(sess.done)
	defer m.release(l)
	ticker := time.NewTicker(aimEvery)
	defer ticker.Stop()
	// Readings taken before the signal settles would show a false peak.
	settled := time.Now().Add(settleTime(sess.state.Standard))
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		// A session only reads after tuning, and the device drops a lock
		// that sees no keyed sets for about 30 seconds. A dropped lock
		// leaves release unable to untune, so the tuner would stay in use.
		if err := m.dev.RenewLock(l.tuner, l.key); err != nil {
			if _, ok := errors.AsType[*hdhr.DeviceError](err); ok {
				slog.Warn("aim lost its tuner lock; ending session", "tuner", l.tuner, "err", err)
				m.endAim(sess)
				return
			}
			slog.Warn("aim lock renewal", "tuner", l.tuner, "err", err)
		}
		if time.Now().Before(settled) {
			continue
		}

		m.mu.Lock()
		idle := time.Since(sess.lastPoll) > aimIdleTimeout
		m.mu.Unlock()
		if idle {
			slog.Info("aim session idle; releasing tuner", "tuner", l.tuner)
			m.endAim(sess)
			return
		}

		reading := AimReading{Time: time.Now(), PLPs: []hdhr.PLP{}}
		st, err := m.dev.TunerStatus(l.tuner)
		if err != nil {
			slog.Warn("aim status", "err", err)
			continue
		}
		reading.Status = st
		if sess.state.Standard == hdhr.ATSC3 {
			if info, err := m.dev.PLPInfo(l.tuner); err == nil {
				reading.PLPs = info.PLPs
			}
		}

		m.mu.Lock()
		rs := append(sess.state.Readings, reading)
		if len(rs) > aimMaxReadings {
			rs = rs[len(rs)-aimMaxReadings:]
		}
		sess.state.Readings = rs
		m.mu.Unlock()
	}
}
