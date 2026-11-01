package common

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
)

func TestWriteConfigAtomicRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(platform.EnvConfigDir, dir)
	path := filepath.Join(dir, GatewayName+"."+GatewayConfigType)
	sample := "[common]\nruntimepath=/var/run/6dainas-os\n\n[gateway]\nport=\n"
	if err := os.WriteFile(path, []byte(sample), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}

	config, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if config.ConfigFileUsed() != path {
		t.Fatalf("loaded %q, want %q", config.ConfigFileUsed(), path)
	}

	config.Set(ConfigKeyGatewayPort, "8080")
	if err := WriteConfigAtomic(config); err != nil {
		t.Fatal(err)
	}

	reloaded, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.GetString(ConfigKeyGatewayPort); got != "8080" {
		t.Fatalf("port after reload = %q, want 8080", got)
	}
	if got := reloaded.GetString(ConfigKeyRuntimePath); got != "/var/run/6dainas-os" {
		t.Fatalf("runtime path after reload = %q", got)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %v, want the existing 0640", fi.Mode().Perm())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("unexpected files left in the config dir: %v", entries)
	}
}
