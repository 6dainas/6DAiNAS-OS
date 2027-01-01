package alerts

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
)

// hook is a webhook receiver whose answer can be changed.
type hook struct {
	*httptest.Server
	mu     sync.Mutex
	status int
	got    []map[string]string
}

func newHook(t *testing.T) *hook {
	h := &hook{status: http.StatusNoContent}
	h.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		h.mu.Lock()
		defer h.mu.Unlock()
		h.got = append(h.got, body)
		w.WriteHeader(h.status)
	}))
	t.Cleanup(h.Close)
	return h
}

func (h *hook) answer(status int) { h.mu.Lock(); h.status = status; h.mu.Unlock() }

func (h *hook) received() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := []string{}
	for _, b := range h.got {
		out = append(out, b["severity"]+" "+b["title"])
	}
	return out
}

// mailServer is a small SMTP server; with a certificate it offers STARTTLS
// and then asks for a sign-in.
type mailServer struct {
	net.Listener
	tls  *tls.Config
	mu   sync.Mutex
	got  []string // raw messages
	auth string
}

func newMailServer(t *testing.T, tlsConfig *tls.Config) *mailServer {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	m := &mailServer{Listener: l, tls: tlsConfig}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go m.serve(conn)
		}
	}()
	return m
}

func (m *mailServer) port() int { return m.Addr().(*net.TCPAddr).Port }

func (m *mailServer) serve(conn net.Conn) {
	defer func() { conn.Close() }()
	r := bufio.NewReader(conn)
	say := func(s string) { _, _ = io.WriteString(conn, s+"\r\n") }
	say("220 test")
	secure := false
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		switch verb := strings.ToUpper(strings.Fields(line + " x")[0]); verb {
		case "EHLO":
			switch {
			case secure:
				say("250-test\r\n250 AUTH PLAIN")
			case m.tls != nil:
				say("250-test\r\n250 STARTTLS")
			default:
				say("250 test")
			}
		case "STARTTLS":
			say("220 go")
			conn = tls.Server(conn, m.tls)
			r, secure = bufio.NewReader(conn), true
		case "AUTH":
			m.mu.Lock()
			m.auth = strings.TrimSpace(line)
			m.mu.Unlock()
			say("235 ok")
		case "DATA":
			say("354 go")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			m.mu.Lock()
			m.got = append(m.got, b.String())
			m.mu.Unlock()
			say("250 ok")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func (m *mailServer) messages() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.got...)
}

func start(t *testing.T, dir string) *Notifier {
	t.Helper()
	logger.LogInitConsoleOnly()
	n, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); n.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	return n
}

func quickRetries(t *testing.T) {
	old := retryDelays
	retryDelays = []time.Duration{5 * time.Millisecond, 5 * time.Millisecond}
	t.Cleanup(func() { retryDelays = old })
}

// idle waits until nothing is queued.
func idle(t *testing.T, n *Notifier) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		n.mu.Lock()
		left := len(n.pending[ChannelWebhook]) + len(n.pending[ChannelEmail])
		n.mu.Unlock()
		if left == 0 {
			return
		}
	}
	t.Fatal("alerts are still queued")
}

func alert(severity Severity) Alert {
	return Alert{Key: "disk|1", Severity: severity, Title: "Disk failing", Message: "Température élevée", Time: time.Now()}
}

func webhookTo(url string) Settings {
	s := defaultSettings()
	s.Webhook = Webhook{Enabled: true, URL: url}
	return s
}

func mustUpdate(t *testing.T, n *Notifier, s Settings) {
	t.Helper()
	if err := n.Update(s); err != nil {
		t.Fatal(err)
	}
}

func wantReceived(t *testing.T, h *hook, want ...string) {
	t.Helper()
	if got := h.received(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("webhook got %q, want %q", got, want)
	}
}

// "A critical alert arrives by webhook and by email in a test."
func TestCriticalAlertArrivesByWebhookAndEmail(t *testing.T) {
	cert := httptest.NewUnstartedServer(nil)
	cert.StartTLS()
	defer cert.Close()
	tlsRoots = x509.NewCertPool()
	tlsRoots.AddCert(cert.Certificate())
	defer func() { tlsRoots = nil }()

	h := newHook(t)
	m := newMailServer(t, &tls.Config{Certificates: cert.TLS.Certificates})
	n := start(t, t.TempDir())
	s := webhookTo(h.URL)
	s.Email = Email{Enabled: true, Host: "127.0.0.1", Port: m.port(), Security: SecurityStartTLS,
		Username: "nas", Password: "hunter2", From: "NAS <nas@example.com>", To: []string{"a@example.com", "b@example.com"}}
	mustUpdate(t, n, s)
	n.Handle(alert(Critical))
	idle(t, n)

	wantReceived(t, h, "critical Disk failing")
	if h.got[0]["message"] != "Température élevée" || !strings.Contains(h.got[0]["text"], "Critical: Disk failing") {
		t.Errorf("webhook body: %v", h.got[0])
	}
	got := m.messages()
	if len(got) != 1 {
		t.Fatalf("%d emails, want 1; status %+v", len(got), n.Status()[ChannelEmail])
	}
	msg, err := mail.ReadMessage(strings.NewReader(got[0]))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(quotedprintable.NewReader(msg.Body))
	if !strings.Contains(msg.Header.Get("Subject"), "Critical: Disk failing") || !strings.Contains(string(body), "Température élevée") {
		t.Errorf("email:\n%s", got[0])
	}
	if to, _ := msg.Header.AddressList("To"); len(to) != 2 {
		t.Errorf("recipients: %v", msg.Header.Get("To"))
	}
	if m.auth == "" {
		t.Error("did not sign in to the mail server")
	}
}

// "The same alert is not sent again on every check", also after a restart.
func TestAlertIsSentOnceUntilItChanges(t *testing.T) {
	h := newHook(t)
	dir := t.TempDir()
	n := start(t, dir)
	mustUpdate(t, n, webhookTo(h.URL))
	handle := func(n *Notifier, severities ...Severity) {
		for _, severity := range severities {
			n.Handle(alert(severity))
			idle(t, n)
		}
	}
	// Nothing was reported, warnings are off by default, repeats are quiet,
	// and a critical problem that eases and returns is not new.
	handle(n, Resolved, Warning, Critical, Critical, Warning, Critical)
	wantReceived(t, h, "critical Disk failing")

	n = start(t, dir)
	handle(n, Critical)
	wantReceived(t, h, "critical Disk failing")
	handle(n, Resolved, Resolved, Critical)
	wantReceived(t, h, "critical Disk failing", "resolved Disk failing", "critical Disk failing")

	s := webhookTo(h.URL)
	s.IncludeWarnings = true
	mustUpdate(t, n, s)
	handle(n, Warning, Warning)
	if got := h.received(); len(got) != 4 || got[3] != "warning Disk failing" {
		t.Fatalf("with warnings on: %q", got)
	}
}

func TestFailedSendIsRetriedAndShown(t *testing.T) {
	quickRetries(t)
	h := newHook(t)
	h.answer(http.StatusInternalServerError)
	n := start(t, t.TempDir())
	mustUpdate(t, n, webhookTo(h.URL+"/SECRET"))
	n.Handle(alert(Critical))
	idle(t, n)
	if got := len(h.received()); got != 1+len(retryDelays) {
		t.Fatalf("%d attempts, want %d", got, 1+len(retryDelays))
	}
	if status := n.Status()[ChannelWebhook]; !strings.Contains(status.LastError, "500") || status.LastErrorAt == nil {
		t.Fatalf("status after failing: %+v", status)
	}

	// The next check reports the problem again: it was never delivered.
	h.answer(http.StatusOK)
	n.Handle(alert(Critical))
	idle(t, n)
	if status := n.Status()[ChannelWebhook]; status.LastError != "" || status.LastSentAt == nil {
		t.Fatalf("status after success: %+v", status)
	}

	h.Close()
	if err := n.SendTest(context.Background(), ChannelWebhook); err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("error must not show the webhook address: %v", err)
	}
}

func TestRedirectIsNotASuccess(t *testing.T) {
	srv := httptest.NewServer(http.RedirectHandler("/login", http.StatusFound))
	defer srv.Close()
	if err := (Webhook{URL: srv.URL}).send(context.Background(), alert(Critical)); err == nil {
		t.Fatal("a redirect counted as delivered")
	}
}

func TestPasswordIsKeptPrivate(t *testing.T) {
	logger.LogInitConsoleOnly()
	dir := t.TempDir()
	n, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := defaultSettings()
	s.Email = Email{Enabled: true, Host: "mail.example.com", Port: 587, Security: SecurityStartTLS,
		Username: "nas", Password: "hunter2", From: "nas@example.com", To: []string{"a@example.com"}}
	mustUpdate(t, n, s)

	if info, err := os.Stat(filepath.Join(dir, settingsFile)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("settings file: %v %v", info.Mode(), err)
	}
	if view, set := n.Settings(); view.Email.Password != "" || !set {
		t.Fatalf("the password is returned: %+v set=%v", view.Email, set)
	}

	// Saving without the password keeps it ...
	s.Email.Password = ""
	s.Email.To = []string{"b@example.com"}
	mustUpdate(t, n, s)
	if n.settings.Email.Password != "hunter2" {
		t.Fatal("the saved password was lost")
	}
	// ... but never for another server, and it is not sent in the clear.
	other := s
	other.Email.Host = "evil.example.com"
	if err := n.Update(other); err == nil {
		t.Fatal("the saved password was reused for another server")
	}
	other.Email.Enabled = false
	if err := n.Update(other); err == nil {
		t.Fatal("the saved password was reused for another server while email is off")
	}
	clear := s
	clear.Email.Security = SecurityNone
	if err := n.Update(clear); err == nil {
		t.Fatal("accepted a sign-in without encryption")
	}
}

func TestStartTLSIsRequired(t *testing.T) {
	m := newMailServer(t, nil)
	e := Email{Host: "127.0.0.1", Port: m.port(), Security: SecurityStartTLS, From: "nas@example.com", To: []string{"a@example.com"}}
	if err := e.send(context.Background(), alert(Critical)); err == nil || len(m.messages()) != 0 {
		t.Fatalf("sent without encryption: %v", err)
	}
	e.Security = SecurityNone
	// A title can't add headers to the email.
	a := alert(Critical)
	a.Title = "x\r\nBcc: victim@example.com"
	if err := e.send(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	msg, err := mail.ReadMessage(strings.NewReader(m.messages()[0]))
	if err != nil || msg.Header.Get("Bcc") != "" {
		t.Fatalf("header injected: %v %v", msg, err)
	}
}

func TestReadingAlertsFromEvents(t *testing.T) {
	a, err := FromEvent("x:y", map[string]string{"severity": `"critical"`, "title": `"Say \"hi\""`, "message": "m", "id": "7"})
	if err != nil || a.Severity != Critical || a.Title != `Say "hi"` || a.Key != "x:y|7" {
		t.Fatalf("%+v %v", a, err)
	}
	if _, err := FromEvent("x:y", map[string]string{"severity": "info", "title": "t"}); err == nil {
		t.Error("accepted an unknown severity")
	}

	removed, ok := FromDiskEvent("local-storage:disk:removed", map[string]string{"serial": "S1", "model": "WD Red", "tran": "ata"})
	added, _ := FromDiskEvent("local-storage:disk:added", map[string]string{"serial": "S1"})
	if !ok || removed.Severity != Critical || added.Severity != Resolved || added.Key != removed.Key {
		t.Errorf("disk events: %+v %+v", removed, added)
	}
	if _, ok := FromDiskEvent("local-storage:disk:removed", map[string]string{"serial": "S1", "tran": "usb"}); ok {
		t.Error("unplugging a USB drive is not an alert")
	}
}
