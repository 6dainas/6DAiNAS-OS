package route

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
)

// TestGatewayWritesTheAuditLog checks the two entries the gateway writes
// itself (#200): changing its port, and a request from another website, which
// never reaches the service it is for.
func TestGatewayWritesTheAuditLog(t *testing.T) {
	gateway, _, user, _, _ := securedGateway(t)
	t.Setenv(platform.EnvDataDir, t.TempDir())
	if err := platform.SetAccounts(map[int]string{1: platform.RoleAdmin, 2: platform.RoleUser}, map[int]string{1: "priya", 2: "bob"}); err != nil {
		t.Fatal(err)
	}
	send := func(h http.Handler, method, path, body string, header ...string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.RemoteAddr = "192.0.2.10:40000"
		req.Header.Set("Content-Type", "application/json")
		for i := 0; i+1 < len(header); i += 2 {
			req.Header.Set(header[i], header[i+1])
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := send(NewManagementRoute(gateway.management).GetRoute(), http.MethodPut, "/v1/gateway/port", `{"port":"8081"}`, "Authorization", user); code != http.StatusForbidden {
		t.Fatalf("port change by bob: status %d", code)
	}
	if code := send(gateway.GetRoute(), http.MethodPut, "/v1/sys/state/off", "", "Origin", "https://evil.example"); code != http.StatusForbidden {
		t.Fatalf("request from another site: status %d", code)
	}

	got, _, err := platform.ReadAudit(platform.AuditQuery{Limit: 10})
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v, %v; want 2 entries", got, err)
	}
	if e := got[1]; e.User != "bob" || e.Action != "system.port" || e.Target != "8081" || e.Result != platform.AuditRefused || e.Address != "192.0.2.10" {
		t.Errorf("port change: %+v", e)
	}
	if e := got[0]; e.User != "" || e.Action != "system.shutdown" || e.Result != platform.AuditRefused {
		t.Errorf("request from another site: %+v", e)
	}
}
