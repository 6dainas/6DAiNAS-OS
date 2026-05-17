package platform

import (
	"strings"
	"testing"
)

// TestDefaultsAre6DAiNASOSPaths — defaults resolve to /etc/6dainas-os,
// /var/lib/6dainas-os, etc. as of v0.6.0. In-place upgrades from v0.5.x
// migrate the legacy /etc/casaos, /var/lib/casaos, etc. dirs via
// installer/6dainas-migrate-paths.sh. See docs/Refactor-Planning.md.
func TestDefaultsAre6DAiNASOSPaths(t *testing.T) {
	// Clear env to be sure no override leaks in.
	t.Setenv(EnvConfigDir, "")
	t.Setenv(EnvDataDir, "")
	t.Setenv(EnvRuntimeDir, "")
	t.Setenv(EnvLogDir, "")
	t.Setenv(EnvShareDir, "")

	cases := []struct {
		name string
		got  string
		want string
	}{
		{"ConfigDir", ConfigDir(), "/etc/6dainas-os"},
		{"DataDir", DataDir(), "/var/lib/6dainas-os"},
		{"RuntimeDir", RuntimeDir(), "/var/run/6dainas-os"},
		{"LogDir", LogDir(), "/var/log/6dainas-os"},
		{"ShareDir", ShareDir(), "/usr/share/6dainas-os"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s() = %q, want %q", c.name, c.got, c.want)
		}
	}
}

func TestEnvOverridesTakeEffect(t *testing.T) {
	t.Setenv(EnvConfigDir, "/srv/cfg")
	t.Setenv(EnvDataDir, "/srv/data")
	t.Setenv(EnvRuntimeDir, "/srv/run")
	t.Setenv(EnvLogDir, "/srv/log")
	t.Setenv(EnvShareDir, "/srv/share")

	if got := ConfigDir(); got != "/srv/cfg" {
		t.Errorf("ConfigDir() = %q, want /srv/cfg", got)
	}
	if got := DataDir(); got != "/srv/data" {
		t.Errorf("DataDir() = %q, want /srv/data", got)
	}
	if got := RuntimeDir(); got != "/srv/run" {
		t.Errorf("RuntimeDir() = %q, want /srv/run", got)
	}
	if got := LogDir(); got != "/srv/log" {
		t.Errorf("LogDir() = %q, want /srv/log", got)
	}
	if got := ShareDir(); got != "/srv/share" {
		t.Errorf("ShareDir() = %q, want /srv/share", got)
	}
}

func TestDataSubRootsTrackDataDirOverride(t *testing.T) {
	t.Setenv(EnvDataDir, "/srv/data")
	subRoots := map[string]string{
		"DBDir":         DBDir(),
		"AppsDir":       AppsDir(),
		"AppDataDir":    AppDataDir(),
		"AppStoreDir":   AppStoreDir(),
		"WWWDir":        WWWDir(),
		"BackupDir":     BackupDir(),
		"SnapshotDir":   SnapshotDir(),
		"MonitoringDir": MonitoringDir(),
		"PluginsDir":    PluginsDir(),
		"ModelsDir":     ModelsDir(),
		"AIDir":         AIDir(),
	}
	for name, got := range subRoots {
		if !strings.HasPrefix(got, "/srv/data/") {
			t.Errorf("%s() = %q, want prefix /srv/data/", name, got)
		}
	}
}

func TestShareSubRootsTrackShareDirOverride(t *testing.T) {
	t.Setenv(EnvShareDir, "/srv/share")
	if got := ShellDir(); got != "/srv/share/shell" {
		t.Errorf("ShellDir() = %q, want /srv/share/shell", got)
	}
}

func TestServiceFileHelpers(t *testing.T) {
	t.Setenv(EnvConfigDir, "")
	t.Setenv(EnvLogDir, "")
	t.Setenv(EnvRuntimeDir, "")

	if got := ServiceURLFile("gateway"); got != "/var/run/6dainas-os/gateway.url" {
		t.Errorf("ServiceURLFile(gateway) = %q", got)
	}
	if got := ServicePIDFile("gateway"); got != "/var/run/6dainas-os/gateway.pid" {
		t.Errorf("ServicePIDFile(gateway) = %q", got)
	}
	if got := ServiceLogFile("core-api"); got != "/var/log/6dainas-os/core-api.log" {
		t.Errorf("ServiceLogFile(core-api) = %q", got)
	}
	if got := ServiceConfFile("message-bus"); got != "/etc/6dainas-os/message-bus.conf" {
		t.Errorf("ServiceConfFile(message-bus) = %q", got)
	}
}

func TestEmptyEnvFallsBackToDefault(t *testing.T) {
	// Explicit empty string should NOT override — must fall back to default.
	t.Setenv(EnvConfigDir, "")
	if got := ConfigDir(); got != "/etc/6dainas-os" {
		t.Errorf("with empty env, ConfigDir() = %q, want /etc/6dainas-os", got)
	}
}
