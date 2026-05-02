package command

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ExecResultStrings runs a command and returns stdout lines.
func ExecResultStrings(name string, args ...string) ([]string, error) {
	cmd := exec.Command(name, args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	if err := cmd.Run(); err != nil {
		return nil, err
	}

	var lines []string
	for _, line := range bytes.Split(buf.Bytes(), []byte("\n")) {
		if trimmed := bytes.TrimSpace(line); len(trimmed) > 0 {
			lines = append(lines, string(trimmed))
		}
	}
	return lines, nil
}

// OnlyExec runs a shell command via bash -c and returns trimmed stdout.
func OnlyExec(shellCmd string) (string, error) {
	out, err := exec.Command("bash", "-c", shellCmd).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// ExecuteScripts runs all executable files in dir sequentially.
func ExecuteScripts(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		scriptPath := filepath.Join(dir, entry.Name())
		cmd := exec.Command(scriptPath)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		_ = cmd.Run()
	}
}

// ExecResultStrArray runs a shell command via bash -c and returns output lines.
func ExecResultStrArray(shellCmd string) ([]string, error) {
	out, err := exec.Command("bash", "-c", shellCmd).Output()
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, line := range bytes.Split(out, []byte("\n")) {
		if trimmed := bytes.TrimSpace(line); len(trimmed) > 0 {
			lines = append(lines, string(trimmed))
		}
	}
	return lines, nil
}
