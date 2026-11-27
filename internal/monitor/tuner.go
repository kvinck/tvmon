package monitor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"tvmon/internal/hdhr"
)

// ErrNoTuner means every suitable tuner is in use by another client.
var ErrNoTuner = errors.New("no idle tuner available")

const pollEvery = 250 * time.Millisecond

// lease is a tuner this application has locked with a lockkey so that DVR
// clients will not be handed the tuner mid-measurement. The lock is renewed
// in the background until release.
type lease struct {
	tuner int
	key   uint32
	// lost is closed when the device reports that the lock is no longer
	// held, such as after another client forced it free.
	lost <-chan struct{}
	// stopRenewal stops the background renewal and waits for it to finish.
	stopRenewal func()
}

// leaseRenewEvery keeps a lease well inside the device's lock timeout: the
// FLEX 4K drops a lock about 30 seconds after the last set made with its
// lockkey, and the reads a measurement makes do not count. A dropped lock
// also makes release fail to untune, leaving the tuner in use.
const leaseRenewEvery = 10 * time.Second

// candidates orders tuners able to receive std. ATSC 1.0 prefers tuners
// without ATSC 3.0 support so the scarcer 3.0 tuners stay free for others.
func (m *Monitor) candidates(std hdhr.Standard) []int {
	var preferred, fallback []int
	for t := range m.tunerCount {
		switch {
		case m.atsc3Tuners[t]:
			fallback = append(fallback, t)
		case std == hdhr.ATSC1:
			preferred = append(preferred, t)
		}
	}
	return append(preferred, fallback...)
}

func (m *Monitor) acquire(std hdhr.Standard, holder string) (lease, error) {
	for _, t := range m.candidates(std) {
		if !m.claim(t, holder) {
			continue // this application is streaming from it
		}
		l, ok, err := m.lockIdle(t)
		if err != nil || !ok {
			m.setHolder(t, "")
			if err != nil {
				return lease{}, err
			}
			continue
		}
		return l, nil
	}
	return lease{}, ErrNoTuner
}

// claimKeepingReserve claims tuner t for background work, reporting false
// when this application already uses it or taking it would leave fewer idle
// tuners than the reserve for other clients.
func (m *Monitor) claimKeepingReserve(t int, holder string) (bool, error) {
	if m.reserve1 == 0 && m.reserve3 == 0 {
		return m.claim(t, holder), nil
	}
	m.reserveMu.Lock()
	defer m.reserveMu.Unlock()
	var idle []int
	for u := range m.tunerCount {
		if u == t || m.Holder(u) != "" {
			continue
		}
		st, err := m.dev.TunerStatus(u)
		if err != nil {
			return false, err
		}
		if st.Idle() {
			idle = append(idle, u)
		}
	}
	if !m.keepsReserve(t, idle) {
		return false, nil
	}
	return m.claim(t, holder), nil
}

// keepsReserve reports whether taking tuner t leaves the reserved number of
// idle tuners, given the other tuners that are idle. The ATSC 3.0 reserve
// only limits taking an ATSC 3.0 tuner, since leaving an ATSC 1.0-only tuner
// unused would not free one.
func (m *Monitor) keepsReserve(t int, idle []int) bool {
	if len(idle) < m.reserve1 {
		return false
	}
	if !m.atsc3Tuners[t] {
		return true
	}
	idle3 := 0
	for _, u := range idle {
		if m.atsc3Tuners[u] {
			idle3++
		}
	}
	return idle3 >= m.reserve3
}

// tunerReleaseWait covers the moment the device takes to free a tuner after
// a stream ends, so back-to-back jobs on one tuner do not find it busy.
const tunerReleaseWait = 3 * time.Second

// lockTuner locks a specific tuner for background work by holder, waiting up
// to tunerReleaseWait for it to become idle without breaking the reserve, and
// returns errTunerBusy if it stays unavailable.
func (m *Monitor) lockTuner(ctx context.Context, t int, holder string) (lease, error) {
	deadline := time.Now().Add(tunerReleaseWait)
	for {
		claimed, err := m.claimKeepingReserve(t, holder)
		if err != nil {
			return lease{}, err
		}
		if claimed {
			l, ok, err := m.lockIdle(t)
			if ok {
				return l, nil
			}
			m.setHolder(t, "")
			if err != nil {
				return lease{}, err
			}
		}
		if time.Now().After(deadline) {
			return lease{}, errTunerBusy
		}
		if err := sleep(ctx, 500*time.Millisecond); err != nil {
			return lease{}, err
		}
	}
}

// lockIdle locks tuner if it is idle, reporting false when it is in use.
func (m *Monitor) lockIdle(t int) (lease, bool, error) {
	st, err := m.dev.TunerStatus(t)
	if err != nil {
		return lease{}, false, err
	}
	if !st.Idle() {
		return lease{}, false, nil
	}
	key := rand.Uint32N(1<<31) + 1
	if err := m.dev.AcquireLock(t, key); err != nil {
		if _, ok := errors.AsType[*hdhr.DeviceError](err); ok {
			return lease{}, false, nil // locked by another client
		}
		return lease{}, false, err
	}
	// Another client may have tuned between the idle check and the lock.
	st, err = m.dev.TunerStatus(t)
	if err != nil || !st.Idle() {
		m.unlock(t, key)
		return lease{}, false, err
	}
	return m.renewLock(t, key), true, nil
}

// renewLock starts renewing the lock on tuner t and returns its lease.
func (m *Monitor) renewLock(t int, key uint32) lease {
	ctx, cancel := context.WithCancel(context.Background())
	lost := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(leaseRenewEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			err := m.dev.RenewLock(t, key)
			if _, ok := errors.AsType[*hdhr.DeviceError](err); ok {
				slog.Warn("tuner lock lost", "tuner", t, "err", err)
				close(lost)
				return
			}
			if err != nil {
				slog.Warn("tuner lock renewal", "tuner", t, "err", err)
			}
		}
	}()
	return lease{tuner: t, key: key, lost: lost, stopRenewal: func() {
		cancel()
		<-done
	}}
}

// release stops renewing l before unlocking, because a renewal that reached
// the device after the unlock would lock the tuner again.
func (m *Monitor) release(l lease) {
	l.stopRenewal()
	m.unlock(l.tuner, l.key)
}

func (m *Monitor) unlock(t int, key uint32) {
	if err := m.dev.Tune(t, "none", key); err != nil {
		slog.Warn("untune failed", "tuner", t, "err", err)
	}
	if err := m.dev.ReleaseLock(t, key); err != nil {
		slog.Warn("lockkey release failed", "tuner", t, "err", err)
	}
	m.setHolder(t, "")
}

func channelString(std hdhr.Standard, freqHz int64, plps []int) string {
	ch := fmt.Sprintf("%s:%d", std.Modulation(), freqHz)
	if len(plps) > 0 {
		ids := make([]string, len(plps))
		for i, id := range plps {
			ids[i] = strconv.Itoa(id)
		}
		ch += ":" + strings.Join(ids, "+")
	}
	return ch
}

// waitLock polls until the demodulator locks or the timeout passes.
func (m *Monitor) waitLock(ctx context.Context, tuner int, timeout time.Duration) (hdhr.TunerStatus, error) {
	deadline := time.Now().Add(timeout)
	for {
		st, err := m.dev.TunerStatus(tuner)
		if err != nil || st.Locked() || time.Now().After(deadline) {
			return st, err
		}
		if err := sleep(ctx, pollEvery); err != nil {
			return st, err
		}
	}
}

func lockTimeout(std hdhr.Standard) time.Duration {
	if std == hdhr.ATSC3 {
		return 5 * time.Second
	}
	return 3 * time.Second
}

// settleTime is how long readings need after lock before they are
// representative: 8VSB symbol error quality reads 0 for roughly the first
// second, and ATSC 3.0 signal power keeps drifting for several seconds.
func settleTime(std hdhr.Standard) time.Duration {
	if std == hdhr.ATSC3 {
		return 5 * time.Second
	}
	return 1500 * time.Millisecond
}

// plpDecodeTimeout bounds the wait for selected PLPs to decode after a
// retune. Robust PLPs with the hybrid time interleaver were observed to take
// about 6 seconds.
const plpDecodeTimeout = 9 * time.Second

// tune tunes with the device's default PLP selection, waits for lock and
// then for readings to settle. It returns the status read after settling.
func (m *Monitor) tune(ctx context.Context, l lease, std hdhr.Standard, freqHz int64) (hdhr.TunerStatus, error) {
	if err := m.dev.Tune(l.tuner, channelString(std, freqHz, nil), l.key); err != nil {
		return hdhr.TunerStatus{}, err
	}
	st, err := m.waitLock(ctx, l.tuner, lockTimeout(std))
	if err != nil || !st.Locked() {
		return st, err
	}
	if err := sleep(ctx, settleTime(std)); err != nil {
		return st, err
	}
	return m.dev.TunerStatus(l.tuner)
}

// PLPGroups returns the PLP selections that together measure every PLP. An
// enhanced-layer (LDM) PLP only decodes together with its core PLP, so it
// is grouped with the lowest-ID core PLP of its subframe. Every other PLP
// is selected alone, because the FLEX 4K loses lock entirely with some
// multi-PLP selections that are each decodable on their own (observed:
// core PLPs 0 and 16 of the same subframe). The first group contains the
// lowest PLP ID, which is what the device decodes by default.
func PLPGroups(plps []hdhr.PLP) [][]int {
	sorted := slices.Clone(plps)
	slices.SortFunc(sorted, func(a, b hdhr.PLP) int { return a.ID - b.ID })
	lowestCore := map[int]int{}
	for _, p := range sorted {
		if _, ok := lowestCore[p.Subframe]; !ok && p.Layer != "enhanced" {
			lowestCore[p.Subframe] = p.ID
		}
	}
	paired := map[int]bool{}
	var groups [][]int
	for _, p := range sorted {
		if p.Layer != "enhanced" {
			continue
		}
		if core, ok := lowestCore[p.Subframe]; ok {
			groups = append(groups, []int{core, p.ID})
			paired[core] = true
		} else {
			groups = append(groups, []int{p.ID})
		}
	}
	for _, p := range sorted {
		if p.Layer != "enhanced" && !paired[p.ID] {
			groups = append(groups, []int{p.ID})
		}
	}
	slices.SortFunc(groups, func(a, b []int) int { return slices.Min(a) - slices.Min(b) })
	return groups
}

// measurePLPs tunes each PLP group in turn and returns plps with Locked set
// to whether each PLP decoded, plus the summed payload rate of all groups.
func (m *Monitor) measurePLPs(ctx context.Context, l lease, freqHz int64, plps []hdhr.PLP) ([]hdhr.PLP, int64, error) {
	out := slices.Clone(plps)
	index := map[int]int{}
	for i, p := range out {
		out[i].Locked = nil
		index[p.ID] = i
	}
	var totalBPS int64
	for _, group := range PLPGroups(plps) {
		reported, err := m.decodePLPs(ctx, l, freqHz, group)
		if err != nil {
			return nil, 0, err
		}
		anyDecoded := false
		for _, id := range group {
			if i, ok := index[id]; ok {
				locked := reported[id] // a PLP missing from the report did not decode
				out[i].Locked = &locked
				anyDecoded = anyDecoded || locked
			}
		}
		if !anyDecoded {
			continue
		}
		// The payload rate is a one-second average that reads 0 or partial
		// right after decoding starts.
		if err := sleep(ctx, 2*time.Second); err != nil {
			return nil, 0, err
		}
		dbg, err := m.dev.TunerDebug(l.tuner)
		if err != nil {
			return nil, 0, err
		}
		totalBPS += dbg.DemodBPS
	}
	return out, totalBPS, nil
}

// decodePLPs retunes an ATSC 3.0 channel to decode the given PLPs and polls
// until all of them decode or plpDecodeTimeout passes. It returns the last
// reported decode status by PLP ID.
func (m *Monitor) decodePLPs(ctx context.Context, l lease, freqHz int64, ids []int) (map[int]bool, error) {
	if err := m.dev.Tune(l.tuner, channelString(hdhr.ATSC3, freqHz, ids), l.key); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(plpDecodeTimeout)
	for {
		info, err := m.dev.PLPInfo(l.tuner)
		if err != nil {
			return nil, err
		}
		reported := map[int]bool{}
		for _, p := range info.PLPs {
			if p.Locked != nil {
				reported[p.ID] = *p.Locked
			}
		}
		all := true
		for _, id := range ids {
			all = all && reported[id]
		}
		if all || time.Now().After(deadline) {
			return reported, nil
		}
		if err := sleep(ctx, 500*time.Millisecond); err != nil {
			return nil, err
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
