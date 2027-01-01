package route

import (
	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"net"
	"net/http"
	"strings"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-Gateway/common"
	"github.com/IceWhaleTech/CasaOS-Gateway/service"
	"go.uber.org/zap"
)

type GatewayRoute struct {
	management *service.Management

	// allowedOrigins are extra browser origins, besides the gateway's own,
	// that may call the APIs (gateway.ini [gateway] AllowedOrigins).
	allowedOrigins []string

	health *service.Health

	// hsts makes HTTPS responses carry Strict-Transport-Security.
	hsts bool
}

func NewGatewayRoute(management *service.Management) *GatewayRoute {
	route := &GatewayRoute{
		management: management,
		health:     service.NewHealth(management),
	}
	if config, err := common.LoadConfig(); err == nil {
		route.allowedOrigins = parseAllowedOrigins(config.GetString(common.ConfigKeyAllowedOrigins))
		if https, err := service.LoadHTTPSSettings(config); err == nil {
			route.hsts = https.HSTS
		}
	}
	return route
}

// the function is to ensure the request source IP is correct.
func rewriteRequestSourceIP(r *http.Request) {
	// we may receive two kinds of requests. a request from reverse proxy. a request from client.

	// in reverse proxy, X-Forwarded-For will like
	// `X-Forwarded-For:[192.168.6.102]`(normal)
	// `X-Forwarded-For:[::1, 192.168.6.102]`(hacked) Note: the ::1 is inject by attacker.
	// `X-Forwarded-For:[::1]`(normal or hacked) local request. But it from browser have JWT. So we can and need to verify it
	// `X-Forwarded-For:[::1,::1]`(normal or hacked) attacker can build the request to bypass the verification.
	// But in the case. the remoteAddress should be the real ip. So we can use remoteAddress to verify it.

	ipList := []string{}

	// when r.Header.Get("X-Forwarded-For") is "". the ipList should be empty.
	// fix https://github.com/IceWhaleTech/CasaOS/issues/1247
	if r.Header.Get("X-Forwarded-For") != "" {
		ipList = strings.Split(r.Header.Get("X-Forwarded-For"), ",")

		// when r.Header.Get("X-Forwarded-For") is "". to clean the ipList.
		// fix https://github.com/IceWhaleTech/CasaOS/issues/1247
		if len(ipList) == 1 && ipList[0] == "" {
			ipList = []string{}
		}
	}

	r.Header.Del("X-Forwarded-For")
	r.Header.Del("X-Real-IP")

	// Only local callers may present a service token (#4); never forward one
	// that arrived from the network.
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err != nil || !isLoopbackIP(host) {
		r.Header.Del(platform.ServiceTokenHeader)
	}

	// Note: the X-Forwarded-For depend the correct config from reverse proxy.
	// otherwise the X-Forwarded-For may be empty.
	remoteIP, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remoteIP = ""
	}
	if len(ipList) > 0 && isLoopbackIP(remoteIP) {
		// to process the request from reverse proxy

		// in reverse proxy, X-Forwarded-For will container multiple IPs.
		// if the request is from reverse proxy, the r.RemoteAddr will be 127.0.0.1.
		// So we need get ip from X-Forwarded-For
		r.Header.Add("X-Forwarded-For", ipList[len(ipList)-1])
	}
	// to process the request from client.
	// the gateway will add the X-Forwarded-For to request header.
	// So we didn't need to add it.
}

func (g *GatewayRoute) GetRoute() *http.ServeMux {
	gatewayMux := http.NewServeMux()
	gatewayMux.HandleFunc("/", func(rw http.ResponseWriter, r *http.Request) {
		w := &securityHeaderWriter{ResponseWriter: rw}

		if r.TLS != nil {
			// The services mark the session cookie Secure when they see
			// this. The connection is ours, so no client value counts.
			r.Header.Set("X-Forwarded-Proto", "https")
			if g.hsts {
				w.Header().Set("Strict-Transport-Security", "max-age=31536000")
			}
		}

		if !isAllowedOrigin(r, g.allowedOrigins) {
			platform.AuditRefusedRequest(r)
			http.Error(w, "cross-origin request refused", http.StatusForbidden)
			return
		}

		if r.URL.Path == "/ping" {
			w.WriteHeader(http.StatusOK)
			if _, err := w.Write([]byte("pong from gateway service")); err != nil {
				logger.Error("Failed to `pong` in resposne to `ping`", zap.Any("error", err))
			}
			return
		}

		if r.URL.Path == "/healthz" {
			g.serveHealth(w, r)
			return
		}

		// The API reference pages describe every endpoint: admins only (#40).
		if isDocPath(r.URL.Path) && !g.isAdmin(r) {
			http.Error(w, "Authentication is required.", http.StatusUnauthorized)
			return
		}

		proxy := g.management.GetProxy(r.URL.Path)

		if proxy == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}

		// to fix https://github.com/IceWhaleTech/CasaOS/security/advisories/GHSA-32h8-rgcj-2g3c#event-102885
		// API V1 and V2 both read ip from request header. So the fix is effective for v1 and v2.
		rewriteRequestSourceIP(r)

		proxy.ServeHTTP(w, r)
	})

	return gatewayMux
}

func isLoopbackIP(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
