package service

// HTTPS for everything the gateway serves (#36). Off by default; see
// docs/HTTPS.md for the settings.

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-Gateway/common"
	"github.com/spf13/viper"
	"go.uber.org/zap"
	"golang.org/x/crypto/acme/autocert"
)

type HTTPSSettings struct {
	Enabled bool
	Port    string

	// CertFile and KeyFile are the owner's own certificate (PEM). Without
	// them a self-signed one is made.
	CertFile, KeyFile string

	// ACMEDomains are public names to get Let's Encrypt certificates for.
	ACMEDomains []string
	ACMEEmail   string

	// HSTS tells browsers to use only HTTPS for this host. A separate
	// setting because it covers every port: apps on http://<host>:<port>
	// stop opening in browsers that saw it.
	HSTS bool
}

// LoadHTTPSSettings reads and checks the HTTPS settings in gateway.ini.
func LoadHTTPSSettings(config *viper.Viper) (HTTPSSettings, error) {
	var s HTTPSSettings
	var err error
	if s.Enabled, err = parseSwitch(config, common.ConfigKeyHTTPS); err != nil {
		return HTTPSSettings{}, err
	}
	if s.HSTS, err = parseSwitch(config, common.ConfigKeyHSTS); err != nil {
		return HTTPSSettings{}, err
	}
	s.Port = strings.TrimSpace(config.GetString(common.ConfigKeyHTTPSPort))
	if s.Port == "" {
		s.Port = "443"
	}
	if n, err := strconv.Atoi(s.Port); err != nil || n < 1 || n > 65535 {
		return HTTPSSettings{}, fmt.Errorf("HTTPSPort: %q is not a port number", s.Port)
	}
	s.CertFile = strings.TrimSpace(config.GetString(common.ConfigKeyHTTPSCert))
	s.KeyFile = strings.TrimSpace(config.GetString(common.ConfigKeyHTTPSKey))
	if (s.CertFile == "") != (s.KeyFile == "") {
		return HTTPSSettings{}, errors.New("HTTPSCert and HTTPSKey must be set together")
	}
	for _, d := range strings.FieldsFunc(config.GetString(common.ConfigKeyACMEDomains), func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
		s.ACMEDomains = append(s.ACMEDomains, strings.ToLower(d))
	}
	s.ACMEEmail = strings.TrimSpace(config.GetString(common.ConfigKeyACMEEmail))
	return s, nil
}

func parseSwitch(config *viper.Viper, key string) (bool, error) {
	value := strings.ToLower(strings.TrimSpace(config.GetString(key)))
	switch value {
	case "", "0", "false", "no", "off":
		return false, nil
	case "1", "true", "yes", "on":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is neither true nor false", key, value)
}

// HTTPS is the gateway's TLS listener.
type HTTPS struct {
	settings HTTPSSettings
	certs    certificateSource
	acme     *autocert.Manager // nil without ACMEDomains
	server   *http.Server
	addr     string
	port     string // the port it listens on
}

// certificateSource returns the certificate for connections that ACME has
// none for.
type certificateSource interface {
	certificate() (*tls.Certificate, error)
}

// NewHTTPS prepares the certificates. dir is where the gateway keeps the ones
// it makes or obtains.
func NewHTTPS(settings HTTPSSettings, dir string) (*HTTPS, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	h := &HTTPS{settings: settings}
	if settings.CertFile != "" {
		h.certs = &certificateFiles{certFile: settings.CertFile, keyFile: settings.KeyFile}
	} else {
		h.certs = &selfSigned{
			certFile: filepath.Join(dir, "self-signed.crt"),
			keyFile:  filepath.Join(dir, "self-signed.key"),
			now:      time.Now,
		}
	}
	if _, err := h.certs.certificate(); err != nil {
		return nil, err
	}
	if len(settings.ACMEDomains) > 0 {
		h.acme = &autocert.Manager{
			Prompt:     autocert.AcceptTOS,
			Cache:      autocert.DirCache(filepath.Join(dir, "acme")),
			HostPolicy: autocert.HostWhitelist(settings.ACMEDomains...),
			Email:      settings.ACMEEmail,
		}
	}
	return h, nil
}

func (h *HTTPS) getCertificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	if h.acme != nil {
		name := strings.ToLower(strings.TrimSuffix(hello.ServerName, "."))
		for _, domain := range h.settings.ACMEDomains {
			if name != domain {
				continue
			}
			cert, err := h.acme.GetCertificate(hello)
			if err == nil {
				return cert, nil
			}
			// The page still opens, with the browser's warning, instead
			// of not at all.
			logger.Error("no Let's Encrypt certificate; using the local one", zap.String("domain", name), zap.Error(err))
			break
		}
	}
	return h.certs.certificate()
}

// Start listens on the HTTPS port and serves handler there.
func (h *HTTPS) Start(handler http.Handler) error {
	listener, err := net.Listen("tcp", net.JoinHostPort("", h.settings.Port))
	if err != nil {
		return err
	}
	h.start(listener, handler)
	return nil
}

func (h *HTTPS) start(listener net.Listener, handler http.Handler) {
	h.addr = listener.Addr().String()
	_, h.port, _ = net.SplitHostPort(h.addr)
	config := &tls.Config{
		MinVersion:     tls.VersionTLS12,
		GetCertificate: h.getCertificate,
		NextProtos:     []string{"h2", "http/1.1"},
	}
	if h.acme != nil {
		config.NextProtos = append(config.NextProtos, "acme-tls/1")
	}
	h.server = &http.Server{
		Handler:           handler,
		TLSConfig:         config,
		ReadHeaderTimeout: 5 * time.Second,
		// Browsers that don't trust a self-signed certificate drop the
		// connection each time; that isn't worth a log line.
		ErrorLog: log.New(io.Discard, "", 0),
	}
	go func() {
		if err := h.server.ServeTLS(listener, "", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTPS server error", zap.Error(err))
			os.Exit(1)
		}
	}()
}

// Addr is the address the server listens on.
func (h *HTTPS) Addr() string { return h.addr }

func (h *HTTPS) Shutdown(ctx context.Context) error {
	if h.server == nil {
		return nil
	}
	return h.server.Shutdown(ctx)
}

// RedirectHTTP is the handler for the plain HTTP port once HTTPS is on: it
// sends browsers to the HTTPS address. Requests from this machine are served
// as before (the 6DAiNAS services and CLI, a reverse proxy or tunnel, which
// brings its own HTTPS), and so are the health checks.
func (h *HTTPS) RedirectHTTP(next http.Handler) http.Handler {
	redirect := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ping" || r.URL.Path == "/healthz" || fromThisMachine(r) {
			next.ServeHTTP(w, r)
			return
		}
		host := r.Host
		if name, _, err := net.SplitHostPort(host); err == nil {
			host = name
		} else {
			host = strings.Trim(host, "[]")
		}
		if host == "" {
			http.Error(w, "use HTTPS", http.StatusBadRequest)
			return
		}
		if h.port != "443" {
			host = net.JoinHostPort(host, h.port)
		} else if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		// Temporary: browsers remember a permanent redirect, and the page
		// would stay unreachable after HTTPS is turned off again.
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Location", "https://"+host+r.URL.RequestURI())
		w.WriteHeader(http.StatusTemporaryRedirect)
	})
	if h.acme != nil {
		return h.acme.HTTPHandler(redirect)
	}
	return redirect
}

func fromThisMachine(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// certificateFiles is the owner's own certificate, read again when the files
// change, so a renewal needs no restart.
type certificateFiles struct {
	certFile, keyFile string

	mu        sync.Mutex
	cert      *tls.Certificate
	stamp     string
	checkedAt time.Time
}

const certificateCheckInterval = 10 * time.Second

func (c *certificateFiles) certificate() (*tls.Certificate, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cert != nil && time.Since(c.checkedAt) < certificateCheckInterval {
		return c.cert, nil
	}
	c.checkedAt = time.Now()
	stamp, err := fileStamp(c.certFile, c.keyFile)
	if err == nil && c.cert != nil && stamp == c.stamp {
		return c.cert, nil
	}
	var cert tls.Certificate
	if err == nil {
		cert, err = tls.LoadX509KeyPair(c.certFile, c.keyFile)
	}
	if err != nil {
		if c.cert != nil {
			// Such as a renewal that has replaced only one of the files.
			logger.Error("the new HTTPS certificate can't be read; still using the previous one", zap.Error(err))
			return c.cert, nil
		}
		return nil, fmt.Errorf("read the HTTPS certificate: %w", err)
	}
	c.cert, c.stamp = &cert, stamp
	return c.cert, nil
}

func fileStamp(paths ...string) (string, error) {
	var b strings.Builder
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "%d/%d;", info.ModTime().UnixNano(), info.Size())
	}
	return b.String(), nil
}
