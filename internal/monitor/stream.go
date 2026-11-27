package monitor

import (
	"context"
	"errors"
	"io"
	"net/url"
	"sync"
	"time"

	"tvmon/internal/hdhr"
)

// TunerStream is an HTTP stream from a tuner that this application has
// claimed. The device refuses HTTP streams on a lockkey-locked tuner, so a
// stream is not locked; instead the stream itself keeps the tuner busy on the
// device, and the holder entry keeps this application's own leases off it.
type TunerStream struct {
	io.Reader
	Tuner       int
	ContentType string

	body    io.Closer
	release func()
	once    sync.Once
}

// Close ends the stream and frees the tuner.
func (s *TunerStream) Close() error {
	var err error
	s.once.Do(func() {
		err = s.body.Close()
		s.release()
	})
	return err
}

// OpenStream streams resource (see hdhr.Device.OpenStream) from the first
// idle tuner able to receive std. The caller must Close the stream.
func (m *Monitor) OpenStream(ctx context.Context, std hdhr.Standard, holder, resource string, query url.Values) (*TunerStream, error) {
	return m.openStream(ctx, tunerChoice{tuners: m.candidates(std)}, holder, resource, query)
}

// tunerChoice is the tuners a stream may use, in order of preference.
type tunerChoice struct {
	tuners []int
	// background means the stream is background work, which leaves the
	// reserve of idle tuners to other clients.
	background bool
}

// openStream streams resource from the first idle tuner of choice.
func (m *Monitor) openStream(ctx context.Context, choice tunerChoice, holder, resource string, query url.Values) (*TunerStream, error) {
	for _, t := range choice.tuners {
		claimed, err := m.claimFor(choice, t, holder)
		if err != nil {
			return nil, err
		}
		if !claimed {
			continue
		}
		st, err := m.dev.TunerStatus(t)
		if err != nil {
			m.setHolder(t, "")
			return nil, err
		}
		if !st.Idle() {
			m.setHolder(t, "")
			continue
		}
		s, err := m.dev.OpenStream(ctx, t, resource, query)
		if errors.Is(err, hdhr.ErrTunerBusy) {
			// Another client took the tuner between the idle check and the request.
			m.setHolder(t, "")
			continue
		}
		if err != nil {
			m.setHolder(t, "")
			return nil, err
		}
		return &TunerStream{
			Reader:      s.Body,
			Tuner:       t,
			ContentType: s.ContentType,
			body:        s.Body,
			release:     func() { m.setHolder(t, "") },
		}, nil
	}
	return nil, ErrNoTuner
}

func (m *Monitor) claimFor(choice tunerChoice, t int, holder string) (bool, error) {
	if choice.background {
		return m.claimKeepingReserve(t, holder)
	}
	return m.claim(t, holder), nil
}

// openStreamAfterRelease allows the device a moment to free a tuner after
// another survey job has finished using it.
func (m *Monitor) openStreamAfterRelease(ctx context.Context, choice tunerChoice, holder, resource string, query url.Values) (*TunerStream, error) {
	deadline := time.Now().Add(tunerReleaseWait)
	for {
		stream, err := m.openStream(ctx, choice, holder, resource, query)
		if !errors.Is(err, ErrNoTuner) || !time.Now().Before(deadline) {
			return stream, err
		}
		if err := sleep(ctx, 500*time.Millisecond); err != nil {
			return nil, err
		}
	}
}

// claim records holder for tuner unless this application already uses it.
func (m *Monitor) claim(tuner int, holder string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.holders[tuner] != "" {
		return false
	}
	m.holders[tuner] = holder
	return true
}
