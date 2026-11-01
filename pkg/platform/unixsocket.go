package platform

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
)

// MessageBusSocketName is the message bus's unix socket in the runtime
// directory. It used to be the fixed path /tmp/message-bus.sock, which any
// local user could create first (#24). Connections on it are trusted by the
// message bus, so it lives in the root-owned runtime directory with mode
// 0660.
const MessageBusSocketName = "message-bus.sock"

// MessageBusSocketFile returns RuntimeDir()/message-bus.sock.
func MessageBusSocketFile() string { return filepath.Join(RuntimeDir(), MessageBusSocketName) }

// ListenUnixSocket listens on a unix socket at path and sets its permission
// bits to mode. A stale socket left by an earlier run is removed first, but
// any other kind of file at path is an error rather than being deleted.
func ListenUnixSocket(path string, mode os.FileMode) (net.Listener, error) {
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("%s exists and is not a socket", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, mode); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}
