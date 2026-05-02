package ssh

import (
	"bytes"
	"fmt"
	"io"
	"net"

	gossh "golang.org/x/crypto/ssh"
)

// SshConn wraps an SSH session for terminal use.
type SshConn struct {
	session *gossh.Session
	StdinPipe  io.WriteCloser
	StdoutPipe io.Reader
}

// NewSshClient creates an SSH client connection with password auth.
func NewSshClient(userName, password, port string) (*gossh.Client, error) {
	config := &gossh.ClientConfig{
		User: userName,
		Auth: []gossh.AuthMethod{
			gossh.Password(password),
		},
		HostKeyCallback: gossh.InsecureIgnoreHostKey(),
	}

	addr := net.JoinHostPort("127.0.0.1", port)
	client, err := gossh.Dial("tcp", addr, config)
	if err != nil {
		return nil, fmt.Errorf("ssh dial failed: %w", err)
	}
	return client, nil
}

// NewSshConn opens a PTY session on an existing client.
func NewSshConn(cols, rows int, client *gossh.Client) (*SshConn, error) {
	session, err := client.NewSession()
	if err != nil {
		return nil, err
	}

	modes := gossh.TerminalModes{
		gossh.ECHO:          1,
		gossh.TTY_OP_ISPEED: 14400,
		gossh.TTY_OP_OSPEED: 14400,
	}

	if err := session.RequestPty("xterm", rows, cols, modes); err != nil {
		session.Close()
		return nil, err
	}

	stdin, err := session.StdinPipe()
	if err != nil {
		session.Close()
		return nil, err
	}

	stdout, err := session.StdoutPipe()
	if err != nil {
		session.Close()
		return nil, err
	}

	if err := session.Shell(); err != nil {
		session.Close()
		return nil, err
	}

	return &SshConn{
		session:    session,
		StdinPipe:  stdin,
		StdoutPipe: stdout,
	}, nil
}

// Close closes the SSH session.
func (c *SshConn) Close() {
	if c.session != nil {
		c.session.Close()
	}
}

// ReceiveWsMsg reads WebSocket messages and forwards them to the SSH stdin.
// Also copies data into logBuff. Signals quit on any error.
func (c *SshConn) ReceiveWsMsg(ws WsReadWriter, logBuff *bytes.Buffer, quitChan chan bool) {
	defer func() { quitChan <- true }()
	for {
		_, r, err := ws.NextReader()
		if err != nil {
			return
		}
		data, err := io.ReadAll(r)
		if err != nil {
			return
		}
		if logBuff != nil {
			logBuff.Write(data)
		}
		if _, err := c.StdinPipe.Write(data); err != nil {
			return
		}
	}
}

// SendComboOutput reads SSH stdout and sends it as binary WebSocket messages.
// Signals quit on any error.
func (c *SshConn) SendComboOutput(ws WsReadWriter, quitChan chan bool) {
	const binaryMessage = 2
	defer func() { quitChan <- true }()
	buf := make([]byte, 1024)
	for {
		n, err := c.StdoutPipe.Read(buf)
		if n > 0 {
			if werr := ws.WriteMessage(binaryMessage, buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// SessionWait waits for the SSH session to finish and signals quit.
func (c *SshConn) SessionWait(quitChan chan bool) {
	defer func() { quitChan <- true }()
	if c.session != nil {
		_ = c.session.Wait()
	}
}

// WsReadWriter is satisfied by *websocket.Conn (gorilla/websocket) without
// importing that package in common — avoids a heavy transitive dep here.
type WsReadWriter interface {
	NextReader() (messageType int, r io.Reader, err error)
	WriteMessage(messageType int, data []byte) error
}

// WsWriterCopy reads WebSocket messages from src and writes raw bytes to dst
// (e.g. a Docker hijacked TCP connection). Runs until closed or error.
func WsWriterCopy(dst net.Conn, src WsReadWriter) {
	for {
		_, r, err := src.NextReader()
		if err != nil {
			return
		}
		if _, err := io.Copy(dst, r); err != nil {
			return
		}
	}
}

// WsReaderCopy reads raw bytes from src and forwards them as binary WebSocket
// messages to dst. Runs until src is closed or an error occurs.
func WsReaderCopy(dst WsReadWriter, src net.Conn) {
	const binaryMessage = 2
	buf := make([]byte, 1024)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			if werr := dst.WriteMessage(binaryMessage, buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}
