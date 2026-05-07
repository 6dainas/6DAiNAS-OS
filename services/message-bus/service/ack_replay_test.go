package service_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/iampmpksamy/6dainas-os/services/message-bus/model"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/service"
)

func newTestACKReplay(t *testing.T) (*service.ACKReplay, func()) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "offsets.db")
	r, err := service.NewACKReplay(dbPath)
	if err != nil {
		t.Fatalf("NewACKReplay: %v", err)
	}
	return r, func() { r.Close(); os.RemoveAll(dir) }
}

func TestACKReplay_GetCursorDefault(t *testing.T) {
	r, cleanup := newTestACKReplay(t)
	defer cleanup()

	if seq := r.GetCursor("sub-new"); seq != 0 {
		t.Errorf("expected cursor 0 for unknown subscriber, got %d", seq)
	}
}

func TestACKReplay_ACKAndCursor(t *testing.T) {
	r, cleanup := newTestACKReplay(t)
	defer cleanup()

	if err := r.ACK("sub-1", 42); err != nil {
		t.Fatalf("ACK: %v", err)
	}
	if seq := r.GetCursor("sub-1"); seq != 42 {
		t.Errorf("expected cursor 42, got %d", seq)
	}

	// ACK lower sequence — must not regress cursor.
	if err := r.ACK("sub-1", 10); err != nil {
		t.Fatalf("ACK regress: %v", err)
	}
	if seq := r.GetCursor("sub-1"); seq != 42 {
		t.Errorf("cursor must not regress below 42, got %d", seq)
	}
}

func TestACKReplay_FilterForReplay(t *testing.T) {
	r, cleanup := newTestACKReplay(t)
	defer cleanup()

	events := make([]model.Event, 10)
	for i := range events {
		events[i] = model.Event{
			SourceID:  "message-bus",
			Name:      "heartbeat",
			Timestamp: int64(i + 1), // Timestamp used as sequence proxy
		}
	}

	// ACK up to sequence 5 — only events 6-10 should replay.
	_ = r.ACK("sub-2", 5)

	replayed := r.FilterForReplay("sub-2", events)
	if len(replayed) != 5 {
		t.Errorf("expected 5 events in replay, got %d", len(replayed))
	}
	if replayed[0].Timestamp != 6 {
		t.Errorf("first replayed event should have Timestamp 6, got %d", replayed[0].Timestamp)
	}
}

func TestACKReplay_FilterForReplay_AllNew(t *testing.T) {
	r, cleanup := newTestACKReplay(t)
	defer cleanup()

	events := []model.Event{
		{SourceID: "local-storage", Name: "disk:added", Timestamp: 1},
		{SourceID: "local-storage", Name: "disk:added", Timestamp: 2},
	}

	// No prior ACK — all events should replay.
	replayed := r.FilterForReplay("sub-new", events)
	if len(replayed) != 2 {
		t.Errorf("expected 2 events, got %d", len(replayed))
	}
}
