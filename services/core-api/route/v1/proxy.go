package v1

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/common_err"
	"github.com/labstack/echo/v4"
	"go.uber.org/zap"
)

// /v1/sys/proxy used to fetch any URL a caller named and return the whole
// response, which let a token holder reach service ports on 127.0.0.1,
// cloud metadata and LAN-only admin pages through the NAS (#23). The UI only
// uses it to read the dashboard news feed, which the browser can't fetch
// directly because of CORS, so it now fetches from that host only.

// proxyAllowedHosts are the hosts /v1/sys/proxy may fetch from, as
// "host" (port 443) or "host:port". Only https is allowed.
var proxyAllowedHosts = []string{"os-blog.6dainas.cloud"}

// proxyHTTPClient refuses loopback, private and link-local addresses after
// DNS resolution, so an allowed name that resolves to one is refused too.
var proxyHTTPClient = platform.PublicOnlyHTTPClient(30*time.Second, checkProxyRedirect)

const (
	proxyMaxBodyBytes = 2 << 20
	proxyMaxRedirects = 3
)

var errProxyURLNotAllowed = errors.New("only the 6DAiNAS news feed can be fetched")

// validateProxyURL checks that raw is an https URL on an allowed host.
func validateProxyURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" || u.Opaque != "" {
		return nil, errProxyURLNotAllowed
	}
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	for _, allowed := range proxyAllowedHosts {
		allowedHost, allowedPort, found := strings.Cut(strings.ToLower(allowed), ":")
		if !found {
			allowedPort = "443"
		}
		if host == allowedHost && (port == allowedPort || (port == "" && allowedPort == "443")) {
			return u, nil
		}
	}
	return nil, errProxyURLNotAllowed
}

func checkProxyRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= proxyMaxRedirects {
		return errors.New("too many redirects")
	}
	_, err := validateProxyURL(req.URL.String())
	return err
}

func GetSystemProxy(ctx echo.Context) error {
	target, err := validateProxyURL(ctx.QueryParam("url"))
	if err != nil {
		return ctx.JSON(http.StatusBadRequest, model.Result{Success: common_err.INVALID_PARAMS, Message: err.Error()})
	}

	req, err := http.NewRequestWithContext(ctx.Request().Context(), http.MethodGet, target.String(), nil)
	if err != nil {
		return ctx.JSON(http.StatusBadRequest, model.Result{Success: common_err.INVALID_PARAMS, Message: errProxyURLNotAllowed.Error()})
	}
	resp, err := proxyHTTPClient.Do(req)
	if err != nil {
		logger.Error("proxy request failed", zap.String("host", target.Host), zap.Error(err))
		return ctx.JSON(http.StatusBadGateway, model.Result{Success: common_err.SERVICE_ERROR, Message: "failed to fetch the feed"})
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, proxyMaxBodyBytes+1))
	if err != nil {
		return ctx.JSON(http.StatusBadGateway, model.Result{Success: common_err.SERVICE_ERROR, Message: "failed to fetch the feed"})
	}
	if len(body) > proxyMaxBodyBytes {
		return ctx.JSON(http.StatusBadGateway, model.Result{Success: common_err.SERVICE_ERROR, Message: "feed is too large"})
	}

	// Served as plain text so remote content is never rendered as HTML in
	// this origin; the UI parses the feed itself.
	return ctx.Blob(resp.StatusCode, "text/plain; charset=utf-8", body)
}
