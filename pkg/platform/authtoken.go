package platform

// Token rules shared by every service (#18).
//
//   - Token type. Tokens are JWTs signed by the user service; the issuer
//     claim says what a token is for. API requests need an access token:
//     a 7-day refresh token used to be accepted everywhere.
//   - Revocation. Each token carries "<version>.<session>" in its jti claim.
//     Logging out revokes the session; changing the password or deleting
//     the account bumps the user's version, which revokes every token the
//     user holds. The state is a small file the user service writes and
//     every service reads.
//   - Browser session cookie. Browsers can't put an Authorization header on
//     <img>, <video>, downloads or websockets, so those used to carry the
//     access token in the URL, where it ended up in logs. They now use an
//     HttpOnly, SameSite=Strict cookie holding a "browser" token, accepted
//     only on the routes in browserCookieRoutes.

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Token types (the JWT issuer claim).
const (
	IssuerAccess  = "casaos"  // API access, Authorization header
	IssuerRefresh = "refresh" // only for POST /v1/users/refresh
	IssuerBrowser = "browser" // the session cookie, allow-listed routes only
)

// BrowserCookieName is the session cookie.
const BrowserCookieName = "nas_session"

// TokenSourceKey is the echo context key a service's token lookup sets to
// IssuerBrowser when the token came from the session cookie.
const TokenSourceKey = "6dainas_token_source"

var (
	ErrTokenType    = errors.New("wrong token type")
	ErrTokenRevoked = errors.New("token revoked")
)

// AccessLogFormat is echo's default JSON access log with `${path}` instead
// of `${uri}`, so query strings never reach the logs.
const AccessLogFormat = `{"time":"${time_rfc3339_nano}","id":"${id}","remote_ip":"${remote_ip}",` +
	`"host":"${host}","method":"${method}","path":"${path}","user_agent":"${user_agent}",` +
	`"status":${status},"error":"${error}","latency":${latency},"latency_human":"${latency_human}"` +
	`,"bytes_in":${bytes_in},"bytes_out":${bytes_out}}` + "\n"

// TokenID returns the jti for a token of the given user version and session.
func TokenID(version int64, session string) string {
	return strconv.FormatInt(version, 10) + "." + session
}

// ParseTokenID splits a jti made by TokenID. Tokens issued before #18 have
// no jti: version 0, no session.
func ParseTokenID(jti string) (version int64, session string) {
	v, s, ok := strings.Cut(jti, ".")
	if !ok {
		return 0, ""
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return -1, s // malformed: never valid
	}
	return n, s
}

// ExpectedIssuer returns the token type a request must present: the browser
// token when it came from the session cookie (source is the TokenSourceKey
// context value), else an access token.
func ExpectedIssuer(source interface{}) string {
	if s, ok := source.(string); ok && s == IssuerBrowser {
		return IssuerBrowser
	}
	return IssuerAccess
}

// CheckToken is called after a token's signature and expiry were verified.
// It checks that the token is of type want and hasn't been revoked.
func CheckToken(issuer, want string, userID int, jti string) error {
	if subtle.ConstantTimeCompare([]byte(issuer), []byte(want)) != 1 {
		return ErrTokenType
	}
	version, session := ParseTokenID(jti)
	if version < 0 {
		return ErrTokenRevoked
	}
	state := loadRevocations()
	if version < state.Users[strconv.Itoa(userID)] {
		return ErrTokenRevoked
	}
	if session != "" {
		if until, ok := state.Sessions[session]; ok && time.Now().Unix() < until {
			return ErrTokenRevoked
		}
	}
	return nil
}

// ── Revocation state ─────────────────────────────────────────────────────────

type revocationState struct {
	// Users maps a user id to the lowest token version still accepted.
	Users map[string]int64 `json:"users"`
	// Sessions maps a logged-out session to when its revocation can be
	// forgotten (its last token has expired by then).
	Sessions map[string]int64 `json:"sessions"`
}

// TokenRevocationFile holds the revocation state. It is written only by
// the user service.
func TokenRevocationFile() string { return filepath.Join(DataDir(), "auth", "token-revocations.json") }

const revocationReloadInterval = time.Second

var (
	revMu        sync.Mutex
	revState     = revocationState{Users: map[string]int64{}, Sessions: map[string]int64{}}
	revFile      string
	revCheckedAt time.Time
	revInfo      os.FileInfo
)

// loadRevocations returns the current state, re-reading the file when it
// has changed (checked at most once a second). If the file can't be parsed
// the last good state is kept.
func loadRevocations() revocationState {
	revMu.Lock()
	defer revMu.Unlock()
	file := TokenRevocationFile()
	if file == revFile && time.Since(revCheckedAt) < revocationReloadInterval {
		return revState
	}
	revCheckedAt = time.Now()
	info, err := os.Stat(file)
	switch {
	case errors.Is(err, os.ErrNotExist):
		revState = revocationState{Users: map[string]int64{}, Sessions: map[string]int64{}}
		revFile, revInfo = file, nil
		return revState
	case err != nil:
		return revState
	}
	// The file is replaced by rename, so a new inode means new content.
	if file == revFile && revInfo != nil && os.SameFile(info, revInfo) &&
		info.ModTime().Equal(revInfo.ModTime()) && info.Size() == revInfo.Size() {
		return revState
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return revState
	}
	var st revocationState
	if err := json.Unmarshal(data, &st); err != nil {
		return revState
	}
	if st.Users == nil {
		st.Users = map[string]int64{}
	}
	if st.Sessions == nil {
		st.Sessions = map[string]int64{}
	}
	revState, revFile, revInfo = st, file, info
	return revState
}

// TokenVersion returns the version new tokens for userID must carry.
func TokenVersion(userID int) int64 {
	return loadRevocations().Users[strconv.Itoa(userID)]
}

var revWriteMu sync.Mutex

// updateRevocations applies change to the state on disk and saves it.
func updateRevocations(change func(*revocationState)) error {
	revWriteMu.Lock()
	defer revWriteMu.Unlock()

	revMu.Lock()
	revCheckedAt = time.Time{} // force a reload from disk
	revMu.Unlock()
	current := loadRevocations()
	st := revocationState{Users: map[string]int64{}, Sessions: map[string]int64{}}
	for k, v := range current.Users {
		st.Users[k] = v
	}
	now := time.Now().Unix()
	for k, v := range current.Sessions {
		if v > now {
			st.Sessions[k] = v
		}
	}
	change(&st)

	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	file := TokenRevocationFile()
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".token-revocations-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	// 0640: the gateway, which runs as its own user in the 6dainas group,
	// checks roles and revoked tokens too (#24). The user service writes
	// it with that group.
	if err := tmp.Chmod(0o640); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), file); err != nil {
		return err
	}

	revMu.Lock()
	revState, revFile, revCheckedAt = st, file, time.Now()
	if info, err := os.Stat(file); err == nil {
		revInfo = info
	}
	revMu.Unlock()
	return nil
}

// RevokeUserTokens revokes every token userID holds (password change,
// account deletion) and returns the version new tokens must carry.
func RevokeUserTokens(userID int) (int64, error) {
	var version int64
	err := updateRevocations(func(st *revocationState) {
		key := strconv.Itoa(userID)
		st.Users[key]++
		version = st.Users[key]
	})
	return version, err
}

// HighestRevokedUser returns the highest user id whose tokens were ever
// revoked, 0 if none. Deleting an account revokes its tokens, so a new
// account with a higher id never gets the id of a deleted one.
func HighestRevokedUser() int {
	highest := 0
	for key := range loadRevocations().Users {
		if id, err := strconv.Atoi(key); err == nil {
			highest = max(highest, id)
		}
	}
	return highest
}

// RevokeSession revokes every token of one login session (logout). until
// is when the session's last token expires anyway.
func RevokeSession(session string, until time.Time) error {
	if session == "" {
		return errors.New("no session to revoke")
	}
	return updateRevocations(func(st *revocationState) {
		st.Sessions[session] = until.Unix()
	})
}

// ── Browser session cookie ───────────────────────────────────────────────────

// browserCookieRoutes are the only requests the session cookie
// authenticates: downloads, media, images and websocket handshakes, which
// browsers make without an Authorization header. Each is a GET (socket.io
// polling also POSTs), and the gateway refuses other origins (#19).
var browserCookieRoutes = []struct {
	path    string
	prefix  bool // path is a prefix; something must follow it unless bare
	bare    bool // the prefix itself matches too
	suffix  string
	allowed []string
}{
	{path: "/v3/file", allowed: []string{http.MethodGet, http.MethodHead}},
	{path: "/v1/batch", allowed: []string{http.MethodGet}},
	{path: "/v1/image", allowed: []string{http.MethodGet}},
	{path: "/v1/users/avatar", allowed: []string{http.MethodGet}},
	{path: "/v1/users/image", allowed: []string{http.MethodGet}},
	// The API reference pages, which the gateway serves to signed-in
	// admins only (#40).
	{path: "/doc/", prefix: true, allowed: []string{http.MethodGet}},
	{path: "/v1doc/", prefix: true, allowed: []string{http.MethodGet}},
	{path: "/v1/sys/wsssh", allowed: []string{http.MethodGet}},
	{path: "/v1/file/ws", allowed: []string{http.MethodGet}},
	{path: "/v2/casaos/health/logs", allowed: []string{http.MethodGet}},
	{path: "/v1/container/", prefix: true, suffix: "/terminal", allowed: []string{http.MethodGet}},
	{path: "/v2/message_bus/event/", prefix: true, allowed: []string{http.MethodGet}},
	{path: "/v2/message_bus/socket.io/", prefix: true, bare: true, allowed: []string{http.MethodGet, http.MethodPost}},
}

// BrowserCookieAllowed reports whether the session cookie may authenticate
// a request with this method and path.
func BrowserCookieAllowed(method, path string) bool {
	for _, r := range browserCookieRoutes {
		match := path == r.path
		if r.prefix && !match {
			match = strings.HasPrefix(path, r.path) && strings.HasSuffix(path, r.suffix) &&
				len(path) > len(r.path)+len(r.suffix)
		}
		if r.prefix && !r.bare && path == r.path {
			match = false
		}
		if !match {
			continue
		}
		for _, m := range r.allowed {
			if m == method {
				return true
			}
		}
	}
	return false
}

// BrowserCookieToken returns the session cookie's token if the cookie may
// authenticate r, else "".
func BrowserCookieToken(r *http.Request) string {
	if !BrowserCookieAllowed(r.Method, r.URL.Path) {
		return ""
	}
	c, err := r.Cookie(BrowserCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// NewBrowserCookie returns the session cookie for token. secure should be
// true when the browser reached the NAS over HTTPS.
func NewBrowserCookie(token string, maxAge time.Duration, secure bool) *http.Cookie {
	return &http.Cookie{
		Name:     BrowserCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(maxAge.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	}
}

// ClearBrowserCookie returns a cookie that deletes the session cookie.
func ClearBrowserCookie(secure bool) *http.Cookie {
	c := NewBrowserCookie("", 0, secure)
	c.MaxAge = -1
	return c
}
