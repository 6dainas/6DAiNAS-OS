package service

import (
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"
)

const (
	healthProbeTimeout = 2 * time.Second
	// healthCacheTTL keeps a public endpoint from causing a probe of every
	// service on each call.
	healthCacheTTL = 5 * time.Second
)

// healthBackends maps each core service behind the gateway to a route it
// registers when it starts.
var healthBackends = map[string]string{
	"core-api":       "/v2/casaos",
	"message-bus":    "/v2/message_bus",
	"user-service":   "/v2/users",
	"local-storage":  "/v2/local_storage",
	"app-management": "/v2/app_management",
}

// Health probes the core services (#55).
type Health struct {
	management *Management
	client     *http.Client

	mu        sync.Mutex
	checkedAt time.Time
	last      map[string]bool
}

func NewHealth(management *Management) *Health {
	return &Health{
		management: management,
		client: &http.Client{
			Timeout: healthProbeTimeout,
			// Never through a proxy, and a redirect is an answer.
			Transport:     &http.Transport{DisableKeepAlives: true},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// Check reports for each core service whether it answers HTTP requests. The
// result is up to healthCacheTTL old; callers must not change it. Callers that
// arrive during a check wait for it instead of starting another.
func (h *Health) Check() map[string]bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.last != nil && time.Since(h.checkedAt) < healthCacheTTL {
		return h.last
	}

	result := make(map[string]bool, len(healthBackends))
	var resultMu sync.Mutex
	var wg sync.WaitGroup
	for name, route := range healthBackends {
		target := h.management.target(route)
		wg.Add(1)
		go func() {
			defer wg.Done()
			up := h.probe(target)
			resultMu.Lock()
			result[name] = up
			resultMu.Unlock()
		}()
	}
	wg.Wait()
	h.last, h.checkedAt = result, time.Now()
	return result
}

// probe asks the service at target for /ping. Not every service has that
// route, so any answer but a server error counts: it shows that the process
// is running and serving requests. A service that never registered has no
// target and is down.
func (h *Health) probe(target string) bool {
	address, err := url.Parse(target)
	if err != nil || address.Scheme != "http" {
		return false
	}
	if ip := net.ParseIP(address.Hostname()); ip == nil || !ip.IsLoopback() {
		return false
	}
	req, err := http.NewRequest(http.MethodGet, address.JoinPath("ping").String(), nil)
	if err != nil {
		return false
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode < http.StatusInternalServerError
}
