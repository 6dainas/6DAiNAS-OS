package ip_helper

import (
	"net"
	"os"
	"testing"
)

func TestGetExternalIP(t *testing.T) {
	if os.Getenv("SIXDAINAS_INTEGRATION_TESTS") != "1" {
		t.Skip("set SIXDAINAS_INTEGRATION_TESTS=1 to ask the real ipify.org")
	}
	if ip := GetExternalIPV4(); net.ParseIP(ip).To4() == nil {
		t.Errorf("external IPv4 = %q", ip)
	}
	t.Logf("external IPv6 = %q", GetExternalIPV6()) // many networks have none
}

func TestGetLoclIp(t *testing.T) {
	if ip := GetLoclIp(); net.ParseIP(ip) == nil {
		t.Errorf("local IP = %q", ip)
	}
}

func TestHasLocalIP(t *testing.T) {
	for ip, want := range map[string]bool{
		"127.0.0.1": true, "10.1.2.3": true, "172.16.0.1": true, "192.168.2.10": true,
		"172.32.0.1": false, "8.8.8.8": false,
	} {
		if got := HasLocalIP(net.ParseIP(ip)); got != want {
			t.Errorf("HasLocalIP(%s) = %v, want %v", ip, got, want)
		}
	}
}
