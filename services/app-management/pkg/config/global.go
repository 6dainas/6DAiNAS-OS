package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
)

// The global settings are environment variables injected into every app, such
// as OPENAI_API_KEY. API handlers change them while app starts read them, and
// a concurrent map write would crash the service (#54), so the map is only
// reachable through the functions below.
var (
	globalMu sync.Mutex
	global   = map[string]string{}
)

// ErrInvalidGlobal means a key or value cannot be stored as a KEY=value line.
var ErrInvalidGlobal = errors.New("a global setting needs a name without = and no line breaks")

// InitGlobal loads the global settings from AppManagementGlobalEnvFilePath,
// which has one KEY=value per line.
func InitGlobal() {
	data, err := os.ReadFile(AppManagementGlobalEnvFilePath)
	if err != nil {
		// Most installations have no such file.
		if !errors.Is(err, fs.ErrNotExist) {
			log.Println("read global env file error:", err)
		}
		return
	}

	globalMu.Lock()
	defer globalMu.Unlock()
	for _, line := range strings.Split(string(data), "\n") {
		// Only the first = separates: values such as base64 keys contain it.
		key, value, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "=")
		if !ok || key == "" {
			continue
		}
		global[key] = value
	}
}

// GlobalSnapshot returns a copy of the global settings.
func GlobalSnapshot() map[string]string {
	globalMu.Lock()
	defer globalMu.Unlock()
	return maps.Clone(global)
}

// SetGlobal stores a global setting. If it cannot be saved, nothing changes.
func SetGlobal(key, value string) error {
	if key == "" || strings.ContainsAny(key, "=\r\n") || strings.ContainsAny(value, "\r\n") {
		return ErrInvalidGlobal
	}
	return updateGlobal(func(m map[string]string) { m[key] = value })
}

// DeleteGlobal removes a global setting. If that cannot be saved, nothing
// changes.
func DeleteGlobal(key string) error {
	return updateGlobal(func(m map[string]string) { delete(m, key) })
}

func updateGlobal(change func(map[string]string)) error {
	globalMu.Lock()
	defer globalMu.Unlock()

	next := maps.Clone(global)
	change(next)

	var buf bytes.Buffer
	for _, key := range slices.Sorted(maps.Keys(next)) {
		fmt.Fprintf(&buf, "%s=%s\n", key, next[key])
	}
	// The global env can hold API keys: create it readable by root only.
	if err := platform.WriteFileAtomic(AppManagementGlobalEnvFilePath, buf.Bytes(), 0o600); err != nil {
		return fmt.Errorf("save global settings: %w", err)
	}
	global = next
	return nil
}
