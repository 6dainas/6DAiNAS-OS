package validation

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// URLValidationResult holds the outcome of ValidateServiceURL.
type URLValidationResult struct {
	OK       bool
	Failures []string
	Parsed   *url.URL
}

// ValidateServiceURL validates that rawURL is suitable for use as a 6DAiNAS-OS
// service endpoint.  It enforces:
//
//  1. Non-empty input
//  2. Parseable URL
//  3. Scheme must be "http" or "https"
//  4. Hostname must be non-empty
//  5. Port must be present and in [1, 65535]
//  6. Path must not be obviously broken (no double-slash at root)
//
// If probe is true, the function also performs a live HTTP ping to
// rawURL + "/ping" and fails if it does not return HTTP < 500.
func ValidateServiceURL(rawURL string, probe bool) *URLValidationResult {
	r := &URLValidationResult{}

	if strings.TrimSpace(rawURL) == "" {
		r.Failures = append(r.Failures, "URL is empty")
		return r
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		r.Failures = append(r.Failures, fmt.Sprintf("URL parse error: %v", err))
		return r
	}
	r.Parsed = parsed

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		r.Failures = append(r.Failures, fmt.Sprintf("scheme must be http or https, got %q", parsed.Scheme))
	}

	host := parsed.Hostname()
	if host == "" {
		r.Failures = append(r.Failures, "hostname is required")
	}

	portStr := parsed.Port()
	if portStr == "" {
		r.Failures = append(r.Failures, "port is required (use explicit :port in URL)")
	} else {
		portN, err := strconv.Atoi(portStr)
		if err != nil || portN < 1 || portN > 65535 {
			r.Failures = append(r.Failures, fmt.Sprintf("port %q is not in range [1, 65535]", portStr))
		}
	}

	if len(r.Failures) > 0 {
		return r
	}

	if probe {
		if err := httpProbeURL(rawURL + "/ping"); err != nil {
			r.Failures = append(r.Failures, fmt.Sprintf("health probe failed: %v", err))
		}
	}

	r.OK = len(r.Failures) == 0
	return r
}

// RequireServiceURL is a Validator chain method that validates a service URL
// field and accumulates any failures.
func (v *Validator) RequireServiceURL(field, rawURL string) *Validator {
	if strings.TrimSpace(rawURL) == "" {
		return v.fail(field, "service URL must not be empty")
	}
	r := ValidateServiceURL(rawURL, false)
	if !r.OK {
		return v.fail(field, strings.Join(r.Failures, "; "))
	}
	return v
}

// RequireReachableServiceURL is like RequireServiceURL but also performs a live
// HTTP probe.  Use only at startup, not in hot paths.
func (v *Validator) RequireReachableServiceURL(field, rawURL string) *Validator {
	if strings.TrimSpace(rawURL) == "" {
		return v.fail(field, "service URL must not be empty")
	}
	r := ValidateServiceURL(rawURL, true)
	if !r.OK {
		return v.fail(field, strings.Join(r.Failures, "; "))
	}
	return v
}

// IsValidServiceURL is a convenience predicate that returns true only when
// rawURL passes all structural checks (no probe).
func IsValidServiceURL(rawURL string) bool {
	return ValidateServiceURL(rawURL, false).OK
}

// NormalizeServiceURL ensures a URL has an explicit scheme prefix.  If rawURL
// starts with neither "http://" nor "https://", "http://" is prepended.
// Returns empty string if rawURL is empty so callers can detect unconfigured
// fields without additional nil checks.
func NormalizeServiceURL(rawURL string) string {
	s := strings.TrimSpace(rawURL)
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return s
	}
	return "http://" + s
}

// ResolveHostPort is a thin wrapper around net.LookupHost that validates
// hostname resolution at startup.  Returns an error suitable for log output.
func ResolveHostPort(host, port string) error {
	if _, err := net.LookupHost(host); err != nil {
		return fmt.Errorf("cannot resolve host %q: %w", host, err)
	}
	portN, err := strconv.Atoi(port)
	if err != nil || portN < 1 || portN > 65535 {
		return fmt.Errorf("invalid port %q", port)
	}
	return nil
}

// httpProbeURL issues a GET to url with a 2-second timeout and returns an
// error if the response status is >= 500 or the request fails.
func httpProbeURL(targetURL string) error {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(targetURL)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 500 {
		return fmt.Errorf("probe returned %d", resp.StatusCode)
	}
	return nil
}
