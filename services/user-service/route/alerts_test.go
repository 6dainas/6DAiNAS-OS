package route

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	v1 "github.com/IceWhaleTech/CasaOS-UserService/route/v1"
	"github.com/IceWhaleTech/CasaOS-UserService/service"
	"github.com/IceWhaleTech/CasaOS-UserService/service/alerts"
)

func newTestNotifier(t *testing.T) *alerts.Notifier {
	t.Helper()
	logger.LogInitConsoleOnly()
	n, err := alerts.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// "The settings API refuses users who are not admins", and it never
// returns the SMTP password (#197).
func TestAlertSettingsAreForAdminsAndHideThePassword(t *testing.T) {
	a := newAccounts(t)
	v1.Alerts = newTestNotifier(t)
	t.Cleanup(func() { v1.Alerts = nil })
	hits := 0
	hook := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer hook.Close()

	const settings, test = "/v1/users/alerts/settings", "/v1/users/alerts/test/webhook"
	for _, token := range []string{a.usrTok, ""} {
		for _, r := range [][2]string{{http.MethodGet, settings}, {http.MethodPut, settings}, {http.MethodPost, test}} {
			rec := a.do(t, token, r[0], r[1], map[string]any{})
			if rec.Code != http.StatusForbidden && (token != "" || rec.Code < 400 || rec.Code >= 500) {
				t.Errorf("%s %s without admin: status %d", r[0], r[1], rec.Code)
			}
		}
	}

	rec := a.do(t, a.adminTok, http.MethodPut, settings, map[string]any{
		"webhook": map[string]any{"enabled": true, "url": hook.URL},
		"email": map[string]any{"enabled": true, "host": "mail.example.com", "port": 465, "security": "tls",
			"username": "nas", "password": "hunter2", "from": "nas@example.com", "to": []string{"a@example.com"}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	for _, body := range []string{rec.Body.String(), a.do(t, a.adminTok, http.MethodGet, settings, nil).Body.String()} {
		if strings.Contains(body, "hunter2") || !strings.Contains(body, `"email_password_set":true`) {
			t.Errorf("settings answer: %s", body)
		}
	}
	if rec := a.do(t, a.adminTok, http.MethodPost, test, nil); rec.Code != http.StatusOK || hits != 1 {
		t.Errorf("test message: %d %s, %d received", rec.Code, rec.Body, hits)
	}
	if rec := a.do(t, a.adminTok, http.MethodPut, settings, map[string]any{"webhook": map[string]any{"enabled": true, "url": "ftp://x"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("bad address: %d", rec.Code)
	}
}

type alertEventStore struct {
	recordingEvents
	deleted []string
}

func (s *alertEventStore) DeleteEvent(id string) error {
	s.deleted = append(s.deleted, id)
	return nil
}

type alertRepo struct {
	service.Repository
	events *alertEventStore
}

func (r alertRepo) Event() service.EventService { return r.events }

func TestOnlySomeAlertsAreKeptForTheAlertsPage(t *testing.T) {
	n := newTestNotifier(t)
	events := &alertEventStore{}
	old := service.MyService
	service.MyService = alertRepo{events: events}
	t.Cleanup(func() { service.MyService = old })

	const disk = `{"sourceID":"local-storage","name":"local-storage:disk_health","uuid":"u","properties":{"severity":"critical","title":"t","id":"1"}}`
	forwardAlert([]byte(disk), n)
	storeEvent([]byte(disk), n)
	if len(events.stored) != 0 {
		t.Fatalf("disk health was stored: %+v", events.stored)
	}

	backup := func(severity string) {
		forwardAlert([]byte(`{"sourceID":"casaos","name":"casaos:config_backup","uuid":"u","properties":{"severity":"`+severity+`","title":"Backup failed","id":"config-backup"}}`), n)
	}
	backup("critical")
	backup("critical")
	backup("resolved")
	if len(events.stored) != 2 || len(events.deleted) != 3 {
		t.Fatalf("stored %+v, deleted %v", events.stored, events.deleted)
	}
	if first := events.stored[0]; first.UUID != events.stored[1].UUID || first.UUID != events.deleted[2] || !strings.Contains(first.Properties, "Backup failed") {
		t.Errorf("a repeat must replace the stored alert: %+v", events.stored)
	}
}
