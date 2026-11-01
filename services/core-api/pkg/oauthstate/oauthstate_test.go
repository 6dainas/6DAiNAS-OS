package oauthstate

import (
	"regexp"
	"sync"
	"testing"
	"time"
)

func TestStateIsSingleUseAndBoundToItsDriver(t *testing.T) {
	s := NewStore(time.Minute, 8)
	state, err := s.Issue("GoogleDrive", "1")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(state) {
		t.Fatalf("state %q is not 32 hex characters", state)
	}
	if user, ok := s.Consume("GoogleDrive", state); !ok || user != "1" {
		t.Fatalf("Consume = %q, %v", user, ok)
	}
	if _, ok := s.Consume("GoogleDrive", state); ok {
		t.Fatal("state accepted twice")
	}

	other, _ := s.Issue("GoogleDrive", "1")
	if _, ok := s.Consume("Dropbox", other); ok {
		t.Fatal("state accepted for another driver")
	}
	if _, ok := s.Consume("GoogleDrive", other); ok {
		t.Fatal("a state presented for the wrong driver must be discarded")
	}
}

func TestUnknownAndMalformedStatesAreRefused(t *testing.T) {
	s := NewStore(time.Minute, 8)
	_, _ = s.Issue("GoogleDrive", "1")
	for _, state := range []string{"", "0123456789abcdef0123456789abcdef", "x", "../../etc"} {
		if _, ok := s.Consume("GoogleDrive", state); ok {
			t.Errorf("state %q accepted", state)
		}
	}
}

func TestStatesExpire(t *testing.T) {
	s := NewStore(time.Minute, 8)
	now := time.Now()
	s.now = func() time.Time { return now }
	state, _ := s.Issue("Dropbox", "1")
	now = now.Add(time.Minute)
	if _, ok := s.Consume("Dropbox", state); ok {
		t.Fatal("expired state accepted")
	}
}

func TestPendingStatesAreBounded(t *testing.T) {
	s := NewStore(time.Hour, 3)
	now := time.Now()
	s.now = func() time.Time { now = now.Add(time.Second); return now }
	first, _ := s.Issue("Onedrive", "1")
	var last string
	for i := 0; i < 5; i++ {
		last, _ = s.Issue("Onedrive", "1")
	}
	if len(s.pending) != 3 {
		t.Fatalf("%d pending states, want 3", len(s.pending))
	}
	if _, ok := s.Consume("Onedrive", first); ok {
		t.Fatal("oldest state should have been dropped")
	}
	if _, ok := s.Consume("Onedrive", last); !ok {
		t.Fatal("newest state was dropped")
	}
}

func TestStoreIsSafeForConcurrentUse(t *testing.T) {
	s := NewStore(time.Minute, 1000)
	var wg sync.WaitGroup
	accepted := make(chan struct{}, 100)
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			state, err := s.Issue("GoogleDrive", "1")
			if err != nil {
				t.Error(err)
				return
			}
			// Two concurrent callbacks with the same state: one wins.
			var inner sync.WaitGroup
			for j := 0; j < 2; j++ {
				inner.Add(1)
				go func() {
					defer inner.Done()
					if _, ok := s.Consume("GoogleDrive", state); ok {
						accepted <- struct{}{}
					}
				}()
			}
			inner.Wait()
		}()
	}
	wg.Wait()
	close(accepted)
	n := 0
	for range accepted {
		n++
	}
	if n != 50 {
		t.Fatalf("%d callbacks accepted, want exactly 50", n)
	}
}
