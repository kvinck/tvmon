package monitor

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"time"

	"tvmon/internal/atsc3"
	"tvmon/internal/hdhr"
)

// signalingSeconds is how long each PLP selection is captured. LLS tables
// repeat about once a second, so this sees each several times and gives a
// stable bitrate.
const signalingSeconds = 5

// ErrSignalingBusy means signaling is already being read for a transmitter.
var ErrSignalingBusy = errors.New("signaling is already being read for this transmitter")

// Signaling returns the latest signaling snapshot for a transmitter, or nil.
func (m *Monitor) Signaling(freqHz int64) *atsc3.Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.signaling[freqHz]
	if !ok {
		return nil
	}
	return &s
}

// ForgetSignaling drops a transmitter's snapshot.
func (m *Monitor) ForgetSignaling(freqHz int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.signaling, freqHz)
}

// RefreshSignaling captures every decodable PLP selection of an ATSC 3.0
// transmitter, given its PLPs from the latest sample, and keeps the result
// as its current snapshot. With no PLPs known it captures the device's
// default PLP. It returns ErrNoTuner, keeping the previous snapshot, when
// no ATSC 3.0 tuner is free.
func (m *Monitor) RefreshSignaling(ctx context.Context, freqHz int64, plps []hdhr.PLP) (atsc3.Snapshot, error) {
	return m.refreshSignaling(ctx, freqHz, plps, m.candidates(hdhr.ATSC3))
}

// refreshSignaling is RefreshSignaling using only the given tuners.
func (m *Monitor) refreshSignaling(ctx context.Context, freqHz int64, plps []hdhr.PLP, tuners []int) (atsc3.Snapshot, error) {
	m.mu.Lock()
	if m.signalingBusy[freqHz] {
		m.mu.Unlock()
		return atsc3.Snapshot{}, ErrSignalingBusy
	}
	m.signalingBusy[freqHz] = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.signalingBusy, freqHz)
		m.mu.Unlock()
	}()

	groups := PLPGroups(plps)
	if len(groups) == 0 {
		groups = [][]int{nil}
	}
	captured := time.Now()
	captures := make([]atsc3.GroupCapture, 0, len(groups))
	for _, group := range groups {
		if !decoded(plps, group) {
			// The device takes about ten seconds to give up on a selection
			// with no data, so skip ones the latest sample saw fail.
			captures = append(captures, atsc3.GroupCapture{PLPs: group, Err: errNotDecoding})
			continue
		}
		c, err := m.captureGroup(ctx, freqHz, group, tuners)
		if ctx.Err() != nil {
			return atsc3.Snapshot{}, ctx.Err()
		}
		if errors.Is(err, ErrNoTuner) {
			return atsc3.Snapshot{}, err
		}
		if err != nil {
			c = atsc3.GroupCapture{PLPs: group, Err: err}
		}
		captures = append(captures, c)
	}
	snap := atsc3.Build(captured, captures)

	m.mu.Lock()
	m.signaling[freqHz] = snap
	m.mu.Unlock()
	return snap, nil
}

var errNotDecoding = errors.New("not decoding in the latest sample")

// decoded reports whether any PLP of group decoded in the latest sample, or
// whether that is unknown.
func decoded(plps []hdhr.PLP, group []int) bool {
	known := false
	for _, p := range plps {
		if !slices.Contains(group, p.ID) || p.Locked == nil {
			continue
		}
		if *p.Locked {
			return true
		}
		known = true
	}
	return !known
}

func (m *Monitor) captureGroup(ctx context.Context, freqHz int64, plps []int, tuners []int) (atsc3.GroupCapture, error) {
	query := url.Values{"format": {"ipv4-pcap"}, "duration": {strconv.Itoa(signalingSeconds)}}
	deadline := time.Now().Add(tunerReleaseWait)
	for {
		stream, err := m.openStream(ctx, tuners, "signaling", hdhr.CaptureResource(freqHz, plps), query)
		if errors.Is(err, ErrNoTuner) && time.Now().Before(deadline) {
			if err := sleep(ctx, 500*time.Millisecond); err != nil {
				return atsc3.GroupCapture{}, err
			}
			continue
		}
		if err != nil {
			return atsc3.GroupCapture{}, err
		}
		c := atsc3.ReadCapture(stream, plps)
		stream.Close()
		return c, nil
	}
}
