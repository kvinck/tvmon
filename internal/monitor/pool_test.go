package monitor

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// tunerLog records which tuner ran each job.
type tunerLog struct {
	mu  sync.Mutex
	ran map[string]int
}

func (l *tunerLog) job(name string, atsc3 bool, then func()) job {
	return job{name: name, atsc3: atsc3, run: func(_ context.Context, tuner int) error {
		// Long enough that every worker is busy at once.
		time.Sleep(5 * time.Millisecond)
		l.mu.Lock()
		l.ran[name] = tuner
		l.mu.Unlock()
		if then != nil {
			then()
		}
		return nil
	}}
}

func isATSC3Tuner(t int) bool { return t < 2 }

func TestPoolRunsATSC3WorkOnlyOnATSC3TunersIncludingAddedJobs(t *testing.T) {
	log := &tunerLog{ran: map[string]int{}}
	p := newPool()
	for i := range 6 {
		name := fmt.Sprintf("sample-%d", i)
		atsc3 := i%2 == 0
		var then func()
		if atsc3 {
			// A successful ATSC 3.0 sample queues its signaling read.
			then = func() { p.add(log.job("signaling-"+name, true, nil)) }
		}
		p.add(log.job(name, atsc3, then))
	}

	if left := p.run(context.Background(), 4, isATSC3Tuner); len(left) != 0 {
		t.Fatalf("left %d jobs", len(left))
	}
	if len(log.ran) != 9 {
		t.Fatalf("ran %d jobs, want 9: %v", len(log.ran), log.ran)
	}
	tunersUsed := map[int]bool{}
	for name, tuner := range log.ran {
		tunersUsed[tuner] = true
		needs3 := strings.HasPrefix(name, "signaling") || name[len(name)-1]%2 == 0
		if needs3 && !isATSC3Tuner(tuner) {
			t.Errorf("%s ran on ATSC 1.0 tuner %d", name, tuner)
		}
	}
	if len(tunersUsed) < 2 {
		t.Errorf("work ran on tuners %v, want it spread across tuners", tunersUsed)
	}
}

func TestPoolMovesWorkOffABusyTuner(t *testing.T) {
	var mu sync.Mutex
	var ran []int
	p := newPool()
	for i := range 4 {
		p.add(job{name: fmt.Sprint(i), atsc3: true, run: func(_ context.Context, tuner int) error {
			if tuner == 0 {
				return errTunerBusy // say, a browser is watching on it
			}
			mu.Lock()
			ran = append(ran, tuner)
			mu.Unlock()
			return nil
		}})
	}
	if left := p.run(context.Background(), 4, isATSC3Tuner); len(left) != 0 {
		t.Fatalf("left %d jobs", len(left))
	}
	if len(ran) != 4 || slices.ContainsFunc(ran, func(tuner int) bool { return tuner != 1 }) {
		t.Errorf("jobs ran on tuners %v, want all 4 on tuner 1", ran)
	}
}

func TestPoolReturnsWorkNoIdleTunerCanRun(t *testing.T) {
	p := newPool()
	busy := func(context.Context, int) error { return errTunerBusy }
	p.add(job{name: "atsc3", atsc3: true, run: busy})
	p.add(job{name: "atsc1", run: func(context.Context, int) error { return nil }})

	done := make(chan []job)
	go func() { done <- p.run(context.Background(), 4, isATSC3Tuner) }()
	select {
	case left := <-done:
		if len(left) != 1 || left[0].name != "atsc3" {
			t.Errorf("left %v, want only the ATSC 3.0 job", left)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("pool did not finish when only busy tuners could run the remaining job")
	}
}
