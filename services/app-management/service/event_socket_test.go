package service

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-AppManagement/pkg/config"
)

// #24: events go to the message bus socket in the runtime directory, not the
// old /tmp/message-bus.sock.
func TestPublishEventInSocketUsesRuntimeDirSocket(t *testing.T) {
	dir := t.TempDir()
	old := config.CommonInfo.RuntimePath
	config.CommonInfo.RuntimePath = dir
	t.Cleanup(func() { config.CommonInfo.RuntimePath = old })

	if got, want := messageBusSocket(), filepath.Join(dir, "message-bus.sock"); got != want {
		t.Fatalf("messageBusSocket() = %q, want %q", got, want)
	}

	l, err := platform.ListenUnixSocket(messageBusSocket(), 0o660)
	if err != nil {
		t.Fatal(err)
	}
	type request struct{ method, path, body string }
	got := make(chan request, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- request{r.Method, r.URL.EscapedPath(), string(b)}
	})}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })

	resp, err := publishEventInSocket(context.Background(), messageBusSocket(), "app-management", "app-management:app:install-progress", map[string]string{"progress": "50"})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %s", resp.Status)
	}

	r := <-got
	if r.method != http.MethodPost || r.path != "/v2/message_bus/event/app-management/app-management:app:install-progress" || r.body != `{"progress":"50"}` {
		t.Fatalf("bus got %+v", r)
	}
}
