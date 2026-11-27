package monitor

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
)

// errTunerBusy means a worker's tuner is in use by another client or by
// another part of this application, or is needed to keep the reserve of idle
// tuners, so the worker stops taking jobs and leaves them to other tuners.
var errTunerBusy = errors.New("tuner busy")

// job is one unit of tuner work, such as sampling a transmitter.
type job struct {
	// name identifies the job in logs.
	name string
	// atsc3 means the job needs an ATSC 3.0 capable tuner.
	atsc3 bool
	// run does the work on tuner, which it is responsible for locking or
	// streaming from, and returns errTunerBusy if it cannot.
	run func(ctx context.Context, tuner int) error
}

// pool is a queue of jobs worked by one goroutine per tuner. Running jobs
// may add more, such as a signaling read after a successful sample.
type pool struct {
	mu       sync.Mutex
	cond     *sync.Cond
	queue    []job
	inFlight int
}

func newPool() *pool {
	p := &pool{}
	p.cond = sync.NewCond(&p.mu)
	return p
}

func (p *pool) add(j job) {
	p.mu.Lock()
	p.queue = append(p.queue, j)
	p.mu.Unlock()
	p.cond.Broadcast()
}

// next waits for a job that a tuner can run, and reports false when there
// is no more work for it: nothing suitable is queued and no running job
// can add any.
func (p *pool) next(ctx context.Context, atsc3Tuner bool) (job, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for ctx.Err() == nil {
		if i := pick(p.queue, atsc3Tuner); i >= 0 {
			j := p.queue[i]
			p.queue = slices.Delete(p.queue, i, i+1)
			p.inFlight++
			return j, true
		}
		if p.inFlight == 0 {
			return job{}, false
		}
		p.cond.Wait()
	}
	return job{}, false
}

// pick chooses the queued job a tuner should run next. ATSC 3.0 tuners take
// ATSC 3.0 work first, because no other tuner can do it.
func pick(queue []job, atsc3Tuner bool) int {
	if atsc3Tuner {
		if i := slices.IndexFunc(queue, func(j job) bool { return j.atsc3 }); i >= 0 {
			return i
		}
	}
	return slices.IndexFunc(queue, func(j job) bool { return !j.atsc3 })
}

// finish ends a running job, putting it back at the front of the queue
// when requeue is set.
func (p *pool) finish(j job, requeue bool) {
	p.mu.Lock()
	p.inFlight--
	if requeue {
		p.queue = slices.Insert(p.queue, 0, j)
	}
	p.mu.Unlock()
	p.cond.Broadcast()
}

// run works the queue on every tuner until it is empty, and returns the
// jobs left over because every tuner able to run them was busy.
func (p *pool) run(ctx context.Context, tuners int, atsc3 func(tuner int) bool) []job {
	stop := context.AfterFunc(ctx, p.cond.Broadcast)
	defer stop()
	var wg sync.WaitGroup
	for t := range tuners {
		wg.Go(func() {
			for {
				j, ok := p.next(ctx, atsc3(t))
				if !ok {
					return
				}
				err := j.run(ctx, t)
				if errors.Is(err, errTunerBusy) {
					slog.Info("tuner busy; leaving its work to other tuners", "tuner", t, "job", j.name)
					p.finish(j, true)
					return
				}
				if err != nil && ctx.Err() == nil {
					slog.Warn("tuner job failed", "tuner", t, "job", j.name, "err", err)
				}
				p.finish(j, false)
			}
		})
	}
	wg.Wait()
	return p.queue
}
