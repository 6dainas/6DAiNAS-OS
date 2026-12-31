package service

import (
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-Gateway/common"
	"github.com/spf13/viper"
)

func init() { logger.LogInitConsoleOnly() }

func httpsConfig(values map[string]string) *viper.Viper {
	config := viper.New()
	for k, v := range values {
		config.Set(k, v)
	}
	return config
}

func TestLoadHTTPSSettings(t *testing.T) {
	s, err := LoadHTTPSSettings(httpsConfig(nil))
	if err != nil || s.Enabled || s.HSTS || s.Port != "443" {
		t.Errorf("defaults = %+v, %v", s, err)
	}
	s, err = LoadHTTPSSettings(httpsConfig(map[string]string{
		common.ConfigKeyHTTPS: "Yes", common.ConfigKeyHTTPSPort: "8443", common.ConfigKeyACMEDomains: "NAS.example.com, b.example.com",
	}))
	if err != nil || !s.Enabled || s.Port != "8443" || len(s.ACMEDomains) != 2 || s.ACMEDomains[0] != "nas.example.com" {
		t.Errorf("settings = %+v, %v", s, err)
	}
	for _, bad := range []map[string]string{
		{common.ConfigKeyHTTPS: "maybe"},
		{common.ConfigKeyHTTPSPort: "https"},
		{common.ConfigKeyHTTPSPort: "70000"},
		{common.ConfigKeyHTTPSCert: "/a.crt"},
	} {
		if _, err := LoadHTTPSSettings(httpsConfig(bad)); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func startHTTPS(t *testing.T, dir string, handler http.Handler) *HTTPS {
	t.Helper()
	h, err := NewHTTPS(HTTPSSettings{Enabled: true, Port: "443"}, dir)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	h.start(listener, handler)
	t.Cleanup(func() { h.server.Close() })
	return h
}

func TestHTTPSWithTheSelfSignedCertificate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tls")
	h := startHTTPS(t, dir, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "secure") }))

	// A client that was told to trust the certificate gets no warning.
	cert, err := h.certs.certificate()
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert.Leaf)
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}}
	defer client.CloseIdleConnections()
	res, err := client.Get("https://" + h.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if body, _ := io.ReadAll(res.Body); string(body) != "secure" {
		t.Errorf("body %q", body)
	}
	if cert.Leaf.IsCA {
		t.Error("the certificate is a CA: a device trusting it would trust any site it signs")
	}
	if info, err := os.Stat(filepath.Join(dir, "self-signed.key")); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("key file: %v, %v", info, err)
	}
}

func TestSelfSignedCertificateIsKeptAndRenewed(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	source := func() *selfSigned {
		return &selfSigned{certFile: filepath.Join(dir, "c"), keyFile: filepath.Join(dir, "k"), now: func() time.Time { return now }}
	}
	serial := func() string {
		cert, err := source().certificate()
		if err != nil {
			t.Fatal(err)
		}
		return cert.Leaf.SerialNumber.String()
	}
	first := serial()
	if serial() != first {
		t.Error("a restart made a new certificate")
	}
	now = now.Add(selfSignedLifetime - selfSignedRenew)
	if serial() == first {
		t.Error("not renewed before it expires")
	}
	if err := os.WriteFile(filepath.Join(dir, "c"), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	serial() // must recover
}

func TestOwnCertificateIsReadAgainAfterARenewal(t *testing.T) {
	dir := t.TempDir()
	made := &selfSigned{certFile: filepath.Join(dir, "c"), keyFile: filepath.Join(dir, "k"), now: time.Now}
	if _, err := made.create(); err != nil {
		t.Fatal(err)
	}
	own := &certificateFiles{certFile: made.certFile, keyFile: made.keyFile}
	get := func() string {
		own.checkedAt = time.Time{}
		cert, err := own.certificate()
		if err != nil {
			t.Fatal(err)
		}
		return string(cert.Certificate[0])
	}
	first := get()
	if err := os.WriteFile(made.keyFile, []byte("half written"), 0o600); err != nil {
		t.Fatal(err)
	}
	if get() != first {
		t.Error("previous certificate not kept while the files don't match")
	}
	if _, err := made.create(); err != nil {
		t.Fatal(err)
	}
	if get() == first {
		t.Error("renewed certificate not picked up")
	}

	if _, err := NewHTTPS(HTTPSSettings{CertFile: "/missing", KeyFile: "/missing"}, t.TempDir()); err == nil {
		t.Error("missing certificate files accepted")
	}
}

func TestRedirectHTTP(t *testing.T) {
	served := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	for _, c := range []struct{ port, remote, host, target, want string }{
		{"443", "192.168.1.5:1", "nas.local", "/ui/?a=b", "https://nas.local/ui/?a=b"},
		{"443", "192.168.1.5:1", "nas.local:8080", "/", "https://nas.local/"},
		{"8443", "192.168.1.5:1", "nas.local:80", "/", "https://nas.local:8443/"},
		{"443", "192.168.1.5:1", "[fd00::1]:80", "/", "https://[fd00::1]/"},
		{"8443", "192.168.1.5:1", "[fd00::1]", "/", "https://[fd00::1]:8443/"},
		{"443", "192.168.1.5:1", "nas.local", "/healthz", ""},
		{"443", "192.168.1.5:1", "nas.local", "/ping", ""},
		{"443", "127.0.0.1:1", "nas.local", "/", ""},
	} {
		h := &HTTPS{port: c.port}
		r := httptest.NewRequest(http.MethodPost, c.target, nil)
		r.RemoteAddr, r.Host = c.remote, c.host
		rec := httptest.NewRecorder()
		h.RedirectHTTP(served).ServeHTTP(rec, r)
		wantCode := http.StatusTemporaryRedirect
		if c.want == "" {
			wantCode = http.StatusOK
		}
		if rec.Code != wantCode || rec.Header().Get("Location") != c.want {
			t.Errorf("%s%s from %s: %d %q, want %d %q", c.host, c.target, c.remote, rec.Code, rec.Header().Get("Location"), wantCode, c.want)
		}
	}
}
