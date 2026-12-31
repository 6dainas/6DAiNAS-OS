package platform

// Service-to-service authentication.
//
// 6DAiNAS-OS services used to skip authentication for every request from
// 127.0.0.1. Any local process, any container with host networking, and any
// reverse proxy that didn't set X-Forwarded-For therefore had full admin
// access (#4). Local callers now have to prove they are part of the system:
// at startup a random token is written to the runtime directory, readable
// only by root and the 6dainas group (the services that run as their own
// users, #24), and services and the CLI send it in ServiceTokenHeader on
// their own loopback calls.

import (
	"bufio"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ServiceTokenHeader carries the service token on loopback requests.
const ServiceTokenHeader = "X-6dainas-Service-Token"

const (
	serviceTokenFilename = "service-token"
	serviceTokenBytes    = 32
	tokenReloadInterval  = 2 * time.Second
	portsCacheTTL        = 5 * time.Second
)

// ServiceTokenFile is where the per-boot service token is stored. The
// runtime directory is a tmpfs, so a new token is generated after a reboot.
func ServiceTokenFile() string { return filepath.Join(RuntimeDir(), serviceTokenFilename) }

var (
	tokenMu       sync.Mutex
	cachedToken   string
	tokenLoadedAt time.Time
)

// LoadOrCreateServiceToken returns the service token, creating it if no
// service has done so yet. Safe to call from several services at once: the
// file is published with a hard link, so readers never see a partial token.
func LoadOrCreateServiceToken() (string, error) {
	if tok, err := readTokenFile(); err == nil {
		storeToken(tok)
		return tok, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}

	if err := os.MkdirAll(RuntimeDir(), 0o755); err != nil {
		return "", err
	}
	buf := make([]byte, serviceTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(buf)

	tmp, err := os.CreateTemp(RuntimeDir(), "."+serviceTokenFilename+"-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	// 0640: the runtime directory is setgid 6dainas, so the group is the
	// one the non-root services share (#24).
	if err := tmp.Chmod(0o640); err != nil {
		tmp.Close()
		return "", err
	}
	if _, err := tmp.WriteString(tok); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}

	if err := os.Link(tmp.Name(), ServiceTokenFile()); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return "", err
		}
		// Another service won the race; use its token.
		existing, readErr := readTokenFile()
		if readErr != nil {
			return "", readErr
		}
		tok = existing
	}
	storeToken(tok)
	return tok, nil
}

// ReadServiceToken returns the existing service token without creating one.
// Used by the CLI, which only works when run as root.
func ReadServiceToken() (string, error) {
	tok, err := readTokenFile()
	if err == nil {
		storeToken(tok)
	}
	return tok, err
}

func readTokenFile() (string, error) {
	data, err := os.ReadFile(ServiceTokenFile())
	if err != nil {
		return "", err
	}
	tok := strings.TrimSpace(string(data))
	if len(tok) != serviceTokenBytes*2 {
		return "", errors.New("service token file is malformed")
	}
	return tok, nil
}

func storeToken(tok string) {
	tokenMu.Lock()
	cachedToken, tokenLoadedAt = tok, time.Now()
	tokenMu.Unlock()
}

func currentToken() string {
	tokenMu.Lock()
	defer tokenMu.Unlock()
	return cachedToken
}

// reloadToken re-reads the token file if it hasn't been read recently, in
// case it was regenerated after this process cached it.
func reloadToken() string {
	tokenMu.Lock()
	recent := time.Since(tokenLoadedAt) < tokenReloadInterval
	tok := cachedToken
	tokenMu.Unlock()
	if recent && tok != "" {
		return tok
	}
	if fresh, err := readTokenFile(); err == nil {
		storeToken(fresh)
		return fresh
	}
	storeToken(tok)
	return tok
}

// IsTrustedServiceRequest reports whether a request may skip user
// authentication because it comes from another 6DAiNAS-OS service or the
// CLI: it must come from the loopback interface (realIP, as resolved by the
// web framework) and carry the current service token.
func IsTrustedServiceRequest(headerValue, realIP string) bool {
	ip := net.ParseIP(realIP)
	if ip == nil || !ip.IsLoopback() || headerValue == "" {
		return false
	}
	tok := currentToken()
	if tok == "" {
		tok = reloadToken()
	}
	if tok != "" && subtle.ConstantTimeCompare([]byte(headerValue), []byte(tok)) == 1 {
		return true
	}
	// The file may have been regenerated since we cached it.
	if fresh := reloadToken(); fresh != "" && fresh != tok {
		return subtle.ConstantTimeCompare([]byte(headerValue), []byte(fresh)) == 1
	}
	return false
}

// serviceTokenTransport adds the service token to requests addressed to a
// 6DAiNAS-OS service on the loopback interface. Requests to any other
// address, including other programs listening on localhost, never get it.
type serviceTokenTransport struct {
	base http.RoundTripper
}

func (t *serviceTokenTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Header.Get(ServiceTokenHeader) == "" && IsServiceAddress(r.URL) {
		if tok := currentToken(); tok != "" {
			r = r.Clone(r.Context())
			r.Header.Set(ServiceTokenHeader, tok)
		}
	}
	return t.base.RoundTrip(r)
}

// InstallServiceTokenTransport makes every client that uses
// http.DefaultTransport send the service token to local 6DAiNAS-OS services.
// Call it once at startup in services and the CLI, after loading the token.
//
// Never call it in the gateway: the gateway proxies untrusted client
// requests to local services through http.DefaultTransport, and those must
// not be given the token.
func InstallServiceTokenTransport() {
	if _, ok := http.DefaultTransport.(*serviceTokenTransport); ok {
		return
	}
	http.DefaultTransport = &serviceTokenTransport{base: http.DefaultTransport}
}

// SetServiceTokenHeader adds the service token to h when target is a local
// 6DAiNAS-OS service. For clients that don't go through http.DefaultTransport,
// such as websocket dialers.
func SetServiceTokenHeader(h http.Header, target *url.URL) {
	if !IsServiceAddress(target) {
		return
	}
	if tok := currentToken(); tok != "" {
		h.Set(ServiceTokenHeader, tok)
	}
}

var (
	portsMu       sync.Mutex
	cachedPorts   map[string]bool
	portsLoadedAt time.Time
)

// IsServiceAddress reports whether u points at a 6DAiNAS-OS service on the
// loopback interface: the gateway, or any address a service published in
// the runtime directory.
func IsServiceAddress(u *url.URL) bool {
	if u == nil {
		return false
	}
	host := u.Hostname()
	if host != "localhost" {
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return false
		}
	}
	port := u.Port()
	if port == "" {
		switch u.Scheme {
		case "https", "wss":
			port = "443"
		default:
			port = "80"
		}
	}
	return servicePorts()[port]
}

func servicePorts() map[string]bool {
	portsMu.Lock()
	defer portsMu.Unlock()
	if cachedPorts != nil && time.Since(portsLoadedAt) < portsCacheTTL {
		return cachedPorts
	}
	cachedPorts, portsLoadedAt = loadServicePorts(), time.Now()
	return cachedPorts
}

// loadServicePorts collects the ports of local services from the address
// files services write (*.url), the gateway's routes.json, and the public
// gateway port in gateway.ini.
func loadServicePorts() map[string]bool {
	ports := map[string]bool{}
	addAddress := func(addr string) {
		addr = strings.TrimSpace(addr)
		if addr == "" {
			return
		}
		if !strings.Contains(addr, "://") {
			addr = "http://" + addr
		}
		if u, err := url.Parse(addr); err == nil && u.Port() != "" {
			ports[u.Port()] = true
		}
	}

	if files, err := filepath.Glob(filepath.Join(RuntimeDir(), "*.url")); err == nil {
		for _, f := range files {
			if data, err := os.ReadFile(f); err == nil {
				addAddress(string(data))
			}
		}
	}

	if data, err := os.ReadFile(filepath.Join(RuntimeDir(), "routes.json")); err == nil {
		routes := map[string]string{}
		if json.Unmarshal(data, &routes) == nil {
			for _, target := range routes {
				addAddress(target)
			}
		}
	}

	ports[gatewayPort()] = true
	return ports
}

// gatewayPort reads [gateway] port from gateway.ini, defaulting to 80.
func gatewayPort() string {
	f, err := os.Open(filepath.Join(ConfigDir(), "gateway.ini"))
	if err != nil {
		return "80"
	}
	defer f.Close()

	inGateway := false
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") {
			inGateway = strings.EqualFold(line, "[gateway]")
			continue
		}
		if !inGateway {
			continue
		}
		if key, value, ok := strings.Cut(line, "="); ok && strings.EqualFold(strings.TrimSpace(key), "port") {
			if port := strings.TrimSpace(value); port != "" {
				return port
			}
		}
	}
	return "80"
}
