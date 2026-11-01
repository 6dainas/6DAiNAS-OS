package route

import (
	"net/http/httptest"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
)

// A service token is only meaningful from a local caller; one sent from the
// network must never be forwarded to the services (#4).
func TestGatewayStripsServiceTokenFromNetworkClients(t *testing.T) {
	cases := map[string]struct {
		remoteAddr string
		keep       bool
	}{
		"LAN client":       {"192.168.1.50:51000", false},
		"public client":    {"203.0.113.9:443", false},
		"local service":    {"127.0.0.1:40000", true},
		"local service v6": {"[::1]:40000", true},
		"malformed addr":   {"garbage", false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/v1/users/current", nil)
			r.RemoteAddr = c.remoteAddr
			r.Header.Set(platform.ServiceTokenHeader, "some-token")
			rewriteRequestSourceIP(r)
			if got := r.Header.Get(platform.ServiceTokenHeader) != ""; got != c.keep {
				t.Fatalf("token kept = %v, want %v", got, c.keep)
			}
		})
	}
}
