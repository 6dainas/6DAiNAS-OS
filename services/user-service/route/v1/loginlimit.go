package v1

// Login rate limiting (#35).
//
// One limiter used to cover every client, so a single machine on the network
// could keep the owner from signing in. Failed logins are now counted per
// client, and a client that keeps failing waits longer and longer:
//
//   - for one account, after pairFree failures;
//   - over all accounts together, after clientFree failures, so trying many
//     usernames is slowed down too.
//
// Neither affects anyone else. An attacker with many addresses is slowed
// down by a third rule: once accountClients addresses have failed on the same
// account within loginWindow, addresses that have never signed in to it share
// one attempt every accountPace. Addresses that have signed in are exempt, so
// the owner's own devices keep working during such an attack.

import (
	"crypto/sha256"
	"net/netip"
	"sync"
	"time"

	"github.com/IceWhaleTech/CasaOS-UserService/pkg/utils/encryption"
)

const (
	pairFree       = 5
	clientFree     = 20
	loginFirstWait = 30 * time.Second
	loginMaxWait   = 15 * time.Minute
	// loginWindow is how long failures count after the last one.
	loginWindow = time.Hour

	accountClients = 10
	accountPace    = 10 * time.Second
	// loginKnownFor is how long an address stays exempt from accountPace.
	loginKnownFor = 30 * 24 * time.Hour

	// maxLoginEntries bounds each table; the least recently used entry
	// makes room for a new one.
	maxLoginEntries = 10000
)

type (
	// accountKey is a hash, so a long made-up username costs no memory.
	accountKey [sha256.Size]byte
	pairKey    struct {
		client  string
		account accountKey
	}
)

type loginFailures struct {
	count   int
	last    time.Time
	blocked time.Time // no attempt before this time
}

func (f *loginFailures) lastUsed() time.Time { return f.last }

func (f *loginFailures) add(now time.Time, free int) {
	f.count++
	f.last = now
	if over := f.count - free; over >= 0 {
		wait := loginMaxWait
		if over < 5 { // 30 s, 1 min, 2, 4, 8, then 15
			wait = loginFirstWait << over
		}
		f.blocked = now.Add(wait)
	}
}

type loginAccount struct {
	last    time.Time
	failed  map[string]time.Time // clients with recent failures
	nextTry time.Time            // for clients not known to the account
}

func (a *loginAccount) lastUsed() time.Time { return a.last }

type loginKnown struct{ last time.Time }

func (k *loginKnown) lastUsed() time.Time { return k.last }

type loginLimiter struct {
	mu       sync.Mutex
	now      func() time.Time
	pairs    map[pairKey]*loginFailures
	clients  map[string]*loginFailures
	accounts map[accountKey]*loginAccount
	known    map[pairKey]*loginKnown
}

func newLoginLimiter(now func() time.Time) *loginLimiter {
	return &loginLimiter{
		now:      now,
		pairs:    map[pairKey]*loginFailures{},
		clients:  map[string]*loginFailures{},
		accounts: map[accountKey]*loginAccount{},
		known:    map[pairKey]*loginKnown{},
	}
}

var logins = newLoginLimiter(time.Now)

// begin asks to check a password for username sent by client. It returns how
// long the client must wait, or 0 to go ahead. An attempt that may go ahead
// is counted as failed straight away, so requests sent at the same time can't
// all slip through; succeeded takes it back.
func (l *loginLimiter) begin(client, username string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	key := pairKey{clientAddress(client), sha256.Sum256([]byte(username))}

	pair := entry(l.pairs, key, now, loginWindow, func() *loginFailures { return &loginFailures{last: now} })
	total := entry(l.clients, key.client, now, loginWindow, func() *loginFailures { return &loginFailures{last: now} })
	wait := max(pair.blocked.Sub(now), total.blocked.Sub(now))
	if wait > 0 {
		return wait
	}

	account := entry(l.accounts, key.account, now, loginWindow, func() *loginAccount {
		return &loginAccount{last: now, failed: map[string]time.Time{}}
	})
	for c, at := range account.failed {
		if now.Sub(at) > loginWindow {
			delete(account.failed, c)
		}
	}
	known := l.known[key]
	if len(account.failed) >= accountClients && (known == nil || now.Sub(known.last) > loginKnownFor) {
		if wait := account.nextTry.Sub(now); wait > 0 {
			return wait
		}
		account.nextTry = now.Add(accountPace)
	}

	pair.add(now, pairFree)
	total.add(now, clientFree)
	account.last = now
	// Beyond accountClients only the times matter, so the set stays small.
	if _, ok := account.failed[key.client]; ok || len(account.failed) < accountClients {
		account.failed[key.client] = now
	} else {
		refreshOldest(account.failed, now)
	}
	return 0
}

// succeeded records that client knew username's password. Failures on other
// accounts still count: signing in to one's own account must not give a
// client more guesses at someone else's.
func (l *loginLimiter) succeeded(client, username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	key := pairKey{clientAddress(client), sha256.Sum256([]byte(username))}
	if pair := l.pairs[key]; pair != nil {
		if total := l.clients[key.client]; total != nil {
			total.count = max(total.count-pair.count, 0)
			if total.count < clientFree {
				total.blocked = time.Time{}
			}
		}
		delete(l.pairs, key)
	}
	if account := l.accounts[key.account]; account != nil {
		delete(account.failed, key.client)
	}
	entry(l.known, key, now, loginKnownFor, func() *loginKnown { return &loginKnown{} }).last = now
}

// entry returns the table's entry for key, or a new one if there is none or
// it was last used longer than ttl ago. A full table first drops expired
// entries, then the least recently used one.
func entry[K comparable, V interface{ lastUsed() time.Time }](table map[K]V, key K, now time.Time, ttl time.Duration, create func() V) V {
	if v, ok := table[key]; ok {
		if now.Sub(v.lastUsed()) <= ttl {
			return v
		}
		delete(table, key)
	}
	if len(table) >= maxLoginEntries {
		var oldest K
		var oldestAt time.Time
		for k, v := range table {
			at := v.lastUsed()
			if now.Sub(at) > ttl {
				delete(table, k)
			} else if oldestAt.IsZero() || at.Before(oldestAt) {
				oldest, oldestAt = k, at
			}
		}
		if len(table) >= maxLoginEntries {
			delete(table, oldest)
		}
	}
	v := create()
	table[key] = v
	return v
}

func refreshOldest(clients map[string]time.Time, now time.Time) {
	oldest, oldestAt := "", now
	for c, at := range clients {
		if !at.After(oldestAt) {
			oldest, oldestAt = c, at
		}
	}
	clients[oldest] = now
}

// clientAddress is the client's IP address in one spelling. IPv6 clients are
// told apart by the whole address: every machine on a home network shares
// the same /64, so counting per prefix would let one block the others.
func clientAddress(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return "unknown"
	}
	return addr.Unmap().WithZone("").String()
}

// unknownUserHash is a password hash nothing matches, to check against when
// the account doesn't exist.
var unknownUserHash = sync.OnceValue(func() string {
	hash, err := encryption.HashPassword("no account has this password")
	if err != nil {
		return ""
	}
	return hash
})
