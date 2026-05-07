package service_test

import (
	"testing"
	"time"

	"github.com/iampmpksamy/6dainas-os/services/message-bus/model"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/service"
)

func newTestSub(sessionID, connID, srcID, name string) *service.Subscriber {
	return &service.Subscriber{
		SubscriberID:  srcID + ":" + name + ":" + connID,
		ConnectionID:  connID,
		SessionID:     sessionID,
		SourceID:      srcID,
		EventName:     name,
		LastHeartbeat: time.Now().UnixMilli(),
		Ch:            make(chan model.Event, 64),
	}
}

func TestOwnershipRegistry_ClaimEvictsOld(t *testing.T) {
	stop := make(chan struct{})
	defer close(stop)

	reg := service.NewOwnershipRegistry(stop)

	old := newTestSub("sess-1", "conn-A", "local-storage", "disk:added")
	evicted := reg.Claim(old)
	if evicted != nil {
		t.Fatal("first Claim should not evict anything")
	}

	new_ := newTestSub("sess-1", "conn-B", "local-storage", "disk:added")
	evicted = reg.Claim(new_)
	if evicted == nil {
		t.Fatal("second Claim for same session/source/name must return the old subscriber")
	}
	if evicted.ConnectionID != "conn-A" {
		t.Errorf("expected evicted conn-A, got %s", evicted.ConnectionID)
	}
}

func TestOwnershipRegistry_ReleaseSession(t *testing.T) {
	stop := make(chan struct{})
	defer close(stop)

	reg := service.NewOwnershipRegistry(stop)

	for _, name := range []string{"disk:added", "disk:removed", "raid_status"} {
		reg.Claim(newTestSub("sess-2", "conn-X", "local-storage", name))
	}

	if reg.ActiveCount() != 3 {
		t.Fatalf("expected 3 active, got %d", reg.ActiveCount())
	}

	channels := reg.ReleaseSession("sess-2")
	if len(channels) != 3 {
		t.Fatalf("expected 3 channels returned on session release, got %d", len(channels))
	}
	if reg.ActiveCount() != 0 {
		t.Errorf("expected 0 active after release, got %d", reg.ActiveCount())
	}
}

func TestOwnershipRegistry_IdempotentReconnect(t *testing.T) {
	stop := make(chan struct{})
	defer close(stop)

	reg := service.NewOwnershipRegistry(stop)

	for i := 0; i < 5; i++ {
		connID := "conn-" + string(rune('A'+i))
		reg.Claim(newTestSub("sess-3", connID, "message-bus", "heartbeat"))
	}

	// After 5 reconnects, only one active subscriber should exist.
	if reg.ActiveCount() != 1 {
		t.Errorf("idempotent reconnect: expected 1 active subscriber, got %d", reg.ActiveCount())
	}
}
