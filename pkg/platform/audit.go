package platform

// Audit log (#200): who signed in, and who changed the system.
//
// AuditHandler wraps a service's API. For each request listed in auditRoutes
// it writes one entry once the request has been answered, whether the
// request succeeded, failed or was refused. To audit a new route, add it to
// that table.
//
// Entries hold the time, account, address, action, target and result, and
// nothing else. The target comes from the path or from one named field of
// the request, so a password, token or file can't end up in the log.
//
// The log is a folder per writer with one file per day (UTC). The services
// that run as root share one; the others (gateway, user service) run as
// their own users and each own one, which prepare-service-user.sh makes, so
// none of them can change what another wrote. The user service reads them
// all. Entries are kept for AuditRetention. No API changes or deletes them;
// someone with a root shell on the device still can.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// AuditRetention is how long entries are kept.
const AuditRetention = 365 * 24 * time.Hour

// Results of an audited action.
const (
	AuditOK      = "ok"
	AuditStarted = "started" // accepted; it goes on after the answer
	AuditRefused = "refused" // not signed in, not allowed, or too many tries
	AuditFailed  = "failed"
)

// AuditSystemUser is the user of actions by another 6DAiNAS service or the
// command line.
const AuditSystemUser = "system"

// AuditActionLimit marks the point where a day's file stopped taking entries
// for refused and failed requests.
const AuditActionLimit = "audit.limit"

const (
	auditFilePrefix = "audit-"
	auditFileSuffix = ".jsonl"
	auditDayFormat  = "2006-01-02"
	maxAuditField   = 256
	maxAuditBody    = 64 << 10
	maxAuditLine    = 64 << 10
)

// auditNoiseLimit is the size from which a day's file no longer takes
// refused and failed requests: anyone on the network can cause those, and
// must not be able to fill the disk. Actions that succeed are always kept.
var auditNoiseLimit int64 = 1 << 20

// AuditEntry is one line of the log.
type AuditEntry struct {
	ID      string    `json:"id"` // sorts by time
	Time    time.Time `json:"time"`
	UserID  int       `json:"user_id,omitempty"`
	User    string    `json:"user,omitempty"` // name at the time; "" if not signed in
	Address string    `json:"address,omitempty"`
	Action  string    `json:"action"`
	Target  string    `json:"target,omitempty"`
	Result  string    `json:"result"`
}

// ── Audited requests ─────────────────────────────────────────────────────────

type auditRoute struct {
	method string
	path   string // "*" matches one segment
	action string
	// target is where the target is found: "*" for the matched segment,
	// "user:*" for an account id there, "login" for an account name that
	// is kept only if it exists, else a field of the JSON body or query.
	target string
	// async actions go on after the answer.
	async bool
}

var auditRoutes = []auditRoute{
	// Sign-ins and accounts.
	{http.MethodPost, "/v1/users/login", "user.login", "login", false},
	{http.MethodPost, "/v1/users/register", "user.create", "login", false},
	{http.MethodPut, "/v1/users/current", "user.update", "username", false},
	{http.MethodPut, "/v1/users/current/password", "user.password", "", false},
	{http.MethodDelete, "/v1/users/*", "user.delete", "user:*", false},
	{http.MethodPatch, "/v2/users/*", "user.access", "user:*", false},
	{http.MethodPost, "/v2/users/*/reset-password", "user.password_reset", "user:*", false},
	{http.MethodDelete, "/v2/users/*/sessions", "session.revoke", "user:*", false},
	{http.MethodDelete, "/v2/sessions/*", "session.revoke", "", false},
	{http.MethodPost, "/v2/invitations", "invite.create", "note", false},
	{http.MethodPost, "/v2/invitations/*/renew", "invite.renew", "*", false},
	{http.MethodDelete, "/v2/invitations/*", "invite.revoke", "*", false},
	{http.MethodPost, "/v2/invitations/accept", "invite.accept", "login", false},

	// Shares and network folders.
	{http.MethodPost, "/v1/samba/shares", "share.create", "path", false},
	{http.MethodDelete, "/v1/samba/shares/*", "share.delete", "*", false},
	{http.MethodPut, "/v1/samba/credentials", "share.password", "", false},
	{http.MethodPut, "/v1/samba/recycle-bin", "share.recycle_bin", "", false},
	{http.MethodPost, "/v1/samba/recycle-bin/delete", "share.recycle_delete", "", false},
	{http.MethodPost, "/v1/samba/connections", "storage.network_add", "host", false},
	{http.MethodPost, "/v1/samba/connections/*/connect", "storage.network_add", "*", false},
	{http.MethodDelete, "/v1/samba/connections/*", "storage.network_remove", "*", false},

	// Storage. Adding a cloud drive is recorded by its own handler.
	{http.MethodDelete, "/v1/cloud", "storage.cloud_remove", "mount_point", false},
	{http.MethodPost, "/v1/storage", "storage.create", "path", false},
	{http.MethodPut, "/v1/storage", "storage.format", "path", false},
	{http.MethodDelete, "/v1/storage", "storage.remove", "path", false},
	{http.MethodDelete, "/v1/disks", "storage.unmount", "path", false},
	{http.MethodDelete, "/v1/disks/usb", "storage.unmount", "mount_point", false},
	{http.MethodPut, "/v1/usb/usb-auto-mount", "storage.usb_auto_mount", "state", false},
	{http.MethodPost, "/v2/local_storage/merge", "storage.pool_change", "mount_point", false},
	{http.MethodPost, "/v2/local_storage/merge/init", "storage.pool_change", "mount_point", false},
	{http.MethodPost, "/v2/local_storage/mount", "storage.mount", "mount_point", false},
	{http.MethodPut, "/v2/local_storage/mount", "storage.mount", "mount_point", false},
	{http.MethodDelete, "/v2/local_storage/mount", "storage.unmount", "mount_point", false},

	// Apps.
	{http.MethodPost, "/v2/app_management/compose", "app.install", "", true},
	{http.MethodPut, "/v2/app_management/compose/*", "app.settings", "*", true},
	{http.MethodPatch, "/v2/app_management/compose/*", "app.update", "*", true},
	{http.MethodDelete, "/v2/app_management/compose/*", "app.remove", "*", true},
	{http.MethodPut, "/v2/app_management/compose/*/status", "app.state", "*", true},
	{http.MethodPatch, "/v2/app_management/container/*", "app.update", "*", true},
	{http.MethodPut, "/v1/container/*", "app.settings", "*", true},
	{http.MethodPut, "/v1/container/archive/*", "app.settings", "*", true},
	{http.MethodDelete, "/v1/container/*", "app.remove", "*", true},
	{http.MethodPost, "/v1/container/*/convert", "app.convert", "*", false},
	{http.MethodGet, "/v1/container/*/terminal", "app.terminal", "*", false},
	{http.MethodPost, "/v2/app_management/appstore", "app.source_add", "url", true},
	{http.MethodDelete, "/v2/app_management/appstore/*", "app.source_remove", "*", false},
	{http.MethodPut, "/v2/app_management/global/*", "app.settings", "*", false},
	{http.MethodDelete, "/v2/app_management/global/*", "app.settings", "*", false},

	// The system.
	{http.MethodPost, "/v1/sys/update", "system.update", "", true},
	{http.MethodPut, "/v1/sys/state/off", "system.shutdown", "", true},
	{http.MethodPut, "/v1/sys/state/restart", "system.restart", "", true},
	{http.MethodPost, "/v1/sys/stop", "system.service_restart", "", true},
	{http.MethodPost, "/v1/sys/ssh-login", "system.terminal", "", false},
	{http.MethodPut, "/v1/gateway/port", "system.port", "port", false},
	{http.MethodPut, "/v1/users/alerts/settings", "system.alerts", "", false},

	// Configuration backups (#199). Downloads count too: the file holds the
	// accounts and the apps' passwords.
	{http.MethodPost, "/v1/backup", "system.backup", "", true},
	{http.MethodPut, "/v1/backup/settings", "system.backup_settings", "", false},
	{http.MethodGet, "/v1/backup/archive", "system.backup_download", "id", false},
	{http.MethodPost, "/v1/backup/upload", "system.backup_upload", "", false},
	{http.MethodPost, "/v1/backup/restore", "system.restore", "id", true},
}

// matchAuditRoute returns the audited route a request is for, and the
// segment its "*" stands for. Paths are compared without regard to case,
// because some handlers accept "OFF" for "off".
func matchAuditRoute(r *http.Request) (*auditRoute, string) {
	// Split before decoding, as the routers do: an encoded slash is part
	// of its segment.
	got := strings.Split(r.URL.EscapedPath(), "/")
	for i := range got {
		if s, err := url.PathUnescape(got[i]); err == nil {
			got[i] = s
		}
	}
	for i := range auditRoutes {
		route := &auditRoutes[i]
		if route.method != r.Method {
			continue
		}
		want := strings.Split(route.path, "/")
		if len(want) != len(got) {
			continue
		}
		match, wildcard := true, ""
		for j := range want {
			if want[j] == "*" && got[j] != "" {
				wildcard = got[j]
			} else if !strings.EqualFold(want[j], got[j]) {
				match = false
				break
			}
		}
		if match {
			return route, wildcard
		}
	}
	return nil, ""
}

type auditContextKey struct{}

// auditNote is what a handler may add to its request's entry.
type auditNote struct {
	mu     sync.Mutex
	target string
	write  func(result string) // writes the entry, once
}

func auditNoteOf(r *http.Request) *auditNote {
	note, _ := r.Context().Value(auditContextKey{}).(*auditNote)
	return note
}

// SetAuditTarget names the target of r's entry, for handlers that know it
// better than the request does: a share's folder instead of its number.
func SetAuditTarget(r *http.Request, target string) {
	if note := auditNoteOf(r); note != nil && target != "" {
		note.mu.Lock()
		note.target = target
		note.mu.Unlock()
	}
}

// AuditNow writes r's entry at once, for handlers that end the process.
func AuditNow(r *http.Request, result string) {
	if note := auditNoteOf(r); note != nil {
		note.write(result)
	}
}

// AuditedHandler is an API that AuditHandler wraps.
type AuditedHandler struct {
	http.HandlerFunc
	next http.Handler
}

// Unwrap returns the API itself.
func (h AuditedHandler) Unwrap() http.Handler { return h.next }

// AuditedRoutes returns the method and path of every audited request; "*"
// stands for one segment. For the services' tests.
func AuditedRoutes() (routes [][2]string) {
	for _, r := range auditRoutes {
		routes = append(routes, [2]string{r.method, r.path})
	}
	return routes
}

// AuditHandler writes an entry for every audited request next answers.
func AuditHandler(next http.Handler) AuditedHandler {
	return AuditedHandler{next: next, HandlerFunc: func(w http.ResponseWriter, r *http.Request) {
		pruneAudit(time.Now())
		route, wildcard := matchAuditRoute(r)
		// A dry run changes nothing.
		if route == nil || isDryRun(r) {
			next.ServeHTTP(w, r)
			return
		}

		before := loadRoles()
		target := auditTarget(route, wildcard, r, before)
		system := IsTrustedServiceRequest(r.Header.Get(ServiceTokenHeader), ClientIP(r))
		// The services put the account id here once they have verified the
		// token. Whatever the client sent is not evidence of anything.
		r.Header.Del("user_id")
		// The result is read from the start of the answer.
		r.Header.Del("Accept-Encoding")

		var once sync.Once
		note := &auditNote{target: target}
		header := r.Header
		note.write = func(result string) {
			once.Do(func() {
				note.mu.Lock()
				e := AuditEntry{Address: ClientIP(r), Action: route.action, Target: note.target, Result: result}
				note.mu.Unlock()
				e.UserID, _ = strconv.Atoi(header.Get("user_id"))
				switch {
				case e.UserID > 0:
					// The name from before the request: it may have been
					// changed by it.
					e.User = before.Names[strconv.Itoa(e.UserID)]
				case system:
					e.User = AuditSystemUser
				case route.target == "login" && result == AuditOK:
					// The account that signed in, or was just created.
					e.UserID = userIDByName(e.Target)
					e.User = e.Target
				}
				RecordAudit(e)
			})
		}

		aw := &auditWriter{ResponseWriter: w}
		finished := false
		defer func() {
			result := aw.result(route.async)
			if !finished { // next panicked
				result = AuditFailed
			}
			if route.target == "login" && result == AuditOK {
				// First-run setup: the account did not exist before.
				SetAuditTarget(r, auditTarget(route, wildcard, r, loadRoles()))
			}
			note.write(result)
		}()
		r = r.WithContext(context.WithValue(r.Context(), auditContextKey{}, note))
		next.ServeHTTP(aw, r)
		finished = true
	}}
}

// AuditRefusedRequest writes the entry of an audited request that is refused
// before it reaches its service. Other requests are ignored.
func AuditRefusedRequest(r *http.Request) {
	if route, _ := matchAuditRoute(r); route != nil && !isDryRun(r) {
		RecordAudit(AuditEntry{Address: ClientIP(r), Action: route.action, Result: AuditRefused})
	}
}

func isDryRun(r *http.Request) bool {
	dry, _ := strconv.ParseBool(r.URL.Query().Get("dry_run"))
	return dry
}

func auditTarget(route *auditRoute, wildcard string, r *http.Request, accounts roleState) string {
	switch route.target {
	case "":
		return ""
	case "*":
		return wildcard
	case "user:*":
		if name := accounts.Names[wildcard]; name != "" {
			return name
		}
		return wildcard
	case "login":
		// People type their password into the name field now and then, so a
		// name that is no account's is left out.
		name := auditField(r, "username")
		for _, known := range accounts.Names {
			if name != "" && known == name {
				return name
			}
		}
		return ""
	}
	return auditField(r, route.target)
}

// auditField returns one field of the request's JSON body (an object, or an
// array of objects) or else of its query. The body can still be read after.
func auditField(r *http.Request, field string) string {
	if body := peekBody(r); len(body) > 0 {
		var one map[string]any
		var many []map[string]any
		if json.Unmarshal(body, &one) == nil {
			many = append(many, one)
		} else if json.Unmarshal(body, &many) != nil {
			many = nil
		}
		var values []string
		for _, obj := range many {
			switch v := obj[field].(type) {
			case string:
				values = append(values, v)
			case float64, bool:
				values = append(values, fmt.Sprint(v))
			}
		}
		if len(values) > 0 {
			return strings.Join(values, ", ")
		}
	}
	return redactURL(r.URL.Query().Get(field))
}

// peekBody returns the start of the body and puts it back.
func peekBody(r *http.Request) []byte {
	if p, ok := r.Body.(*peekedBody); ok {
		return p.start
	}
	if r.Body == nil || r.Body == http.NoBody {
		return nil
	}
	start, err := io.ReadAll(io.LimitReader(r.Body, maxAuditBody))
	rest := io.Reader(r.Body)
	if err != nil {
		rest = errReader{err}
	}
	r.Body = &peekedBody{start: start, Reader: io.MultiReader(bytes.NewReader(start), rest), Closer: r.Body}
	return start
}

type peekedBody struct {
	start []byte
	io.Reader
	io.Closer
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

// redactURL drops the parts of a URL that can hold a password or token.
func redactURL(s string) string {
	if !strings.Contains(s, "://") {
		return s
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	u.User, u.RawQuery, u.Fragment = nil, "", ""
	return u.String()
}

// auditWriter notes how a request was answered.
type auditWriter struct {
	http.ResponseWriter
	status int
	start  []byte
}

func (w *auditWriter) WriteHeader(status int) {
	if w.status == 0 && status >= 200 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *auditWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if room := 128 - len(w.start); room > 0 {
		w.start = append(w.start, b[:min(room, len(b))]...)
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the connection.
func (w *auditWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// The v1 APIs answer {"success": <code>, ...}, some with HTTP 200 for errors.
var auditSuccessCode = regexp.MustCompile(`^\s*\{\s*"success"\s*:\s*(\d+)`)

func (w *auditWriter) result(async bool) string {
	switch {
	case w.status == http.StatusUnauthorized, w.status == http.StatusForbidden, w.status == http.StatusTooManyRequests:
		return AuditRefused
	case w.status >= 400:
		return AuditFailed
	}
	if m := auditSuccessCode.FindSubmatch(w.start); m != nil && string(m[1]) != "200" {
		return AuditFailed
	}
	if async {
		return AuditStarted
	}
	return AuditOK
}

// ── Storage ──────────────────────────────────────────────────────────────────

// AuditDir holds the log: <writer>/audit-<day>.jsonl.
func AuditDir() string { return filepath.Join(DataDir(), "audit") }

// auditWriterDir is the folder this process writes to. Services that don't
// run as root are named like their binary, as prepare-service-user.sh is.
func auditWriterDir() string {
	if os.Geteuid() == 0 {
		return filepath.Join(AuditDir(), "root")
	}
	return filepath.Join(AuditDir(), filepath.Base(os.Args[0]))
}

var (
	auditMu        sync.Mutex
	auditPrunedDay string
)

// RecordAudit writes one entry. It fills in the id, the time and, from the
// user id, the name. An entry that can't be written is reported to the
// service log and does not stop the action.
func RecordAudit(e AuditEntry) {
	if err := recordAudit(e, time.Now()); err != nil {
		log.Printf("audit log: %s by user %d was not recorded: %v", e.Action, e.UserID, err)
	}
}

func recordAudit(e AuditEntry, now time.Time) error {
	if e.User == "" && e.UserID > 0 {
		e.User = loadRoles().Names[strconv.Itoa(e.UserID)]
	}
	e.User, e.Target, e.Address = auditText(e.User), auditText(redactURL(e.Target)), auditText(e.Address)

	auditMu.Lock()
	defer auditMu.Unlock()
	// Group-readable: the group is 6dainas, through the folder's setgid bit.
	if err := EnsureDir(AuditDir(), StateDirMode); err != nil {
		return err
	}
	if err := os.MkdirAll(auditWriterDir(), StateDirMode); err != nil {
		return err
	}
	name := filepath.Join(auditWriterDir(), auditFilePrefix+now.UTC().Format(auditDayFormat)+auditFileSuffix)
	f, err := os.OpenFile(name, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o640)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	size := info.Size()
	noise := e.Result == AuditRefused || e.Result == AuditFailed
	if noise && size >= auditNoiseLimit {
		return nil
	}

	var out []byte
	// A power cut can leave half a line; don't add to it.
	if size > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, size-1); err == nil && last[0] != '\n' {
			out = append(out, '\n')
		}
	}
	line, err := auditLine(e, now)
	if err != nil {
		return err
	}
	out = append(out, line...)
	if noise && size+int64(len(out)) >= auditNoiseLimit {
		marker, err := auditLine(AuditEntry{User: AuditSystemUser, Action: AuditActionLimit, Result: AuditOK}, now.Add(1))
		if err != nil {
			return err
		}
		out = append(out, marker...)
	}
	// One write in append mode: entries of different services don't mix.
	if _, err := f.Write(out); err != nil {
		return err
	}
	return f.Sync()
}

func auditLine(e AuditEntry, now time.Time) ([]byte, error) {
	random := make([]byte, 4)
	if _, err := rand.Read(random); err != nil {
		return nil, err
	}
	e.Time = now.UTC()
	e.ID = fmt.Sprintf("%016x%s", now.UnixNano(), hex.EncodeToString(random))
	line, err := json.Marshal(e)
	return append(line, '\n'), err
}

// auditText makes a value safe to store and show: no control characters,
// and not longer than maxAuditField.
func auditText(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, s)
	if runes := []rune(s); len(runes) > maxAuditField {
		return string(runes[:maxAuditField-1]) + "…"
	}
	return s
}

// auditFiles returns the day files in the given writers' folders, by day.
func auditFiles(dirs ...string) (map[string][]string, error) {
	files := map[string][]string{}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			day := strings.TrimSuffix(strings.TrimPrefix(entry.Name(), auditFilePrefix), auditFileSuffix)
			if _, err := time.Parse(auditDayFormat, day); err == nil {
				files[day] = append(files[day], filepath.Join(dir, entry.Name()))
			}
		}
	}
	return files, nil
}

// oldestAuditDay is the first day whose entries are still kept.
func oldestAuditDay(now time.Time) string {
	return now.UTC().Add(-AuditRetention).Format(auditDayFormat)
}

// pruneAudit deletes this process's expired files, at most once a day.
func pruneAudit(now time.Time) {
	auditMu.Lock()
	defer auditMu.Unlock()
	today := now.UTC().Format(auditDayFormat)
	if auditPrunedDay == today {
		return
	}
	auditPrunedDay = today
	files, err := auditFiles(auditWriterDir())
	if err != nil {
		log.Printf("audit log: could not look for expired entries: %v", err)
		return
	}
	for day, names := range files {
		if day >= oldestAuditDay(now) {
			continue
		}
		for _, name := range names {
			if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
				log.Printf("audit log: could not remove %s: %v", name, err)
			}
		}
	}
}

// AuditQuery selects entries. Empty fields match everything.
type AuditQuery struct {
	Action string // an action, or a group such as "user."
	User   string // exact name
	Result string
	Before string // only entries older than this id
	Limit  int
}

// ReadAudit returns the newest matching entries, newest first, and whether
// older ones match too.
func ReadAudit(q AuditQuery) (entries []AuditEntry, more bool, err error) {
	writers, err := filepath.Glob(filepath.Join(AuditDir(), "*"))
	if err != nil {
		return nil, false, err
	}
	files, err := auditFiles(writers...)
	if err != nil {
		return nil, false, err
	}
	days := make([]string, 0, len(files))
	for day := range files {
		if day >= oldestAuditDay(time.Now()) {
			days = append(days, day)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(days)))
	for _, day := range days {
		var found []AuditEntry
		for _, name := range files[day] {
			some, err := readAuditFile(name, q)
			if err != nil {
				return nil, false, err
			}
			found = append(found, some...)
		}
		sort.Slice(found, func(i, j int) bool { return found[i].ID > found[j].ID })
		entries = append(entries, found...)
		if len(entries) > q.Limit {
			return entries[:q.Limit], true, nil
		}
	}
	return entries, false, nil
}

func readAuditFile(name string, q AuditQuery) ([]AuditEntry, error) {
	f, err := os.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil // just expired
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var found []AuditEntry
	scanner := bufio.NewScanner(f)
	scanner.Buffer(nil, maxAuditLine)
	for scanner.Scan() {
		var e AuditEntry
		if json.Unmarshal(scanner.Bytes(), &e) != nil || e.ID == "" {
			continue // half a line, after a power cut
		}
		if (q.Before != "" && e.ID >= q.Before) ||
			(q.User != "" && e.User != q.User) ||
			(q.Result != "" && e.Result != q.Result) {
			continue
		}
		if q.Action != "" && e.Action != q.Action && !(strings.HasSuffix(q.Action, ".") && strings.HasPrefix(e.Action, q.Action)) {
			continue
		}
		found = append(found, e)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return found, nil
}
