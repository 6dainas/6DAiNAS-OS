package platform

import (
	"strings"
	"testing"
)

// TestDefaultsAreLegacyCasaOSPaths — defaults intentionally point at the
// pre-rebrand path layout so this package can be introduced with zero
// behavior change. The rename flips defaults in a future release alongside
// a migration script. See docs/Refactor-Planning.md.
func TestDefaultsAreLegacyCasaOSPaths(t *testing.T) {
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
		{"ConfigDir", ConfigDir(), "/etc/casaos"},
		{"DataDir", DataDir(), "/var/lib/casaos"},
		{"RuntimeDir", RuntimeDir(), "/var/run/casaos"},
		{"LogDir", LogDir(), "/var/log/casaos"},
		{"ShareDir", ShareDir(), "/usr/share/casaos"},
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

	if got := ServiceURLFile("gateway"); got != "/var/run/casaos/gateway.url" {
		t.Errorf("ServiceURLFile(gateway) = %q", got)
	}
	if got := ServicePIDFile("gateway"); got != "/var/run/casaos/gateway.pid" {
		t.Errorf("ServicePIDFile(gateway) = %q", got)
	}
	if got := ServiceLogFile("core-api"); got != "/var/log/casaos/core-api.log" {
		t.Errorf("ServiceLogFile(core-api) = %q", got)
	}
	if got := ServiceConfFile("message-bus"); got != "/etc/casaos/message-bus.conf" {
		t.Errorf("ServiceConfFile(message-bus) = %q", got)
	}
}

func TestEmptyEnvFallsBackToDefault(t *testing.T) {
	// Explicit empty string should NOT override — must fall back to default.
	t.Setenv(EnvConfigDir, "")
	if got := ConfigDir(); got != "/etc/casaos" {
		t.Errorf("with empty env, ConfigDir() = %q, want /etc/casaos", got)
	}
}
