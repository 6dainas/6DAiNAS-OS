package platform

// Background jobs (#33).
//
// Handlers start long work (installing, updating or removing an app,
// copying or moving files) in a goroutine and answer at once. On SIGTERM,
// ServeUntilShutdown only waits for requests, so the process used to exit
// in the middle of that work: a half-pulled app, a half-copied folder.
// Start such work with Go instead, and call WaitForJobs after the servers
// have stopped: running jobs get time to finish, then their context is
// cancelled and they get a short grace period to clean up.

import (
	"context"
	"sync"
	"time"
)

// Default bounds for WaitForJobs. With ShutdownTimeout they stay under
// systemd's default TimeoutStopSec (90 s), after which systemd kills the
// service.
const (
	JobsTimeout = 50 * time.Second
	JobsGrace   = 10 * time.Second
)

type jobTracker struct {
	mu      sync.Mutex
	running map[uint64]string // id -> name
	nextID  uint64
	idle    chan struct{} // closed while no job runs; replaced when one starts
	ctx     context.Context
	cancel  context.CancelFunc
}

func newJobTracker() *jobTracker {
	ctx, cancel := context.WithCancel(context.Background())
	idle := make(chan struct{})
	close(idle)
	return &jobTracker{running: map[uint64]string{}, idle: idle, ctx: ctx, cancel: cancel}
}

var jobs = newJobTracker()

// Go runs fn in a goroutine as a tracked background job. fn's context keeps
// parent's values (event properties, for example) but not its deadline or
// cancellation, since parent is usually a request that has already been
// answered; it is cancelled only when WaitForJobs runs out of time. name
// shows up in the shutdown log.
func Go(parent context.Context, name string, fn func(ctx context.Context)) {
	jobs.start(parent, name, fn)
}

func (t *jobTracker) start(parent context.Context, name string, fn func(ctx context.Context)) {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(parent))
	stop := context.AfterFunc(t.ctx, cancel)

	t.mu.Lock()
	if len(t.running) == 0 {
		t.idle = make(chan struct{})
	}
	t.nextID++
	id := t.nextID
	t.running[id] = name
	t.mu.Unlock()

	go func() {
		defer func() {
			stop()
			cancel()
			t.mu.Lock()
			delete(t.running, id)
			if len(t.running) == 0 {
				close(t.idle)
			}
			t.mu.Unlock()
		}()
		fn(ctx)
	}()
}

// RunningJobs returns the names of the jobs still running.
func RunningJobs() []string { return jobs.names() }

func (t *jobTracker) names() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	names := make([]string, 0, len(t.running))
	for _, n := range t.running {
		names = append(names, n)
	}
	return names
}

func (t *jobTracker) idleChan() <-chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.idle
}

// WaitForJobs waits up to timeout for the running jobs to finish. Jobs still
// running then have their context cancelled and get up to grace more. It
// returns the names of the jobs that were cancelled and the names of those
// that still hadn't stopped at the end (both empty when everything
// finished in time). Call it once the servers have stopped, so no new jobs
// start.
func WaitForJobs(timeout, grace time.Duration) (cancelled, abandoned []string) {
	return jobs.wait(timeout, grace)
}

func (t *jobTracker) wait(timeout, grace time.Duration) (cancelled, abandoned []string) {
	if t.waitIdle(time.Now().Add(timeout)) {
		return nil, nil
	}
	cancelled = t.names()
	t.cancel()
	if t.waitIdle(time.Now().Add(grace)) {
		return cancelled, nil
	}
	return cancelled, t.names()
}

// waitIdle waits until no job runs, or deadline. A job that starts while
// it waits is waited for too.
func (t *jobTracker) waitIdle(deadline time.Time) bool {
	for {
		idle := t.idleChan()
		timer := time.NewTimer(time.Until(deadline))
		select {
		case <-idle:
			timer.Stop()
			if len(t.names()) == 0 {
				return true
			}
		case <-timer.C:
			return false
		}
	}
}
