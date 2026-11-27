package monitor

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"time"

	"tvmon/internal/atsc1"
	"tvmon/internal/hdhr"
)

const transportSeconds = 8

var ErrTransportBusy = errors.New("transport stream capture is already in progress for this transmitter")

// Transport returns the latest successful capture, or nil before a capture.
func (m *Monitor) Transport(freqHz int64) *atsc1.Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	snapshot, ok := m.transport[freqHz]
	if !ok {
		return nil
	}
	return &snapshot
}

func (m *Monitor) ForgetTransport(freqHz int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.transport, freqHz)
	if cancel := m.transportBusy[freqHz]; cancel != nil {
		cancel()
	}
}

func (m *Monitor) RefreshTransport(ctx context.Context, freqHz int64) (atsc1.Snapshot, error) {
	return m.refreshTransport(ctx, freqHz, tunerChoice{tuners: m.candidates(hdhr.ATSC1)})
}

func (m *Monitor) refreshTransport(ctx context.Context, freqHz int64, choice tunerChoice) (atsc1.Snapshot, error) {
	// The device may need several seconds to lock before the sample begins.
	ctx, cancel := context.WithTimeout(ctx, (transportSeconds+15)*time.Second)
	defer cancel()
	m.mu.Lock()
	if m.transportBusy[freqHz] != nil {
		m.mu.Unlock()
		return atsc1.Snapshot{}, ErrTransportBusy
	}
	m.transportBusy[freqHz] = cancel
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.transportBusy, freqHz)
		m.mu.Unlock()
	}()

	query := url.Values{"duration": {strconv.Itoa(transportSeconds)}}
	stream, err := m.openStreamAfterRelease(ctx, choice, "transport stream", hdhr.CaptureResource(freqHz, nil), query)
	if err != nil {
		return atsc1.Snapshot{}, err
	}
	defer stream.Close()
	snapshot, err := atsc1.Analyze(ctx, stream, time.Now())
	if err != nil {
		return atsc1.Snapshot{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return atsc1.Snapshot{}, err
	}
	m.transport[freqHz] = snapshot
	return snapshot, nil
}
