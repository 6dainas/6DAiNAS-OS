package route

import (
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/external"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"go.uber.org/zap"
)

// checkToken verifies a token: signed by this device's user service, of the
// expected kind (issuer), and not revoked.
func checkToken(runtimePath, token, issuer string) (*jwt.Claims, error) {
	valid, claims, err := jwt.Validate(token, func() (*ecdsa.PublicKey, error) { return external.GetPublicKey(runtimePath) })
	if err != nil {
		return nil, err
	}
	if !valid || claims == nil {
		return nil, errors.New("invalid token")
	}
	if err := platform.CheckToken(claims.Issuer, issuer, claims.ID, claims.RegisteredClaims.ID); err != nil {
		return nil, err
	}
	return claims, nil
}

// isAdmin reports whether a request to the gateway itself, not to a service
// behind it, comes from a signed-in admin or another 6DAiNAS service.
func (g *GatewayRoute) isAdmin(r *http.Request) bool {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil && r.Header.Get("X-Forwarded-For") == "" &&
		platform.IsTrustedServiceRequest(r.Header.Get(platform.ServiceTokenHeader), host) {
		return true
	}
	token, issuer := r.Header.Get("Authorization"), platform.IssuerAccess
	if token == "" {
		token, issuer = platform.BrowserCookieToken(r), platform.IssuerBrowser
	}
	if token == "" {
		return false
	}
	claims, err := checkToken(g.management.State.GetRuntimePath(), token, issuer)
	return err == nil && platform.Authorize(claims.ID, r.Method, r.URL.Path) == nil
}

func isDocPath(path string) bool {
	return strings.HasPrefix(path, "/doc/") || strings.HasPrefix(path, "/v1doc/")
}

// serveHealth answers /healthz (#55): 200 if every core service answers, else
// 503. It is public, for monitoring tools and load balancers, so it says only
// that much; which service is down is shown to a signed-in admin.
func (g *GatewayRoute) serveHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	services := g.health.Check()
	body := struct {
		Status   string            `json:"status"`
		Services map[string]string `json:"services,omitempty"`
	}{Status: "ok"}
	code := http.StatusOK
	for _, up := range services {
		if !up {
			body.Status, code = "degraded", http.StatusServiceUnavailable
		}
	}
	if g.isAdmin(r) {
		body.Services = map[string]string{"gateway": "ok"}
		for name, up := range services {
			body.Services[name] = "ok"
			if !up {
				body.Services[name] = "down"
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if r.Method == http.MethodHead {
		return
	}
	if err := json.NewEncoder(w).Encode(body); err != nil {
		logger.Error("failed to write the health response", zap.Error(err))
	}
}
