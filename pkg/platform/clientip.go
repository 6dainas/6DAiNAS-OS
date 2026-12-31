package platform

import (
	"net"
	"net/http"
	"strings"
)

// ClientIP returns the address of the client behind a request. Every service
// sets it as echo's IPExtractor.
//
// The services listen on loopback behind the gateway, so X-Forwarded-For
// counts only when the connection itself comes from loopback. Proxies append
// to that header, so it is read from the right: the first address that is not
// loopback is the client, and anything a client put to its left is ignored.
//
// Without an extractor echo returns the connection's address, which is the
// gateway's: every remote client would look local to IsTrustedServiceRequest
// and share one rate limit.
func ClientIP(r *http.Request) string {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peer = r.RemoteAddr
	}
	if ip := net.ParseIP(peer); ip == nil || !ip.IsLoopback() {
		return peer
	}

	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop := strings.TrimSpace(hops[i])
		if hop == "" {
			continue
		}
		// An entry that is not an address is returned as it is: it names
		// someone, and must not pass for a local caller.
		if ip := net.ParseIP(strings.Trim(hop, "[]")); ip == nil {
			return hop
		} else if !ip.IsLoopback() {
			return ip.String()
		}
	}
	return peer
}
