package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS/pkg/config"
	"github.com/IceWhaleTech/CasaOS/securitytelemetry"
)

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "FAIL: "+format+"\n", args...)
	os.Exit(1)
}

func requirePrivateRegularFile(path string, expectedSize int64) {
	info, err := os.Lstat(path)
	if err != nil {
		fail("inspect %s: %v", path, err)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		fail("%s is not a regular non-symlink file", path)
	}
	if info.Mode().Perm() != 0o600 {
		fail("%s mode = %04o, want 0600", path, info.Mode().Perm())
	}
	if expectedSize >= 0 && info.Size() != expectedSize {
		fail("%s size = %d, want %d", path, info.Size(), expectedSize)
	}
}

func exercise(root, name, configBody string, expectedRetention int) {
	caseRoot := filepath.Join(root, name)
	dataRoot := filepath.Join(caseRoot, "var", "lib", "6dainas-os")
	configRoot := filepath.Join(caseRoot, "etc", "6dainas-os")
	configPath := filepath.Join(configRoot, "casaos.conf")

	if err := os.MkdirAll(configRoot, 0o700); err != nil {
		fail("create config root: %v", err)
	}
	if err := os.WriteFile(configPath, []byte(configBody), 0o600); err != nil {
		fail("write %s config: %v", name, err)
	}
	if err := os.Setenv(platform.EnvDataDir, dataRoot); err != nil {
		fail("set data root: %v", err)
	}
	if err := os.Setenv(platform.EnvConfigDir, configRoot); err != nil {
		fail("set config root: %v", err)
	}

	// Reset the global exactly as a new core process initializes it, then map
	// the installed live config. A legacy upgrade intentionally has no
	// [security] section, so compiled defaults must survive MapTo.
	config.SecurityInfo = securitytelemetry.DefaultConfig()
	config.InitSetup(configPath, configBody)
	cfg := config.SecurityInfo
	if !cfg.Enabled {
		fail("%s config did not enable the security producer", name)
	}
	if cfg.RetentionHours != expectedRetention {
		fail("%s retention = %d, want %d", name, cfg.RetentionHours, expectedRetention)
	}
	expectedDB := filepath.Join(dataRoot, "db", "security.db")
	expectedKey := filepath.Join(dataRoot, "security", "telemetry.key")
	if cfg.DatabasePath != expectedDB || cfg.SecretPath != expectedKey {
		fail("%s paths do not follow the installed data root: db=%q key=%q", name, cfg.DatabasePath, cfg.SecretPath)
	}

	service, err := securitytelemetry.New(cfg)
	if err != nil {
		fail("%s first bootstrap: %v", name, err)
	}
	data, err := service.Query(context.Background(), securitytelemetry.Query{
		Window: "24h", Severity: "all", Sensor: "all", Limit: 250,
	})
	if err != nil {
		fail("%s query initialized producer: %v", name, err)
	}
	if data.Privacy.IPMode != "hashed" || data.Privacy.RetentionHours != expectedRetention {
		fail("%s privacy contract = %#v", name, data.Privacy)
	}
	if len(data.Sensors) != 3 {
		fail("%s sensor-health contract has %d sensors, want 3", name, len(data.Sensors))
	}
	if err := service.Close(); err != nil {
		fail("%s close first bootstrap: %v", name, err)
	}

	requirePrivateRegularFile(expectedKey, 32)
	requirePrivateRegularFile(expectedDB, -1)
	keyBefore, err := os.ReadFile(expectedKey)
	if err != nil {
		fail("%s read telemetry key: %v", name, err)
	}
	databaseHeader, err := os.ReadFile(expectedDB)
	if err != nil {
		fail("%s read security database: %v", name, err)
	}
	if !bytes.HasPrefix(databaseHeader, []byte("SQLite format 3\x00")) {
		fail("%s security database is not initialized SQLite", name)
	}
	for _, directory := range []string{filepath.Dir(expectedDB), filepath.Dir(expectedKey)} {
		info, err := os.Stat(directory)
		if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
			fail("%s private state directory %s is not mode 0700", name, directory)
		}
	}

	// Restarting/upgrading must reuse the HMAC key so source pseudonyms remain
	// stable, while opening the existing database remains idempotent.
	restarted, err := securitytelemetry.New(cfg)
	if err != nil {
		fail("%s restart bootstrap: %v", name, err)
	}
	if err := restarted.Close(); err != nil {
		fail("%s close restart: %v", name, err)
	}
	keyAfter, err := os.ReadFile(expectedKey)
	if err != nil {
		fail("%s reread telemetry key: %v", name, err)
	}
	if !bytes.Equal(keyBefore, keyAfter) {
		fail("%s restart replaced the telemetry HMAC key", name)
	}

	fmt.Printf("PASS: %s config bootstrapped private security.db/key and the attack-map producer contract\n", name)
}

func main() {
	if len(os.Args) != 2 {
		fail("usage: runtime-bootstrap <temporary-root>")
	}
	exercise(os.Args[1], "fresh", `[app]
DBPath = /var/lib/6dainas-os

[security]
Enabled = true
RetentionHours = 24
`, 24)
	exercise(os.Args[1], "legacy-upgrade", `[app]
DBPath = /var/lib/6dainas-os
`, 168)
}
