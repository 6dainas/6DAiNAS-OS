package exec

import (
	"bytes"
	osexec "os/exec"
	"strings"
)

// Command returns an *os/exec.Cmd ready to run — alias so callers can use
// exec2.Command(...) without importing os/exec directly.
func Command(name string, args ...string) *osexec.Cmd {
	return osexec.Command(name, args...)
}

// Output runs a command and returns trimmed stdout.
func Output(name string, args ...string) (string, error) {
	var buf bytes.Buffer
	cmd := osexec.Command(name, args...)
	cmd.Stdout = &buf
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return strings.TrimSpace(buf.String()), nil
}
