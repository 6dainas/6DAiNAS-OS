package route

// Browser security for everything the gateway serves (#19).
//
// The gateway is the only listener reachable from the network: the UI and
// every service API are proxied through it from 127.0.0.1. That makes it the
// one place to enforce two things for all of them:
//
//   - Requests from other websites are refused. Browsers send an Origin
//     header on cross-origin requests, on every websocket handshake and on
//     same-origin POST/PUT/DELETE. A request whose Origin is not this
//     gateway (or an origin the admin allowed) gets 403 before it reaches a
//     service, so another site can neither read API responses, open a
//     websocket, nor fire a "simple" POST (CSRF) at an unauthenticated
//     endpoint such as first-run setup.
//   - Every response carries anti-framing, CSP, nosniff and referrer
//     headers, so the UI can't be clickjacked and file content served from
//     this origin can't run inline script.

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// contentSecurityPolicy is sent with every response that doesn't set its
// own. The UI needs:
//   - 'unsafe-eval': the Vue build ships the runtime template compiler, and
//     the code-editor linters and the animation library build functions at
//     runtime.
//   - inline styles: Vue, Buefy and the document viewers set style
//     attributes and inject <style> elements.
//   - images from anywhere: app icons come from third-party app stores.
//   - connections to other hosts: the dashboard reads news and Docker Hub
//     directly, and links to apps on other ports of this host.
//   - blob: workers, media and frames: the PDF, video (HLS) and document
//     viewers.
//
// Inline <script> and event-handler attributes are not allowed.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self' 'unsafe-eval'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob: https: http:; " +
	"font-src 'self' data:; " +
	"media-src 'self' data: blob:; " +
	"connect-src 'self' ws: wss: https: http:; " +
	"worker-src 'self' blob:; " +
	"frame-src 'self' blob:; " +
	"object-src 'none'; " +
	"base-uri 'self'; " +
	"form-action 'self'; " +
	"frame-ancestors 'self'"

// applySecurityHeaders sets the browser security headers on h, replacing any
// value an upstream service set. A service may send its own, stricter
// Content-Security-Policy (the OAuth callback page does); it is kept.
//
// Framing is limited to this origin rather than denied outright because the
// UI downloads files through a hidden same-origin iframe.
func applySecurityHeaders(h http.Header) {
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Referrer-Policy", "no-referrer")
	if h.Get("Content-Security-Policy") == "" {
		h.Set("Content-Security-Policy", contentSecurityPolicy)
	}
}

// securityHeaderWriter applies the security headers just before the response
// header is written, after the reverse proxy has copied the upstream
// headers, so upstream values can't duplicate or override them.
type securityHeaderWriter struct {
	http.ResponseWriter
	wroteHeader bool
}

func (w *securityHeaderWriter) WriteHeader(code int) {
	if !w.wroteHeader && code >= http.StatusOK {
		w.wroteHeader = true
		applySecurityHeaders(w.ResponseWriter.Header())
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *securityHeaderWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach Flush and Hijack on the real
// writer; the reverse proxy needs both for streaming and websockets.
func (w *securityHeaderWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// isAllowedOrigin reports whether a browser request may proceed. Requests
// without an Origin header (non-browser clients, plain navigations and
// same-origin GETs) are allowed; authentication still applies to them.
func isAllowedOrigin(r *http.Request, allowedOrigins []string) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}

	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		// Includes "null", sent by sandboxed frames and file:// pages.
		return false
	}
	originHost := normalizeHost(u.Host, u.Scheme)

	// Same origin: the browser reached this gateway under the host name it
	// is showing. The scheme is not compared because a TLS-terminating
	// reverse proxy may sit in front of the plain-HTTP gateway.
	if originHost == normalizeHost(r.Host, u.Scheme) {
		return true
	}

	// A reverse proxy that rewrites Host usually reports the original in
	// X-Forwarded-Host. Browsers can't add that header to a cross-origin
	// request without a CORS preflight, and preflights from other origins
	// are refused here, so it can't be used to sneak past this check.
	if fwd := r.Header.Get("X-Forwarded-Host"); fwd != "" {
		first := strings.TrimSpace(strings.Split(fwd, ",")[0])
		if first != "" && originHost == normalizeHost(first, u.Scheme) {
			return true
		}
	}

	for _, allowed := range allowedOrigins {
		if strings.EqualFold(strings.TrimRight(allowed, "/"), u.Scheme+"://"+u.Host) {
			return true
		}
	}
	return false
}

// normalizeHost lower-cases host and drops the default port for scheme, so
// "NAS.local:80" and "nas.local" compare equal.
func normalizeHost(host, scheme string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	h, port, err := net.SplitHostPort(host)
	if err != nil {
		return host
	}
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		if strings.Contains(h, ":") {
			return "[" + h + "]"
		}
		return h
	}
	return host
}

// parseAllowedOrigins splits the gateway's AllowedOrigins setting, a comma-
// or space-separated list such as "https://nas.example.com".
func parseAllowedOrigins(value string) []string {
	var origins []string
	for _, field := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
		u, err := url.Parse(field)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		origins = append(origins, u.Scheme+"://"+u.Host)
	}
	return origins
}
