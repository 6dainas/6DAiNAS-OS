package route

import (
	"crypto/ecdsa"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	jwtv4 "github.com/golang-jwt/jwt/v4"
)

// signTestToken signs a token the way the user service does since #18.
func signTestToken(t *testing.T, key *ecdsa.PrivateKey, issuer string, userID int, session string) string {
	t.Helper()
	now := time.Now()
	claims := jwt.Claims{Username: "admin", ID: userID, RegisteredClaims: jwtv4.RegisteredClaims{
		ExpiresAt: jwtv4.NewNumericDate(now.Add(time.Hour)),
		IssuedAt:  jwtv4.NewNumericDate(now),
		NotBefore: jwtv4.NewNumericDate(now),
		Issuer:    issuer,
		ID:        platform.TokenID(platform.TokenVersion(userID), session),
	}}
	s, err := jwtv4.NewWithClaims(jwtv4.SigningMethodES256, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func sessionCookie(token string) *http.Cookie {
	return &http.Cookie{Name: platform.BrowserCookieName, Value: token}
}

// Downloads, images and websockets authenticate with the HttpOnly session
// cookie, and only those routes accept it (#18).
func TestSessionCookieWorksOnlyWhereBrowsersCantSendHeaders(t *testing.T) {
	key := testSigningKey(t)
	isolateTokenState(t)
	root := t.TempDir()
	useRouteDataRoot(t, root)
	file := filepath.Join(root, "a.txt")
	_ = os.WriteFile(file, []byte("ok"), 0o644)

	browser := signTestToken(t, key, platform.IssuerBrowser, 1, "s1")
	access := signTestToken(t, key, platform.IssuerAccess, 1, "s1")
	v1 := InitV1Router()

	if code := status(v1, "/v1/image?path="+url.QueryEscape(file), "", sessionCookie(browser)); code == http.StatusUnauthorized {
		t.Errorf("cookie on /v1/image: 401")
	}
	if code := status(v1, "/v1/folder?path="+url.QueryEscape(root), "", sessionCookie(browser)); code != http.StatusUnauthorized {
		t.Errorf("cookie on the JSON API: status %d, want 401", code)
	}
	if code := status(v1, "/v1/folder?path="+url.QueryEscape(root), browser, nil); code != http.StatusUnauthorized {
		t.Errorf("cookie token in the Authorization header: status %d, want 401", code)
	}
	if code := status(v1, "/v1/image?path="+url.QueryEscape(file), "", sessionCookie(access)); code != http.StatusUnauthorized {
		t.Errorf("access token in the cookie: status %d, want 401", code)
	}
	if code := status(InitFile(), "/v3/file?path="+url.QueryEscape(file), "", sessionCookie(browser)); code != http.StatusOK {
		t.Errorf("cookie on /v3/file: status %d", code)
	}
}

// A logout or password change in the user service revokes tokens in every
// service.
func TestRevokedTokensAreRefusedByCoreAPI(t *testing.T) {
	key := testSigningKey(t)
	isolateTokenState(t)
	v1 := InitV1Router()
	const path = "/v1/folder?path=%2Fetc"

	session := signTestToken(t, key, platform.IssuerAccess, 1, "logged-out")
	other := signTestToken(t, key, platform.IssuerAccess, 1, "still-in")
	cookie := signTestToken(t, key, platform.IssuerBrowser, 1, "logged-out")
	if err := platform.RevokeSession("logged-out", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if code := status(v1, path, session, nil); code != http.StatusUnauthorized {
		t.Errorf("logged-out session: status %d, want 401", code)
	}
	if code := status(v1, "/v1/image?path=%2Fx", "", sessionCookie(cookie)); code != http.StatusUnauthorized {
		t.Errorf("logged-out session's cookie: status %d, want 401", code)
	}
	if code := status(v1, path, other, nil); code == http.StatusUnauthorized {
		t.Errorf("another session was revoked too")
	}

	legacy, _ := jwt.GetAccessToken("admin", key, 1) // issued before #18: no session
	if _, err := platform.RevokeUserTokens(1); err != nil {
		t.Fatal(err)
	}
	for name, tok := range map[string]string{"other session": other, "pre-#18 token": legacy} {
		if code := status(v1, path, tok, nil); code != http.StatusUnauthorized {
			t.Errorf("%s after a password change: status %d, want 401", name, code)
		}
	}
}
