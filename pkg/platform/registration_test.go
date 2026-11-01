package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeGateway records the routes registered on its management API. It
// answers 503 until it is "ready", like a gateway that is still starting.
type fakeGateway struct {
	srv    *httptest.Server
	ready  atomic.Bool
	mu     sync.Mutex
	routes map[string]string
}

func newFakeGateway(t *testing.T) *fakeGateway {
	g := &fakeGateway{routes: map[string]string{}}
	g.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/gateway/routes" {
			http.NotFound(w, r)
			return
		}
		if !g.ready.Load() {
			http.Error(w, "starting", http.StatusServiceUnavailable)
			return
		}
		var route struct{ Path, Target string }
		if err := json.NewDecoder(r.Body).Decode(&route); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		g.mu.Lock()
		g.routes[route.Path] = route.Target
		g.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(g.srv.Close)
	return g
}

func (g *fakeGateway) route(path string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.routes[path]
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func publish(t *testing.T, file, addr string) {
	t.Helper()
	if err := WriteFileAtomic(file, []byte(addr), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The gateway starts late, answers errors at first, and later restarts on a
// new address with an empty route table. The service ends up registered
// with the new gateway each time, without being restarted.
func TestKeepRegisteredSurvivesLateStartAndRestart(t *testing.T) {
	dir := t.TempDir()
	addressFile := filepath.Join(dir, "management.url")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var attempts atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		keepRegistered(ctx, Backoff{Initial: 5 * time.Millisecond, Max: 20 * time.Millisecond}, 20*time.Millisecond,
			func(string, error) {}, "gateway routes", addressFile,
			func(ctx context.Context, addr string) error {
				attempts.Add(1)
				return RegisterGatewayRoutes(ctx, addr, "http://127.0.0.1:9999", "/v1/test", "/v2/test")
			})
	}()

	// 1. No gateway yet: nothing to register with, but it keeps trying.
	time.Sleep(50 * time.Millisecond)

	// 2. The gateway publishes its address but isn't ready (503).
	first := newFakeGateway(t)
	publish(t, addressFile, first.srv.URL)
	waitFor(t, "an attempt against the starting gateway", func() bool { return attempts.Load() > 0 })
	if first.route("/v1/test") != "" {
		t.Fatal("route registered while the gateway answered 503")
	}

	// 3. The gateway becomes ready: routes appear.
	first.ready.Store(true)
	waitFor(t, "routes on the first gateway", func() bool {
		return first.route("/v1/test") != "" && first.route("/v2/test") != ""
	})

	// 4. The gateway restarts on a new port with no routes.
	first.srv.Close()
	second := newFakeGateway(t)
	second.ready.Store(true)
	publish(t, addressFile, second.srv.URL)
	waitFor(t, "routes on the restarted gateway", func() bool {
		return second.route("/v1/test") == "http://127.0.0.1:9999" && second.route("/v2/test") != ""
	})

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("KeepRegistered did not return after cancel")
	}
}

func TestRetryBacksOffAndStopsOnCancel(t *testing.T) {
	var waits []time.Duration
	calls := 0
	err := Retry(context.Background(), Backoff{Initial: time.Millisecond, Max: 4 * time.Millisecond},
		func(context.Context) error {
			calls++
			if calls < 5 {
				return errors.New("not yet")
			}
			return nil
		},
		func(n int, err error, wait time.Duration) { waits = append(waits, wait) })
	if err != nil || calls != 5 {
		t.Fatalf("Retry = %v after %d calls, want success on call 5", err, calls)
	}
	want := []time.Duration{time.Millisecond, 2 * time.Millisecond, 4 * time.Millisecond, 4 * time.Millisecond}
	for i := range want {
		if waits[i] != want[i] {
			t.Fatalf("waits = %v, want %v", waits, want)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(20 * time.Millisecond); cancel() }()
	err = Retry(ctx, Backoff{Initial: time.Millisecond, Max: time.Millisecond},
		func(context.Context) error { return errors.New("never") }, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Retry after cancel = %v, want context.Canceled", err)
	}
}

func TestReadAddress(t *testing.T) {
	dir := t.TempDir()
	if _, err := ReadAddress(filepath.Join(dir, "missing.url")); !errors.Is(err, ErrAddressNotPublished) {
		t.Fatalf("missing file: err = %v", err)
	}
	empty := filepath.Join(dir, "empty.url")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadAddress(empty); !errors.Is(err, ErrAddressNotPublished) {
		t.Fatalf("empty file: err = %v", err)
	}
	ok := filepath.Join(dir, "ok.url")
	if err := os.WriteFile(ok, []byte("http://127.0.0.1:1234\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if addr, err := ReadAddress(ok); err != nil || addr != "http://127.0.0.1:1234" {
		t.Fatalf("ReadAddress = %q, %v", addr, err)
	}
}
