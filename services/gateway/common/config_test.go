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

// gateway.ini is a symlink into gateway.d, the one config directory the
// gateway may write when it runs as its own user (#24). Saving must replace
// the file behind the link and leave the link in place.
func TestWriteConfigAtomicFollowsTheSymlink(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(platform.EnvConfigDir, dir)
	real := filepath.Join(dir, "gateway.d", GatewayName+"."+GatewayConfigType)
	if err := os.Mkdir(filepath.Dir(real), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(real, []byte("[gateway]\nport=\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, GatewayName+"."+GatewayConfigType)
	if err := os.Symlink("gateway.d/"+GatewayName+"."+GatewayConfigType, link); err != nil {
		t.Fatal(err)
	}
	// The gateway may not write the config dir itself.
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	config, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	config.Set(ConfigKeyGatewayPort, "8081")
	if err := WriteConfigAtomic(config); err != nil {
		t.Fatal(err)
	}

	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("gateway.ini is no longer a symlink (%v)", err)
	}
	reloaded, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.GetString(ConfigKeyGatewayPort); got != "8081" {
		t.Fatalf("port after reload = %q, want 8081", got)
	}
}
