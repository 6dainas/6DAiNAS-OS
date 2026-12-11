package platform

import (
	"context"
	"sort"
	"sync/atomic"
	"testing"
	"time"
)

func useFreshJobs(t *testing.T) *jobTracker {
	t.Helper()
	saved := jobs
	jobs = newJobTracker()
	t.Cleanup(func() { jobs = saved })
	return jobs
}

func TestWaitForJobsReturnsAtOnceWithNoJobs(t *testing.T) {
	useFreshJobs(t)
	start := time.Now()
	cancelled, abandoned := WaitForJobs(time.Second, time.Second)
	if len(cancelled)+len(abandoned) != 0 || time.Since(start) > 100*time.Millisecond {
		t.Fatalf("cancelled %v abandoned %v after %v", cancelled, abandoned, time.Since(start))
	}
}

func TestWaitForJobsLetsRunningJobsFinish(t *testing.T) {
	useFreshJobs(t)
	var done atomic.Bool
	Go(context.Background(), "install app", func(ctx context.Context) {
		select {
		case <-time.After(200 * time.Millisecond):
			done.Store(true)
		case <-ctx.Done():
		}
	})
	cancelled, abandoned := WaitForJobs(2*time.Second, time.Second)
	if !done.Load() || len(cancelled)+len(abandoned) != 0 {
		t.Fatalf("done=%v cancelled %v abandoned %v", done.Load(), cancelled, abandoned)
	}
}

func TestJobsAreCancelledAfterTheTimeout(t *testing.T) {
	useFreshJobs(t)
	var sawCancel atomic.Bool
	Go(context.Background(), "copy files", func(ctx context.Context) {
		<-ctx.Done()
		sawCancel.Store(true)
	})
	cancelled, abandoned := WaitForJobs(100*time.Millisecond, time.Second)
	if !sawCancel.Load() || len(cancelled) != 1 || cancelled[0] != "copy files" || len(abandoned) != 0 {
		t.Fatalf("sawCancel=%v cancelled %v abandoned %v", sawCancel.Load(), cancelled, abandoned)
	}
}

func TestJobsThatIgnoreCancellationAreReported(t *testing.T) {
	useFreshJobs(t)
	release := make(chan struct{})
	defer close(release)
	Go(context.Background(), "stuck", func(context.Context) { <-release })
	Go(context.Background(), "quick", func(context.Context) {})
	start := time.Now()
	cancelled, abandoned := WaitForJobs(50*time.Millisecond, 50*time.Millisecond)
	sort.Strings(cancelled)
	if len(abandoned) != 1 || abandoned[0] != "stuck" {
		t.Fatalf("abandoned %v (cancelled %v)", abandoned, cancelled)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("waited %v, past timeout+grace", took)
	}
}

type ctxKey struct{}

func TestJobsKeepTheParentsValuesButNotItsCancellation(t *testing.T) {
	useFreshJobs(t)
	parent, cancelParent := context.WithCancel(context.WithValue(context.Background(), ctxKey{}, "props"))
	cancelParent() // the request was answered
	got := make(chan string, 1)
	Go(parent, "update app", func(ctx context.Context) {
		if ctx.Err() != nil {
			got <- "cancelled"
			return
		}
		v, _ := ctx.Value(ctxKey{}).(string)
		got <- v
	})
	if v := <-got; v != "props" {
		t.Fatalf("job got %q", v)
	}
	WaitForJobs(time.Second, time.Second)
}

func TestAJobStartedWhileWaitingIsWaitedFor(t *testing.T) {
	useFreshJobs(t)
	var second atomic.Bool
	Go(context.Background(), "first", func(context.Context) {
		Go(context.Background(), "second", func(context.Context) {
			time.Sleep(100 * time.Millisecond)
			second.Store(true)
		})
	})
	cancelled, abandoned := WaitForJobs(2*time.Second, time.Second)
	if !second.Load() || len(cancelled)+len(abandoned) != 0 {
		t.Fatalf("second done=%v cancelled %v abandoned %v", second.Load(), cancelled, abandoned)
	}
}
