package platform

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestIsPublicAddress(t *testing.T) {
	nonPublic := []string{
		"127.0.0.1", "127.8.9.10", "::1", // loopback
		"10.1.2.3", "172.16.0.1", "192.168.1.1", "fc00::1", "fd12::1", // private
		"169.254.169.254", "fe80::1", // link-local, cloud metadata
		"100.64.0.1", "0.0.0.0", "0.1.2.3", "::", // CGNAT, unspecified, "this network"
		"224.0.0.1", "ff02::1", "255.255.255.255", "240.0.0.1", // multicast, broadcast, reserved
		"192.0.2.1", "198.51.100.7", "203.0.113.9", "2001:db8::1", // documentation
		"::ffff:127.0.0.1", "::ffff:10.0.0.1", // IPv4-mapped
		"64:ff9b::7f00:1", "64:ff9b::a9fe:a9fe", // NAT64 of 127.0.0.1 and 169.254.169.254
		"2002:7f00:1::1", "2002:c0a8:101::1", // 6to4 of 127.0.0.1 and 192.168.1.1
	}
	public := []string{"8.8.8.8", "1.1.1.1", "93.184.216.34", "2606:4700:4700::1111", "64:ff9b::808:808"}

	for _, s := range nonPublic {
		if IsPublicAddress(netip.MustParseAddr(s)) {
			t.Errorf("%s reported as public", s)
		}
	}
	for _, s := range public {
		if !IsPublicAddress(netip.MustParseAddr(s)) {
			t.Errorf("%s reported as non-public", s)
		}
	}
}

// The check runs on the address actually dialled, so names that resolve to
// a local address are refused too, and no request reaches the server.
func TestPublicOnlyHTTPClientRefusesLocalAddresses(t *testing.T) {
	var hits int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
	}))
	defer server.Close()

	client := PublicOnlyHTTPClient(5*time.Second, nil)
	for _, target := range []string{
		server.URL,
		strings.Replace(server.URL, "127.0.0.1", "localhost", 1),
		strings.Replace(server.URL, "127.0.0.1", "[::ffff:127.0.0.1]", 1),
	} {
		res, err := client.Get(target + "/latest/meta-data/")
		if err == nil {
			res.Body.Close()
			t.Fatalf("%s: request succeeded", target)
		}
		if !errors.Is(err, ErrNonPublicAddress) {
			t.Fatalf("%s: err = %v, want ErrNonPublicAddress", target, err)
		}
	}
	if n := atomic.LoadInt32(&hits); n != 0 {
		t.Fatalf("server received %d requests", n)
	}
}

// Environment proxies would make the dial go to the proxy, so they are not
// used.
func TestPublicOnlyHTTPClientIgnoresEnvironmentProxy(t *testing.T) {
	client := PublicOnlyHTTPClient(time.Second, nil)
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport.Proxy != nil {
		t.Fatal("client must not use a proxy")
	}
}
