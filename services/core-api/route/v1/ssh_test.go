package v1

import (
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
	"golang.org/x/crypto/ssh"
)

// The host's SSH password used to be a query parameter of the terminal
// websocket, so it landed in URLs and access logs (#18). It is now the
// first websocket message, and a failed login is not retried forever.
func TestSSHCredentialsComeFromTheFirstMessageNotTheURL(t *testing.T) {
	var mu sync.Mutex
	var attempts []string
	oldLook, oldDial := sshLookPath, newSSHClient
	sshLookPath = func(string) (string, error) { return "/usr/bin/ssh", nil }
	newSSHClient = func(user, password, port string) (*ssh.Client, error) {
		mu.Lock()
		attempts = append(attempts, user+":"+password+"@"+port)
		mu.Unlock()
		return nil, errors.New("authentication failed")
	}
	t.Cleanup(func() { sshLookPath, newSSHClient = oldLook, oldDial })

	e := echo.New()
	e.GET("/v1/sys/wsssh", WsSsh)
	server := httptest.NewServer(e)
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/v1/sys/wsssh"

	read := func(conn *websocket.Conn) string {
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, msg, err := conn.ReadMessage()
		if err != nil {
			return "error: " + err.Error()
		}
		return string(msg)
	}

	// Credentials in the URL are ignored.
	conn, _, err := websocket.DefaultDialer.Dial(wsURL+"?username=root&password=from-url&port=22", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.WriteJSON(map[string]string{"type": "resize"})
	if msg := read(conn); !strings.Contains(msg, "empty") {
		t.Errorf("reply = %q", msg)
	}
	conn.Close()

	// Credentials in the first message are used, once.
	conn, _, err = websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.WriteJSON(map[string]string{"type": "login", "username": "admin", "password": "from-message", "port": "22"})
	if msg := read(conn); !strings.Contains(msg, "authentication failed") {
		t.Errorf("reply = %q", msg)
	}
	conn.Close()
	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	if len(attempts) != 1 || attempts[0] != "admin:from-message@22" {
		t.Fatalf("SSH login attempts = %q, want exactly one with the message's credentials", attempts)
	}
}
