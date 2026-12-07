//go:build unix

package platform

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func listenTCP(t *testing.T) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// SIGTERM lets an in-flight request finish, then the server stops.
func TestServeUntilShutdownDrainsInFlightRequestOnSIGTERM(t *testing.T) {
	ctx, stop := SignalContext()
	defer stop()

	started := make(chan struct{})
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		time.Sleep(300 * time.Millisecond) // a slow operation, e.g. a format
		io.WriteString(w, "finished")
	})}
	l := listenTCP(t)
	addr := l.Addr().String()

	served := make(chan error, 1)
	go func() { served <- ServeUntilShutdown(ctx, 5*time.Second, Listener{srv, l}) }()

	type result struct {
		body string
		err  error
	}
	resp := make(chan result, 1)
	go func() {
		r, err := http.Get("http://" + addr + "/")
		if err != nil {
			resp <- result{err: err}
			return
		}
		defer r.Body.Close()
		b, err := io.ReadAll(r.Body)
		resp <- result{string(b), err}
	}()

	<-started
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-served:
		if err != nil {
			t.Fatalf("ServeUntilShutdown = %v, want nil after SIGTERM", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop after SIGTERM")
	}

	r := <-resp
	if r.err != nil || r.body != "finished" {
		t.Fatalf("in-flight request got %q, %v; want it to finish", r.body, r.err)
	}
	if _, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		t.Fatal("listener still accepts connections after shutdown")
	}
}

// A request that never finishes can't hold the service up past the timeout.
func TestServeUntilShutdownIsBounded(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	release := make(chan struct{})
	defer close(release)
	started := make(chan struct{})
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
	})}
	l := listenTCP(t)

	served := make(chan error, 1)
	go func() { served <- ServeUntilShutdown(ctx, 200*time.Millisecond, Listener{srv, l}) }()
	go http.Get("http://" + l.Addr().String() + "/")
	<-started

	begin := time.Now()
	cancel()
	select {
	case err := <-served:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v, want DeadlineExceeded for a stuck request", err)
		}
		if waited := time.Since(begin); waited > 2*time.Second {
			t.Fatalf("shutdown took %s, want about the 200ms timeout", waited)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown was not bounded by the timeout")
	}
}

// Every listener is shut down: here a TCP listener and a unix socket, as in
// the message bus.
func TestServeUntilShutdownStopsEveryListener(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })

	tcp := listenTCP(t)
	sock := filepath.Join(t.TempDir(), "bus.sock")
	unix, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}

	served := make(chan error, 1)
	go func() {
		served <- ServeUntilShutdown(ctx, time.Second,
			Listener{&http.Server{Handler: ok}, tcp},
			Listener{&http.Server{Handler: ok}, unix},
		)
	}()

	// both serve
	if _, err := http.Get("http://" + tcp.Addr().String() + "/"); err != nil {
		t.Fatal(err)
	}
	if c, err := net.Dial("unix", sock); err != nil {
		t.Fatal(err)
	} else {
		c.Close()
	}

	cancel()
	if err := <-served; err != nil {
		t.Fatalf("ServeUntilShutdown = %v", err)
	}
	if _, err := net.DialTimeout("tcp", tcp.Addr().String(), time.Second); err == nil {
		t.Error("TCP listener still open")
	}
	if _, err := net.Dial("unix", sock); err == nil {
		t.Error("unix socket still accepting")
	}
}

// If one listener fails, the others are shut down and the error returned.
func TestServeUntilShutdownReturnsServeError(t *testing.T) {
	good := listenTCP(t)
	bad := listenTCP(t)
	bad.Close() // Serve on a closed listener fails at once

	err := ServeUntilShutdown(context.Background(), time.Second,
		Listener{&http.Server{}, good},
		Listener{&http.Server{}, bad},
	)
	if err == nil {
		t.Fatal("expected the serve error")
	}
	if _, err := net.DialTimeout("tcp", good.Addr().String(), time.Second); err == nil {
		t.Error("healthy listener was not shut down after the other failed")
	}
}
