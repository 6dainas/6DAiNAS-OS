package alerts

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const sendTimeout = 25 * time.Second

// tlsRoots replaces the system's certificate authorities in tests.
var tlsRoots *x509.CertPool

// webhookClient has its own transport on purpose: http.DefaultTransport
// adds the internal service token to requests for local services.
var webhookClient = &http.Client{
	Transport: &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		TLSHandshakeTimeout: 10 * time.Second,
		DisableKeepAlives:   true,
	},
	// A redirected POST turns into a GET, which would look like a success.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func deviceName() string {
	if name, err := os.Hostname(); err == nil && name != "" {
		return name
	}
	return "6DAiNAS"
}

func (a Alert) heading() string {
	switch a.Severity {
	case Critical:
		return "Critical: " + a.Title
	case Warning:
		return "Warning: " + a.Title
	case Resolved:
		return "Resolved: " + a.Title
	}
	return a.Title
}

func (s Settings) send(ctx context.Context, ch Channel, a Alert) error {
	if err := s.check(ch); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	if ch == ChannelEmail {
		return s.Email.send(ctx, a)
	}
	return s.Webhook.send(ctx, a)
}

func (w Webhook) send(ctx context.Context, a Alert) error {
	text := fmt.Sprintf("[%s] %s", deviceName(), a.heading())
	if a.Message != "" {
		text += "\n" + a.Message
	}
	body, err := json.Marshal(map[string]string{
		"id":       a.Key,
		"severity": string(a.Severity),
		"title":    a.Title,
		"message":  a.Message,
		"device":   deviceName(),
		"time":     a.Time.UTC().Format(time.RFC3339),
		// The whole alert as one text, under the names chat tools read:
		// "text" (Slack, Mattermost) and "content" (Discord, which takes
		// at most 2000 characters).
		"text":    text,
		"content": truncate(text, 2000),
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(body))
	if err != nil {
		return errors.New("the webhook address is not valid")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "6DAiNAS-OS")
	resp, err := webhookClient.Do(req)
	if err != nil {
		// Without the address: it often contains a secret.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return fmt.Errorf("could not reach the webhook: %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("the webhook answered %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	return nil
}

func (e Email) send(ctx context.Context, a Alert) error {
	from, err := mail.ParseAddress(e.From)
	if err != nil {
		return err
	}
	message, err := e.message(from, a)
	if err != nil {
		return err
	}

	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(e.Host, strconv.Itoa(e.Port)))
	if err != nil {
		return fmt.Errorf("could not reach the mail server: %w", err)
	}
	defer conn.Close()
	// Ends the reads and writes below on timeout and when the service stops.
	tcpConn := conn
	defer context.AfterFunc(ctx, func() { tcpConn.Close() })()

	tlsConfig := &tls.Config{ServerName: e.Host, MinVersion: tls.VersionTLS12, RootCAs: tlsRoots}
	if e.Security == SecurityTLS {
		tlsConn := tls.Client(conn, tlsConfig)
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			return fmt.Errorf("secure connection to the mail server failed: %w", err)
		}
		conn = tlsConn
	}

	step := func(what string, err error) error {
		if ctx.Err() != nil {
			return fmt.Errorf("the mail server did not answer in time (%s)", what)
		}
		return fmt.Errorf("%s: %w", what, err)
	}
	client, err := smtp.NewClient(conn, e.Host)
	if err != nil {
		return step("greeting from the mail server", err)
	}
	if e.Security == SecurityStartTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("the mail server does not offer STARTTLS, so nothing was sent")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return step("secure connection to the mail server", err)
		}
	}
	if e.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", e.Username, e.Password, e.Host)); err != nil {
			return step("signing in to the mail server", err)
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return step("sender refused", err)
	}
	for _, to := range e.To {
		address, err := mail.ParseAddress(to)
		if err != nil {
			return err
		}
		if err := client.Rcpt(address.Address); err != nil {
			return step("recipient "+address.Address+" refused", err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return step("message refused", err)
	}
	if _, err := w.Write(message); err != nil {
		return step("sending the message", err)
	}
	if err := w.Close(); err != nil {
		return step("message refused", err)
	}
	// The server has accepted the message: a failed goodbye changes nothing.
	_ = client.Quit()
	return nil
}

func (e Email) message(from *mail.Address, a Alert) ([]byte, error) {
	to := make([]string, 0, len(e.To))
	for _, address := range e.To {
		parsed, err := mail.ParseAddress(address)
		if err != nil {
			return nil, err
		}
		to = append(to, parsed.String())
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}
	_, domain, _ := strings.Cut(from.Address, "@")

	var b bytes.Buffer
	header := func(name, value string) { fmt.Fprintf(&b, "%s: %s\r\n", name, value) }
	header("From", from.String())
	header("To", strings.Join(to, ",\r\n "))
	header("Subject", mime.QEncoding.Encode("utf-8", oneLine(fmt.Sprintf("[%s] %s", deviceName(), a.heading()), 300)))
	header("Date", a.Time.Format(time.RFC1123Z))
	header("Message-ID", "<"+hex.EncodeToString(id)+"@"+domain+">")
	header("Auto-Submitted", "auto-generated")
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")

	text := a.heading() + "\n\n"
	if a.Message != "" {
		text += a.Message + "\n\n"
	}
	text += fmt.Sprintf("NAS: %s\nTime: %s\n", deviceName(), a.Time.Format("2006-01-02 15:04 MST"))
	w := quotedprintable.NewWriter(&b)
	if _, err := w.Write([]byte(text)); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
