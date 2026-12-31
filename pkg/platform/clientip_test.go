package platform

import (
	"net/http"
	"testing"
)

func TestClientIP(t *testing.T) {
	for name, tc := range map[string]struct {
		remote    string
		forwarded []string
		want      string
	}{
		"local service or CLI":           {"127.0.0.1:4000", nil, "127.0.0.1"},
		"client through the gateway":     {"127.0.0.1:4000", []string{"192.168.1.7"}, "192.168.1.7"},
		"IPv6 client":                    {"[::1]:4000", []string{"[2001:db8::7]"}, "2001:db8::7"},
		"local proxy before the gateway": {"127.0.0.1:4000", []string{"203.0.113.9, 127.0.0.1"}, "203.0.113.9"},
		"browser on the NAS":             {"127.0.0.1:4000", []string{"::1, 127.0.0.1"}, "127.0.0.1"},
		"client claims to be local":      {"127.0.0.1:4000", []string{"127.0.0.1, 192.168.1.7"}, "192.168.1.7"},
		"client claims another address":  {"127.0.0.1:4000", []string{"8.8.8.8, 192.168.1.7"}, "192.168.1.7"},
		"claim in a separate header":     {"127.0.0.1:4000", []string{"127.0.0.1", "192.168.1.7"}, "192.168.1.7"},
		"not an address":                 {"127.0.0.1:4000", []string{"unknown"}, "unknown"},
		"empty header":                   {"127.0.0.1:4000", []string{""}, "127.0.0.1"},
		"remote peer cannot forward":     {"192.168.1.7:4000", []string{"127.0.0.1"}, "192.168.1.7"},
		"remote address without a port":  {"192.168.1.7", []string{"127.0.0.1"}, "192.168.1.7"},
	} {
		t.Run(name, func(t *testing.T) {
			r := &http.Request{RemoteAddr: tc.remote, Header: http.Header{"X-Real-Ip": {"127.0.0.1"}}}
			for _, v := range tc.forwarded {
				r.Header.Add("X-Forwarded-For", v)
			}
			if got := ClientIP(r); got != tc.want {
				t.Errorf("ClientIP = %q, want %q", got, tc.want)
			}
		})
	}
}
