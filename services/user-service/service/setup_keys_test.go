package service

import (
	"sync"
	"testing"
	"time"
)

func TestSetupKeysExpireAndClear(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	keys := NewSetupKeys(30*time.Minute, 4)
	keys.now = func() time.Time { return now }

	k, err := keys.Issue()
	if err != nil {
		t.Fatal(err)
	}
	if !keys.Valid(k) {
		t.Fatal("fresh key should be valid")
	}
	if keys.Valid("") || keys.Valid("not-issued") {
		t.Fatal("unknown keys must be invalid")
	}

	now = now.Add(31 * time.Minute)
	if keys.Valid(k) {
		t.Fatal("key should expire after its TTL")
	}

	k2, _ := keys.Issue()
	keys.Clear()
	if keys.Valid(k2) {
		t.Fatal("Clear must invalidate every outstanding key")
	}
}

func TestSetupKeysCapOutstandingKeys(t *testing.T) {
	keys := NewSetupKeys(time.Hour, 3)
	var issued []string
	for i := 0; i < 10; i++ {
		k, err := keys.Issue()
		if err != nil {
			t.Fatal(err)
		}
		issued = append(issued, k)
	}
	if n := keys.Len(); n != 3 {
		t.Fatalf("outstanding keys = %d, want cap of 3", n)
	}
	if !keys.Valid(issued[len(issued)-1]) {
		t.Fatal("newest key must stay valid")
	}
}

func TestSetupKeysConcurrentUse(t *testing.T) {
	// Run with -race: the old global map crashed with concurrent writes.
	keys := NewSetupKeys(time.Hour, 64)
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			k, err := keys.Issue()
			if err != nil {
				t.Error(err)
				return
			}
			keys.Valid(k)
			if k[0] == '0' {
				keys.Clear()
			}
		}()
	}
	wg.Wait()
}
