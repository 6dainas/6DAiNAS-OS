package alerts

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"unicode"
)

// How the connection to the mail server is protected.
const (
	SecurityStartTLS = "starttls"
	SecurityTLS      = "tls"
	SecurityNone     = "none"
)

const maxRecipients = 20

// Settings say where alerts go. They are stored in a file only the user
// service and root can read, because of the SMTP password.
type Settings struct {
	IncludeWarnings bool    `json:"include_warnings"`
	Webhook         Webhook `json:"webhook"`
	Email           Email   `json:"email"`
}

type Webhook struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
}

type Email struct {
	Enabled  bool     `json:"enabled"`
	Host     string   `json:"host"`
	Port     int      `json:"port"`
	Security string   `json:"security"`
	Username string   `json:"username"`
	Password string   `json:"password,omitempty"`
	From     string   `json:"from"`
	To       []string `json:"to"`
}

func defaultSettings() Settings {
	return Settings{Email: Email{Port: 587, Security: SecurityStartTLS, To: []string{}}}
}

func (s Settings) enabled(ch Channel) bool {
	if ch == ChannelEmail {
		return s.Email.Enabled
	}
	return s.Webhook.Enabled
}

func (s Settings) check(ch Channel) error {
	if ch == ChannelEmail {
		return s.Email.check()
	}
	return s.Webhook.check()
}

func (w Webhook) check() error {
	if w.URL == "" {
		return errors.New("enter the webhook address")
	}
	u, err := url.Parse(w.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || len(w.URL) > 2048 {
		return errors.New("the webhook address must be a full http:// or https:// address")
	}
	return nil
}

func (e Email) check() error {
	switch {
	case e.Host == "":
		return errors.New("enter the mail server")
	case strings.ContainsFunc(e.Host, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '/' }):
		return errors.New("the mail server must be a host name or an IP address")
	case e.Port < 1 || e.Port > 65535:
		return errors.New("the mail server port must be between 1 and 65535")
	case e.Security != SecurityStartTLS && e.Security != SecurityTLS && e.Security != SecurityNone:
		return errors.New("choose how the connection to the mail server is protected")
	case e.Username != "" && e.Security == SecurityNone:
		return errors.New("signing in to the mail server needs STARTTLS or TLS, otherwise the password is sent in the clear")
	case e.Username != "" && e.Password == "":
		return errors.New("enter the mail server password")
	case len(e.To) == 0:
		return errors.New("enter at least one address to send alerts to")
	case len(e.To) > maxRecipients:
		return fmt.Errorf("alerts can go to at most %d addresses", maxRecipients)
	}
	if _, err := mail.ParseAddress(e.From); err != nil {
		return errors.New("enter a valid sender address")
	}
	for _, to := range e.To {
		if _, err := mail.ParseAddress(to); err != nil {
			return fmt.Errorf("%q is not a valid email address", to)
		}
	}
	return nil
}

// sameAccount reports whether both settings sign in to the same mail
// account, so the saved password still belongs to it.
func (e Email) sameAccount(o Email) bool {
	return strings.EqualFold(e.Host, o.Host) && e.Port == o.Port && e.Username == o.Username
}

// merge cleans up settings sent by the UI and fills in the saved password,
// which the UI never gets to see. The saved password is only reused for the
// same server and user: otherwise pointing the settings at another server
// would hand it over.
func (s Settings) merge(saved Settings) (Settings, error) {
	s.Webhook.URL = strings.TrimSpace(s.Webhook.URL)
	e := &s.Email
	e.Host, e.Username, e.From = strings.TrimSpace(e.Host), strings.TrimSpace(e.Username), strings.TrimSpace(e.From)
	to := []string{}
	for _, address := range e.To {
		if address = strings.TrimSpace(address); address != "" {
			to = append(to, address)
		}
	}
	e.To = to

	switch {
	case e.Username == "":
		e.Password = ""
	case e.Password != "":
	case e.sameAccount(saved.Email):
		e.Password = saved.Email.Password
	case saved.Email.Password != "":
		return Settings{}, errors.New("enter the mail server password again: the server, port or user name changed")
	}
	for _, ch := range channels {
		if s.enabled(ch) {
			if err := s.check(ch); err != nil {
				return Settings{}, err
			}
		}
	}
	return s, nil
}
