package v1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/IceWhaleTech/CasaOS/drivers/base"
	"github.com/IceWhaleTech/CasaOS/drivers/dropbox"
	"github.com/IceWhaleTech/CasaOS/drivers/google_drive"
	"github.com/IceWhaleTech/CasaOS/drivers/onedrive"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/oauthstate"
	"github.com/labstack/echo/v4"
)

// stubRecover replaces the provider exchange and the UI notification, and
// records whether the exchange was attempted.
func stubRecover(t *testing.T, connectErr error) *int {
	t.Helper()
	calls := 0
	oldDrivers, oldNotify := recoverDrivers, notifyRecover
	drivers := map[string]recoverDriver{}
	for name, d := range oldDrivers {
		d.connect = func(ctx context.Context, code string) (string, map[string]string, error) {
			calls++
			return "", nil, connectErr
		}
		drivers[name] = d
	}
	recoverDrivers = drivers
	notifyRecover = func(status, message, driver string) {}
	t.Cleanup(func() { recoverDrivers, notifyRecover = oldDrivers, oldNotify })
	return &calls
}

func callRecover(path string) *httptest.ResponseRecorder {
	e := echo.New()
	e.GET("/v1/recover/:type", GetRecoverStorage)
	e.GET("/v1/recover/:type/", GetRecoverStorage)
	e.GET("/v1/recover/:type/:state", GetRecoverStorage)
	e.GET("/v1/recover/:type/:state/", GetRecoverStorage)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

// The callback only runs for a state issued by the logged-in driver list,
// once (#21).
func TestRecoverCallbackNeedsAnIssuedStateOnce(t *testing.T) {
	calls := stubRecover(t, recoverStepError{"Initialization failure", errors.New("bad code")})

	refused := []string{
		"/v1/recover/GoogleDrive?code=attacker",
		"/v1/recover/GoogleDrive/?code=attacker",
		"/v1/recover/GoogleDrive/0123456789abcdef0123456789abcdef/?code=attacker",
	}
	state, _ := oauthstate.Default.Issue(recoverDropbox, "1")
	refused = append(refused, "/v1/recover/GoogleDrive/"+state+"/?code=attacker") // issued for Dropbox
	for _, path := range refused {
		if rec := callRecover(path); rec.Code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", path, rec.Code)
		}
	}
	if *calls != 0 {
		t.Fatalf("code exchange attempted %d times without a valid state", *calls)
	}

	state, _ = oauthstate.Default.Issue(recoverGoogleDrive, "1")
	path := "/v1/recover/GoogleDrive/" + state + "/?code=real"
	if rec := callRecover(path); rec.Code != http.StatusOK || *calls != 1 {
		t.Fatalf("issued state: status %d, exchanges %d", rec.Code, *calls)
	}
	if rec := callRecover(path); rec.Code != http.StatusForbidden || *calls != 1 {
		t.Fatalf("replayed state: status %d, exchanges %d", rec.Code, *calls)
	}
}

func TestRecoverCallbackEscapesErrorsAndAllowsNoOtherScript(t *testing.T) {
	stubRecover(t, recoverStepError{"Initialization failure", errors.New(`<img src=x onerror=alert(document.cookie)><script>alert(1)</script>`)})
	state, _ := oauthstate.Default.Issue(recoverOnedrive, "1")

	rec := callRecover("/v1/recover/Onedrive/" + state + "/?code=x")
	body := rec.Body.String()
	if strings.Contains(body, "<img") || strings.Contains(body, "<script>alert") {
		t.Fatalf("error reflected unescaped: %s", body)
	}
	if !strings.Contains(body, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatalf("escaped error missing: %s", body)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "script-src 'sha256-") || strings.Contains(csp, "unsafe-inline") {
		t.Fatalf("CSP = %q", csp)
	}
}

// configureOAuth gives the build credentials and a relay for one test.
func configureOAuth(t *testing.T, relay, clientID string) {
	t.Helper()
	vars := []*string{
		&base.OAuthRelayURL,
		&google_drive.ClientID, &google_drive.ClientSecret,
		&dropbox.ClientID, &dropbox.ClientSecret,
		&onedrive.ClientID, &onedrive.ClientSecret,
	}
	for i, v := range vars {
		old := *v
		t.Cleanup(func() { *v = old })
		*v = clientID
		if i == 0 {
			*v = relay
		}
	}
}

// A build without its own OAuth apps or relay offers no cloud drives, rather
// than sending people through someone else's (#21).
func TestDriverListIsEmptyWithoutOwnOAuthApps(t *testing.T) {
	for _, tc := range []struct{ name, relay, clientID string }{
		{"default build", "", ""},
		{"no relay", "", "id"},
		{"plain http relay", "http://relay.example", "id"},
		{"no credentials", "https://relay.example", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configureOAuth(t, tc.relay, tc.clientID)
			rec := httptest.NewRecorder()
			if err := ListDriverInfo(echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/v1/driver", nil), rec)); err != nil {
				t.Fatal(err)
			}
			// The UI reads .length, so it must be [] and not null.
			if !strings.Contains(rec.Body.String(), `"data":[]`) {
				t.Fatalf("body = %s", rec.Body)
			}
		})
	}
}

func TestDriverListBindsAStateToEachAuthURL(t *testing.T) {
	const relay = "https://relay.example/cb"
	configureOAuth(t, relay, "own-app")
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/v1/driver", nil)
	req.Header.Set("user_id", "1")
	rec := httptest.NewRecorder()
	if err := ListDriverInfo(e.NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	var res struct {
		Data []model.Drive `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"Google Drive": recoverGoogleDrive, "Dropbox": recoverDropbox, "OneDrive": recoverOnedrive}
	if len(res.Data) != len(want) {
		t.Fatalf("%d drivers", len(res.Data))
	}
	for _, d := range res.Data {
		recoverType := want[d.Name]
		u, err := url.Parse(d.AuthUrl)
		if err != nil {
			t.Fatalf("%s: %v", d.Name, err)
		}
		if got := u.Query().Get("redirect_uri"); got != relay {
			t.Fatalf("%s: redirect_uri = %q", d.Name, got)
		}
		if got := u.Query().Get("client_id"); got != "own-app" {
			t.Fatalf("%s: client_id = %q", d.Name, got)
		}
		// The relay redirects to "<state>/?code=…"; the state must end in
		// /v1/recover/<type>/<32 hex>.
		m := regexp.MustCompile(`/v1/recover/` + recoverType + `/([0-9a-f]{32})$`).FindStringSubmatch(u.Query().Get("state"))
		if m == nil {
			t.Fatalf("%s: state parameter %q carries no OAuth state", d.Name, u.Query().Get("state"))
		}
		if _, ok := oauthstate.Default.Consume(recoverType, m[1]); !ok {
			t.Fatalf("%s: state in the auth URL was not issued", d.Name)
		}
	}
}

func TestWithOAuthState(t *testing.T) {
	got, ok := withOAuthState("https://x/auth?state=${HOST}%2Fv1%2Frecover%2FDropbox&&force=1", recoverDropbox, "abc")
	if !ok || got != "https://x/auth?state=${HOST}%2Fv1%2Frecover%2FDropbox%2Fabc&&force=1" {
		t.Fatalf("got %q, %v", got, ok)
	}
	if _, ok := withOAuthState("https://x/auth?state=${HOST}%2Fv1%2Frecover%2FDropboxEvil", recoverDropbox, "abc"); ok {
		t.Fatal("matched a longer driver name")
	}
	if _, ok := withOAuthState("https://x/auth", recoverDropbox, "abc"); ok {
		t.Fatal("matched a URL without a callback")
	}
}

func TestRemoteNameIsOneSafePathComponent(t *testing.T) {
	for _, username := range []string{"../../etc/cron.d", "a/b@example.com", ".hidden", "", "x\ny", strings.Repeat("a", 300)} {
		name := remoteName(username, "dropbox")
		if strings.ContainsAny(name, "/\n") || strings.HasPrefix(name, ".") || len(name) > 100 {
			t.Errorf("username %q -> %q", username, name)
		}
	}
	if name := remoteName("alice@example.com", "google_drive"); !strings.HasPrefix(name, "alice_google_drive_") {
		t.Errorf("name = %q", name)
	}
}
