//go:build unix

package platform

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestListenUnixSocketSetsModeAndReplacesStaleSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), MessageBusSocketName)

	// A stale socket from a crashed run.
	stale, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	stale.(*net.UnixListener).SetUnlinkOnClose(false)
	stale.Close()

	l, err := ListenUnixSocket(path, 0o660)
	if err != nil {
		t.Fatalf("ListenUnixSocket over a stale socket: %v", err)
	}
	defer l.Close()

	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSocket == 0 || fi.Mode().Perm() != 0o660 {
		t.Fatalf("socket mode = %v, want a socket with 0660", fi.Mode())
	}
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	c.Close()
}

func TestListenUnixSocketRefusesToDeleteOtherFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "important")
	if err := os.WriteFile(path, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ListenUnixSocket(path, 0o660); err == nil {
		t.Fatal("expected an error for a regular file at the socket path")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "keep me" {
		t.Fatalf("regular file was touched: %q, %v", b, err)
	}
}

func TestMessageBusSocketIsInRuntimeDir(t *testing.T) {
	t.Setenv(EnvRuntimeDir, "/run/test-6dainas")
	if got := MessageBusSocketFile(); got != "/run/test-6dainas/message-bus.sock" {
		t.Fatalf("MessageBusSocketFile() = %q", got)
	}
}
