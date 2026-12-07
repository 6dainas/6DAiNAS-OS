package service

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestNewSystemUpdateCommandUsesStableDetachedTransientUnit(t *testing.T) {
	cmd, err := newSystemUpdateCommand("0.6.0-beta.5", "https://install.6dainas.cloud/update")
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{
		"--unit=6dainas-update.service",
		"--collect",
		"--no-block",
		"--property=Type=exec",
		"--setenv=SIXDAINAS_UPDATE_URL=https://install.6dainas.cloud/update",
		"--setenv=SIXDAINAS_UPGRADE_LOG=/var/log/6dainas-os/upgrade.log",
	} {
		if !slices.Contains(cmd.Args, required) {
			t.Fatalf("systemd-run args do not contain %q: %#v", required, cmd.Args)
		}
	}
	if !slices.Contains(cmd.Env, "LC_ALL=C") {
		t.Fatalf("systemd-run environment does not force stable diagnostics: %#v", cmd.Env)
	}
	script := cmd.Args[len(cmd.Args)-1]
	if !strings.Contains(script, "sleep 2") || !strings.Contains(script, "set -uo pipefail") {
		t.Fatalf("update script is not delayed and fail-closed: %q", script)
	}
	if !strings.Contains(script, "CasaOS upgrade failed") || !strings.Contains(script, "SIXDAINAS_UPGRADE_LOG") {
		t.Fatalf("update wrapper does not publish a legacy-compatible failure marker: %q", script)
	}
}

func TestNewSystemUpdateCommandRejectsUnsafeURL(t *testing.T) {
	for _, rawURL := range []string{
		"http://install.6dainas.cloud/update",
		"https://user:password@install.6dainas.cloud/update",
		"not-a-url",
	} {
		if _, err := newSystemUpdateCommand("0.6.0-beta.5", rawURL); err == nil {
			t.Fatalf("unsafe update URL was accepted: %q", rawURL)
		}
	}
}

func TestSystemUpdateCommandErrorClassifiesDuplicateUnit(t *testing.T) {
	runErr := errors.New("exit status 1")
	err := systemUpdateCommandError(runErr, []byte(
		"Failed to start transient service unit: Unit 6dainas-update.service already exists.",
	))
	if !errors.Is(err, ErrSystemUpdateAlreadyRunning) {
		t.Fatalf("duplicate transient unit was not classified as already running: %v", err)
	}
}

func TestSystemUpdateCommandErrorPreservesOtherFailures(t *testing.T) {
	runErr := errors.New("exit status 1")
	err := systemUpdateCommandError(runErr, []byte("Failed to connect to bus: No such file or directory"))
	if errors.Is(err, ErrSystemUpdateAlreadyRunning) {
		t.Fatalf("unrelated systemd-run failure was classified as already running: %v", err)
	}
	if !errors.Is(err, runErr) {
		t.Fatalf("systemd-run failure does not wrap its cause: %v", err)
	}
}
