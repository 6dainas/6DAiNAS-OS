package v1

import (
	"fmt"
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func newTestLimiter() (*loginLimiter, *fakeClock) {
	clock := &fakeClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	return newLoginLimiter(clock.now), clock
}

// failUntilBlocked fails logins until the client has to wait; it returns how
// many attempts were let through.
func failUntilBlocked(l *loginLimiter, client, user string) int {
	for n := 0; n < 1000; n++ {
		if l.begin(client, user) > 0 {
			return n
		}
	}
	return 1000
}

// The point of #35: one client can't keep another one out.
func TestOneClientCannotBlockAnother(t *testing.T) {
	l, _ := newTestLimiter()
	if n := failUntilBlocked(l, "192.168.1.66", "owner"); n != pairFree {
		t.Fatalf("attacker got %d attempts, want %d", n, pairFree)
	}
	if wait := l.begin("192.168.1.10", "owner"); wait != 0 {
		t.Fatalf("owner's device has to wait %v", wait)
	}
	// Machines on one network share an IPv6 prefix; they count separately.
	failUntilBlocked(l, "2001:db8::66", "owner")
	if wait := l.begin("2001:db8::10", "owner"); wait != 0 {
		t.Fatalf("owner's device on the same IPv6 network has to wait %v", wait)
	}
}

func TestLoginBackoffGrowsAndExpires(t *testing.T) {
	l, clock := newTestLimiter()
	failUntilBlocked(l, "192.168.1.66", "owner")
	var waits []time.Duration
	for i := 0; i < 7; i++ {
		wait := l.begin("192.168.1.66", "owner")
		waits = append(waits, wait)
		clock.t = clock.t.Add(wait)
		if again := l.begin("192.168.1.66", "owner"); again != 0 {
			t.Fatalf("still blocked for %v after waiting", again)
		}
	}
	want := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 15 * time.Minute, 15 * time.Minute}
	if fmt.Sprint(waits) != fmt.Sprint(want) {
		t.Fatalf("waits %v, want %v", waits, want)
	}
	clock.t = clock.t.Add(loginWindow + time.Minute)
	if n := failUntilBlocked(l, "192.168.1.66", "owner"); n != pairFree {
		t.Fatalf("%d attempts after a quiet hour, want %d", n, pairFree)
	}
}

func TestSuccessfulLoginClearsOnlyItsOwnFailures(t *testing.T) {
	l, _ := newTestLimiter()
	for i := 0; i < pairFree-1; i++ {
		l.begin("10.0.0.5", "owner")
	}
	l.begin("10.0.0.5", "mallory")
	l.succeeded("10.0.0.5", "mallory")
	if n := failUntilBlocked(l, "10.0.0.5", "owner"); n != 1 {
		t.Fatalf("%d more guesses at owner after signing in to another account, want 1", n)
	}

	for i := 0; i < 100; i++ {
		if wait := l.begin("10.0.0.6", "owner"); wait != 0 {
			t.Fatalf("a client that always succeeds waits %v", wait)
		}
		l.succeeded("10.0.0.6", "owner")
	}
}

func TestTryingManyUsernamesIsLimitedToo(t *testing.T) {
	l, _ := newTestLimiter()
	n := 0
	for ; n < 1000 && l.begin("10.0.0.5", fmt.Sprint("user", n)) == 0; n++ {
	}
	if n != clientFree {
		t.Fatalf("%d attempts over many usernames, want %d", n, clientFree)
	}
}

func TestManyAddressesArePacedButKnownDevicesAreNot(t *testing.T) {
	l, clock := newTestLimiter()
	l.begin("192.168.1.10", "owner")
	l.succeeded("192.168.1.10", "owner")

	allowed := 0
	for i := 0; i < 500; i++ {
		if l.begin(fmt.Sprintf("2001:db8::%x", i+1), "owner") == 0 {
			allowed++
		}
	}
	if allowed != accountClients+1 {
		t.Fatalf("%d guesses from 500 addresses at once, want %d", allowed, accountClients+1)
	}
	if wait := l.begin("192.168.1.10", "owner"); wait != 0 {
		t.Fatalf("the owner's own device waits %v", wait)
	}
	clock.t = clock.t.Add(accountPace)
	if wait := l.begin("192.168.1.11", "owner"); wait != 0 {
		t.Fatalf("a new device waits %v although the pace allows one", wait)
	}
	// Other accounts aren't affected.
	if wait := l.begin("192.168.1.12", "someone"); wait != 0 {
		t.Fatalf("another account waits %v", wait)
	}
}

func TestLoginTablesStayBounded(t *testing.T) {
	l, clock := newTestLimiter()
	for i := 0; i < maxLoginEntries+50; i++ {
		clock.t = clock.t.Add(time.Millisecond)
		l.begin(fmt.Sprintf("2001:db8::%x:%x", i>>16, i&0xffff), fmt.Sprint(i))
	}
	if len(l.pairs) > maxLoginEntries || len(l.clients) > maxLoginEntries || len(l.accounts) > maxLoginEntries {
		t.Fatalf("tables grew to %d, %d, %d", len(l.pairs), len(l.clients), len(l.accounts))
	}
}
