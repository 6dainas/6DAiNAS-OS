package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
)

func TestNewSystemUpdateCommandUsesStableDetachedTransientUnit(t *testing.T) {
	scriptPath := filepath.Join(t.TempDir(), "update.sh")
	if err := os.WriteFile(scriptPath, []byte("#!/bin/bash\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd, err := newSystemUpdateCommand("0.6.0-beta.8", scriptPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{
		"--unit=6dainas-update.service",
		"--collect",
		"--no-block",
		"--property=Type=exec",
		"--setenv=SIXDAINAS_UPDATE_SCRIPT=" + scriptPath,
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
	// #12: the unit only runs the already verified file; it never downloads.
	for _, forbidden := range []string{"curl", "wget", "| /bin/bash", "|bash"} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("update wrapper must not fetch or pipe a script (%q): %q", forbidden, script)
		}
	}
}

func TestNewSystemUpdateCommandRejectsUnsafeScriptPath(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "link.sh")
	if err := os.Symlink("/etc/passwd", link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"relative/update.sh", filepath.Join(dir, "missing.sh"), dir + "/../x/update.sh", link, dir} {
		if _, err := newSystemUpdateCommand("0.6.0-beta.8", path); err == nil {
			t.Fatalf("unsafe update script path was accepted: %q", path)
		}
	}
}

func TestUpdateSystemVersionRefusesUnverifiedRelease(t *testing.T) {
	logger.LogInitConsoleOnly()
	original := fetchVerifiedUpdateScript
	t.Cleanup(func() { fetchVerifiedUpdateScript = original })
	fetchVerifiedUpdateScript = func(context.Context, string, string, string) (string, error) {
		return "", ErrReleaseNotSigned
	}
	err := (&systemService{}).UpdateSystemVersion("0.6.0-beta.8")
	if !errors.Is(err, ErrReleaseNotSigned) {
		t.Fatalf("an unverified release must not be scheduled, got %v", err)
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
