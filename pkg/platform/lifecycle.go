package platform

// Graceful shutdown (#33).
//
// Services used to end with `if err := s.Serve(l); err != nil { panic(err) }`
// and ignore SIGTERM, so a stop, update or reboot cut off requests in the
// middle of a disk format or a file copy. ServeUntilShutdown serves until the
// process is told to stop, then lets in-flight requests finish within a
// bounded time.

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

// ShutdownTimeout bounds how long a service waits for in-flight requests
// after SIGTERM before it exits anyway. It stays well under systemd's
// default TimeoutStopSec (90 s), after which systemd sends SIGKILL.
const ShutdownTimeout = 20 * time.Second

// SignalContext returns a context that is cancelled on SIGTERM or SIGINT.
// Pass it to background workers so they stop with the service.
func SignalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
}

// Listener pairs a server with the listener it serves on. A service with
// several listeners (TCP and a unix socket, say) passes one per listener.
type Listener struct {
	Server   *http.Server
	Listener net.Listener
}

// ServeUntilShutdown serves every listener until ctx is cancelled or one of
// them fails, then shuts all of them down gracefully: they stop accepting,
// idle connections are closed and in-flight requests get up to timeout to
// finish. It returns the first serve error, or nil after a requested
// shutdown. Hijacked connections (websockets) are not waited for.
func ServeUntilShutdown(ctx context.Context, timeout time.Duration, listeners ...Listener) error {
	serveErr := make(chan error, len(listeners))
	var serving sync.WaitGroup
	for _, l := range listeners {
		serving.Add(1)
		go func(l Listener) {
			defer serving.Done()
			if err := l.Server.Serve(l.Listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
				serveErr <- err
				return
			}
			serveErr <- nil
		}(l)
	}

	var firstErr error
	select {
	case <-ctx.Done():
	case firstErr = <-serveErr:
	}

	servers := make([]*http.Server, 0, len(listeners))
	for _, l := range listeners {
		servers = append(servers, l.Server)
	}
	if err := ShutdownServers(timeout, servers...); err != nil && firstErr == nil {
		firstErr = err
	}
	// A server that was shut down before its Serve call began closes its
	// listener only inside Serve, so wait for every Serve to return.
	serving.Wait()
	return firstErr
}

// ShutdownServers gracefully shuts the servers down in parallel, waiting at
// most timeout in total. Servers still busy at the deadline are closed
// forcibly and context.DeadlineExceeded is returned.
func ShutdownServers(timeout time.Duration, servers ...*http.Server) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
	)
	for _, s := range servers {
		if s == nil {
			continue
		}
		wg.Add(1)
		go func(s *http.Server) {
			defer wg.Done()
			err := s.Shutdown(ctx)
			if err != nil {
				s.Close()
			}
			mu.Lock()
			if err != nil && firstErr == nil {
				firstErr = err
			}
			mu.Unlock()
		}(s)
	}
	wg.Wait()
	return firstErr
}
