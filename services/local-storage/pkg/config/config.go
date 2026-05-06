package config

import "os"

const (
	RuntimePath = "/run/6dainas"
	ConfigPath  = "/etc/6dainas"
	DataPath    = "/var/lib/6dainas"
	LogPath     = "/var/log/6dainas"
)

// GetRuntimePath returns the runtime path, allowing override via environment.
func GetRuntimePath() string {
	if p := os.Getenv("RUNTIME_PATH"); p != "" {
		return p
	}
	return RuntimePath
}
