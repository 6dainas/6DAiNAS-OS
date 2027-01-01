package platform

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// auditSetup starts an empty log on a device with two accounts.
func auditSetup(t *testing.T) {
	t.Helper()
	t.Setenv(EnvDataDir, t.TempDir())
	t.Setenv(EnvRuntimeDir, t.TempDir())
	if err := SetAccounts(map[int]string{1: RoleAdmin, 2: RoleUser}, map[int]string{1: "priya", 2: "bob"}); err != nil {
		t.Fatal(err)
	}
}

func readAll(t *testing.T) []AuditEntry {
	t.Helper()
	entries, _, err := ReadAudit(AuditQuery{Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

// answer is a service that signs in user (0: nobody) and answers.
func answer(user string, status int, body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user != "" {
			r.Header.Set("user_id", user)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	})
}

func send(h http.Handler, method, path, body string, header ...string) {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	r.RemoteAddr = "192.0.2.7:1234"
	AuditHandler(h).ServeHTTP(httptest.NewRecorder(), r)
}

func TestAuditEntries(t *testing.T) {
	ok := `{"success":200,"message":"ok"}`
	for _, tc := range []struct {
		name, method, path, body string
		user                     string
		status                   int
		answer                   string
		want                     AuditEntry
	}{
		{"sign-in", "POST", "/v1/users/login", `{"username":"priya","password":"hunter2"}`, "", 200, ok,
			AuditEntry{UserID: 1, User: "priya", Action: "user.login", Target: "priya", Result: AuditOK}},
		{"wrong password", "POST", "/v1/users/login", `{"username":"priya","password":"hunter2"}`, "", 400, `{"success":10006}`,
			AuditEntry{Action: "user.login", Target: "priya", Result: AuditFailed}},
		{"password typed as the name", "POST", "/v1/users/login", `{"username":"hunter2","password":"x"}`, "", 400, `{"success":10006}`,
			AuditEntry{Action: "user.login", Result: AuditFailed}},
		{"too many tries", "POST", "/v1/users/login", `{"username":"bob","password":"hunter2"}`, "", 429, "",
			AuditEntry{Action: "user.login", Target: "bob", Result: AuditRefused}},
		{"rename keeps the old name as actor", "PUT", "/v1/users/current", `{"username":"new"}`, "2", 200, ok,
			AuditEntry{UserID: 2, User: "bob", Action: "user.update", Target: "new", Result: AuditOK}},
		{"delete an account", "DELETE", "/v1/users/2", "", "1", 200, ok,
			AuditEntry{UserID: 1, User: "priya", Action: "user.delete", Target: "bob", Result: AuditOK}},
		{"not an admin", "DELETE", "/v1/users/1", "", "2", 403, "",
			AuditEntry{UserID: 2, User: "bob", Action: "user.delete", Target: "priya", Result: AuditRefused}},
		{"not signed in", "POST", "/v1/samba/shares", `[{"path":"/DATA/a"},{"path":"/DATA/b"}]`, "", 401, "",
			AuditEntry{Action: "share.create", Target: "/DATA/a, /DATA/b", Result: AuditRefused}},
		{"an error sent with HTTP 200", "PUT", "/v1/storage", `{"path":"/dev/sdb","password":"hunter2"}`, "1", 200, `{"success":500}`,
			AuditEntry{UserID: 1, User: "priya", Action: "storage.format", Target: "/dev/sdb", Result: AuditFailed}},
		{"target in the query", "DELETE", "/v2/local_storage/mount?mount_point=/mnt/x", "", "1", 200, "{}",
			AuditEntry{UserID: 1, User: "priya", Action: "storage.unmount", Target: "/mnt/x", Result: AuditOK}},
		{"goes on after the answer", "PATCH", "/v2/app_management/compose/jellyfin", "", "1", 200, "{}",
			AuditEntry{UserID: 1, User: "priya", Action: "app.update", Target: "jellyfin", Result: AuditStarted}},
		{"secrets in a URL", "POST", "/v2/app_management/appstore?url=https://me:hunter2@x.test/a.zip%3Ftoken%3Dhunter2", "", "1", 200, "{}",
			AuditEntry{UserID: 1, User: "priya", Action: "app.source_add", Target: "https://x.test/a.zip", Result: AuditStarted}},
		{"other spelling", "PUT", "/v1/sys/state/OFF", "", "1", 200, ok,
			AuditEntry{UserID: 1, User: "priya", Action: "system.shutdown", Result: AuditStarted}},
		{"encoded path", "DELETE", "/v1/users/%32", "", "1", 200, ok,
			AuditEntry{UserID: 1, User: "priya", Action: "user.delete", Target: "bob", Result: AuditOK}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			auditSetup(t)
			send(answer(tc.user, tc.status, tc.answer), tc.method, tc.path, tc.body)
			got := readAll(t)
			if len(got) != 1 {
				t.Fatalf("%d entries, want 1: %+v", len(got), got)
			}
			if got[0].ID == "" || time.Since(got[0].Time) > time.Minute {
				t.Errorf("id or time missing: %+v", got[0])
			}
			tc.want.ID, tc.want.Time, tc.want.Address = got[0].ID, got[0].Time, "192.0.2.7"
			if got[0] != tc.want {
				t.Errorf("got  %+v\nwant %+v", got[0], tc.want)
			}
			files, _ := filepath.Glob(filepath.Join(AuditDir(), "*", "*"))
			for _, f := range files {
				if data, _ := os.ReadFile(f); strings.Contains(string(data), "hunter2") {
					t.Errorf("a secret is in the log: %s", data)
				}
			}
		})
	}
}

func TestAuditLeavesOtherRequestsAlone(t *testing.T) {
	auditSetup(t)
	h := answer("1", 200, "{}")
	send(h, "GET", "/v1/users/current", "")
	send(h, "GET", "/v1/samba/shares", "")
	send(h, "PUT", "/v1/users/current/custom/theme", "{}")
	send(h, "POST", "/v2/app_management/compose?dry_run=true", "name: x")
	if got := readAll(t); len(got) != 0 {
		t.Errorf("entries for requests that change nothing: %+v", got)
	}
}

// TestAuditFirstAccount checks first-run setup, where the account exists only
// once the request is done.
func TestAuditFirstAccount(t *testing.T) {
	t.Setenv(EnvDataDir, t.TempDir())
	t.Setenv(EnvRuntimeDir, t.TempDir())
	send(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = SetAccounts(map[int]string{1: RoleAdmin}, map[int]string{1: "owner"})
		_, _ = io.WriteString(w, `{"success":200}`)
	}), "POST", "/v1/users/register", `{"username":"owner","password":"hunter2"}`)
	if got := readAll(t); len(got) != 1 || got[0].User != "owner" || got[0].UserID != 1 || got[0].Action != "user.create" {
		t.Errorf("got %+v", got)
	}
}

func TestAuditIgnoresClaimedIdentity(t *testing.T) {
	auditSetup(t)
	send(answer("", 401, ""), "POST", "/v1/sys/update", "", "user_id", "1", ServiceTokenHeader, "wrong")
	if got := readAll(t); len(got) != 1 || got[0].User != "" || got[0].UserID != 0 {
		t.Errorf("got %+v", got)
	}
}

// TestAuditKeepsTheBody checks that the handler still gets the whole request.
func TestAuditKeepsTheBody(t *testing.T) {
	auditSetup(t)
	body := `{"path":"/DATA/a","pad":"` + strings.Repeat("x", 2*maxAuditBody) + `"}`
	var got string
	send(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = string(b)
	}), "POST", "/v1/storage", body)
	if got != body {
		t.Errorf("the handler read %d bytes, want %d", len(got), len(body))
	}
}

func TestAuditHandlerNotes(t *testing.T) {
	auditSetup(t)
	send(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		SetAuditTarget(r, "/DATA/photos")
		SetAuditTarget(r, "") // knows nothing better
		AuditNow(r, AuditStarted)
	}), "DELETE", "/v1/samba/shares/3", "")
	got := readAll(t)
	if len(got) != 1 || got[0].Target != "/DATA/photos" || got[0].Result != AuditStarted {
		t.Errorf("got %+v", got)
	}

	func() {
		defer func() { _ = recover() }()
		send(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("x") }), "POST", "/v1/storage", "{}")
	}()
	if got := readAll(t); len(got) != 2 || got[0].Result != AuditFailed {
		t.Errorf("a crashed handler: %+v", got)
	}

	r := httptest.NewRequest("POST", "/v1/sys/update", nil)
	AuditRefusedRequest(r)
	AuditRefusedRequest(httptest.NewRequest("GET", "/v1/sys/version", nil))
	if got := readAll(t); len(got) != 3 || got[0].Result != AuditRefused {
		t.Errorf("refused before its service: %+v", got)
	}
}

func TestReadAuditPagesAndFilters(t *testing.T) {
	auditSetup(t)
	now := time.Now()
	for i, e := range []AuditEntry{
		{UserID: 1, Action: "user.login", Result: AuditOK},
		{UserID: 2, Action: "user.login", Result: AuditOK},
		{UserID: 1, Action: "share.create", Result: AuditRefused},
	} {
		// The first is from the day before.
		if err := recordAudit(e, now.Add(time.Duration(i-1)*24*time.Hour/2)); err != nil {
			t.Fatal(err)
		}
	}
	// A second writer's folder is read too.
	other := filepath.Join(AuditDir(), "6dainas-gateway")
	if err := os.MkdirAll(other, 0o750); err != nil {
		t.Fatal(err)
	}
	line, _ := json.Marshal(AuditEntry{ID: "0000", Action: "system.port", User: "priya", Result: AuditOK})
	name := filepath.Join(other, auditFilePrefix+now.UTC().Format(auditDayFormat)+auditFileSuffix)
	// With half a line at the end, as after a power cut.
	if err := os.WriteFile(name, append(line, "\n{\"id\":\"12"...), 0o640); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		q    AuditQuery
		want int
	}{
		{AuditQuery{}, 4},
		{AuditQuery{Action: "user."}, 2},
		{AuditQuery{Action: "user"}, 0},
		{AuditQuery{Action: "share.create"}, 1},
		{AuditQuery{User: "priya"}, 3},
		{AuditQuery{Result: AuditRefused}, 1},
	} {
		tc.q.Limit = 10
		got, more, err := ReadAudit(tc.q)
		if err != nil || more || len(got) != tc.want {
			t.Errorf("%+v: %d entries, more %v, %v; want %d", tc.q, len(got), more, err, tc.want)
		}
	}

	first, more, _ := ReadAudit(AuditQuery{Action: "user.", Limit: 1})
	if len(first) != 1 || !more || first[0].User != "bob" {
		t.Fatalf("first page: %+v, more %v", first, more)
	}
	second, more, _ := ReadAudit(AuditQuery{Action: "user.", Limit: 1, Before: first[0].ID})
	if len(second) != 1 || more || second[0].User != "priya" {
		t.Errorf("second page: %+v, more %v", second, more)
	}
}

func TestAuditExpires(t *testing.T) {
	auditSetup(t)
	now := time.Now()
	for _, age := range []time.Duration{AuditRetention + 48*time.Hour, AuditRetention - 48*time.Hour} {
		if err := recordAudit(AuditEntry{Action: "user.login", Result: AuditOK}, now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	if got := readAll(t); len(got) != 1 {
		t.Errorf("%d entries shown, want 1", len(got))
	}
	auditPrunedDay = ""
	send(answer("", 200, ""), "GET", "/ping", "")
	files, _ := filepath.Glob(filepath.Join(AuditDir(), "*", "*"))
	if len(files) != 1 {
		t.Errorf("files left: %v", files)
	}
}

// TestAuditNoiseIsLimited checks that refused requests can't fill the disk
// and can't keep real actions out of the log.
func TestAuditNoiseIsLimited(t *testing.T) {
	auditSetup(t)
	defer func(old int64) { auditNoiseLimit = old }(auditNoiseLimit)
	auditNoiseLimit = 2000
	for i := 0; i < 100; i++ {
		RecordAudit(AuditEntry{Action: "user.login", Result: AuditFailed})
	}
	RecordAudit(AuditEntry{UserID: 1, Action: "user.login", Result: AuditOK})
	got := readAll(t)
	if len(got) < 5 || len(got) > 30 || got[0].Result != AuditOK || got[1].Action != AuditActionLimit {
		t.Errorf("%d entries, newest %+v", len(got), got[:2])
	}
}

func TestAuditWritersDontMix(t *testing.T) {
	auditSetup(t)
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			RecordAudit(AuditEntry{UserID: 1, Action: "user.login", Target: strings.Repeat("é\n", 400), Result: AuditOK})
		}()
	}
	wg.Wait()
	got := readAll(t)
	if len(got) != 50 {
		t.Fatalf("%d entries, want 50", len(got))
	}
	if n := len([]rune(got[0].Target)); n != maxAuditField || strings.Contains(got[0].Target, "\n") {
		t.Errorf("target not cleaned: %d runes", n)
	}
	info, err := os.Stat(auditWriterDir())
	if err != nil || info.Mode().Perm()&0o007 != 0 {
		t.Errorf("other accounts can read the log: %v %v", info.Mode(), err)
	}
}

// TestAuditMakesTheDataFolder checks that the first entry on a device
// without a data folder leaves it open to the services' own users.
func TestAuditMakesTheDataFolder(t *testing.T) {
	t.Setenv(EnvDataDir, filepath.Join(t.TempDir(), "data"))
	RecordAudit(AuditEntry{Action: "user.login", Result: AuditOK})
	if info, err := os.Stat(DataDir()); err != nil || info.Mode().Perm() != SharedDirMode {
		t.Errorf("%v %v", info, err)
	}
}
