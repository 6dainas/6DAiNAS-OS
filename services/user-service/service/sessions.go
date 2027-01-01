package service

// Signed-in sessions, for the admin pages (#122).
//
// A session is one sign-in on one device. The list lives in memory, and that
// is complete: the key that signs tokens does too, so a restart of this
// service ends every session.

import (
	"sort"
	"sync"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
)

// Session is one signed-in browser or app.
type Session struct {
	ID         string    `json:"id"`
	UserID     int       `json:"user_id"`
	Address    string    `json:"address"`
	Client     string    `json:"client"` // its User-Agent
	SignedInAt time.Time `json:"signed_in_at"`
	LastSeenAt time.Time `json:"last_seen_at"`

	version int64 // token version it was last issued with
}

const (
	maxSessionClient = 256
	// maxUserSessions bounds the list for a script that signs in again and
	// again. Older sessions stay valid until they expire, and signing the
	// account out everywhere still ends them.
	maxUserSessions = 200
)

// SessionList is the list of sessions. The zero value is not usable.
type SessionList struct {
	mu  sync.Mutex
	all map[string]*Session
	now func() time.Time
}

func NewSessionList(now func() time.Time) *SessionList {
	return &SessionList{all: map[string]*Session{}, now: now}
}

// Sessions are the sessions of this service's lifetime.
var Sessions = NewSessionList(time.Now)

// Issued records that tokens were issued for a session: at sign-in, when a
// device renews them, and after a password change.
func (l *SessionList) Issued(id string, userID int, version int64, address, client string) {
	if len(client) > maxSessionClient {
		client = client[:maxSessionClient]
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	s := l.all[id]
	if s == nil {
		l.makeRoom(userID, now)
		s = &Session{ID: id, UserID: userID, SignedInAt: now}
		l.all[id] = s
	}
	s.Address, s.Client, s.LastSeenAt, s.version = address, client, now, version
}

// Seen records a request of a session.
func (l *SessionList) Seen(id, address string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if s := l.all[id]; s != nil {
		s.LastSeenAt, s.Address = l.now(), address
	}
}

// Ended removes a session whose tokens were revoked.
func (l *SessionList) Ended(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.all, id)
}

// Get returns a session that can still be used.
func (l *SessionList) Get(id string) (Session, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if s := l.all[id]; s != nil && !l.over(s, l.now()) {
		return *s, true
	}
	return Session{}, false
}

// List returns the sessions that can still be used, last seen first.
func (l *SessionList) List() []Session {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	list := make([]Session, 0, len(l.all))
	for id, s := range l.all {
		if l.over(s, now) {
			delete(l.all, id)
			continue
		}
		list = append(list, *s)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].LastSeenAt.After(list[j].LastSeenAt) })
	return list
}

// over reports whether none of the session's tokens works any more: the
// account was signed out everywhere, or the last one has expired.
func (l *SessionList) over(s *Session, now time.Time) bool {
	return s.version < platform.TokenVersion(s.UserID) || now.Sub(s.LastSeenAt) > RefreshTokenTTL
}

func (l *SessionList) makeRoom(userID int, now time.Time) {
	count := 0
	var oldest *Session
	for id, s := range l.all {
		if l.over(s, now) {
			delete(l.all, id)
			continue
		}
		if s.UserID != userID {
			continue
		}
		count++
		if oldest == nil || s.LastSeenAt.Before(oldest.LastSeenAt) {
			oldest = s
		}
	}
	if count >= maxUserSessions {
		delete(l.all, oldest.ID)
	}
}
