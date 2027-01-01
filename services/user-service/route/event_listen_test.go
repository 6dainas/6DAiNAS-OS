package route

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-UserService/model"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/config"
	"github.com/IceWhaleTech/CasaOS-UserService/service"
	"golang.org/x/net/websocket"
)

type recordingEvents struct {
	service.EventService
	mu     sync.Mutex
	stored []model.EventModel
}

func (r *recordingEvents) CreateEvemt(m model.EventModel) (model.EventModel, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stored = append(r.stored, m)
	return m, nil
}

func (r *recordingEvents) snapshot() []model.EventModel {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]model.EventModel(nil), r.stored...)
}

type eventsOnlyRepo struct {
	service.Repository
	events *recordingEvents
}

func (r eventsOnlyRepo) Event() service.EventService { return r.events }

func openFDs(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skip("needs /proc/self/fd")
	}
	return len(entries)
}

// startFakeBus serves the message bus's event websocket. Every connection
// gets one event with a 4 KB property and is then closed by the bus, so the
// listener has to reconnect.
func startFakeBus(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var conns atomic.Int32
	srv := httptest.NewServer(websocket.Handler(func(ws *websocket.Conn) {
		n := conns.Add(1)
		big := strings.Repeat("x", 4096)
		msg := fmt.Sprintf(`{"sourceID":"local-storage","name":"local-storage:disk_added","uuid":"event-%d","properties":{"big":%q}}`, n, big)
		_ = websocket.Message.Send(ws, msg)
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "message-bus.url"), []byte(srv.URL), 0o600); err != nil {
		t.Fatal(err)
	}
	old := config.CommonInfo.RuntimePath
	config.CommonInfo.RuntimePath = dir
	t.Cleanup(func() { config.CommonInfo.RuntimePath = old })
	return srv, &conns
}

// #34: events larger than 1 KB arrive whole, the listener keeps reconnecting
// when the bus drops it, and it doesn't leak a connection per reconnect.
func TestEventListenReceivesLargeEventsAndDoesNotLeakConnections(t *testing.T) {
	logger.LogInitConsoleOnly()
	events := &recordingEvents{}
	oldService := service.MyService
	service.MyService = eventsOnlyRepo{events: events}
	t.Cleanup(func() { service.MyService = oldService })

	oldBackoff := eventListenBackoff
	eventListenBackoff.Initial, eventListenBackoff.Max = 5*time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() { eventListenBackoff = oldBackoff })

	_, conns := startFakeBus(t)
	fdsBefore := openFDs(t)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		EventListen(ctx, nil)
	}()

	const reconnects = 30
	deadline := time.Now().Add(10 * time.Second)
	for conns.Load() < reconnects && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond) // let the last reconnect settle
	fdsDuring := openFDs(t)

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("EventListen did not return after its context was cancelled")
	}

	if conns.Load() < reconnects {
		t.Fatalf("listener connected %d times, want at least %d (it should keep reconnecting)", conns.Load(), reconnects)
	}
	if leaked := fdsDuring - fdsBefore; leaked > 5 {
		t.Errorf("%d file descriptors still open after %d reconnects: connections are leaked", leaked, conns.Load())
	}
	stored := events.snapshot()
	if len(stored) < reconnects-1 {
		t.Fatalf("stored %d events from %d connections; events over 1 KB were dropped", len(stored), conns.Load())
	}
	for _, e := range stored {
		if !strings.Contains(e.Properties, strings.Repeat("x", 4096)) {
			t.Fatalf("event %s stored with truncated properties (%d bytes)", e.UUID, len(e.Properties))
		}
	}
}
