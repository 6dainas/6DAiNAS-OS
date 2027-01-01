// Package metrics serves the state of the NAS in the Prometheus text format
// at /metrics (#198). It is off by default and has its own token, which can
// read the metrics and nothing else.
package metrics

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
)

// Settings is kept in a JSON file. It holds only a hash of the token: the
// token itself is shown once, when it is made.
type Settings struct {
	Enabled   bool   `json:"enabled"`
	TokenHash string `json:"token_sha256,omitempty"`
}

func (s Settings) accepts(token string) bool {
	return s.Enabled && s.TokenHash != "" && token != "" &&
		subtle.ConstantTimeCompare([]byte(hashToken(token)), []byte(s.TokenHash)) == 1
}

// Store reads and changes the settings.
type Store struct {
	path string
	mu   sync.Mutex
}

func NewStore(path string) *Store { return &Store{path: path} }

// DefaultPath is where the settings are kept on a NAS.
func DefaultPath() string { return filepath.Join(platform.DataDir(), "metrics.json") }

// Load returns the settings. Without a file, metrics are off.
func (s *Store) Load() (Settings, error) {
	var settings Settings
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return Settings{}, err
	}
	return settings, nil
}

// SetEnabled turns metrics on or off. Turning them on for the first time
// also makes a token and returns it.
func (s *Store) SetEnabled(enabled bool) (token string, err error) {
	return s.change(func(settings *Settings) bool {
		settings.Enabled = enabled
		return enabled && settings.TokenHash == ""
	})
}

// ReplaceToken makes a new token. The old one stops working at once.
func (s *Store) ReplaceToken() (token string, err error) {
	return s.change(func(*Settings) bool { return true })
}

// change applies edit, which reports whether a new token is needed.
func (s *Store) change(edit func(*Settings) bool) (token string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	settings, err := s.Load()
	if err != nil {
		return "", err
	}
	if edit(&settings) {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		token = hex.EncodeToString(buf)
		settings.TokenHash = hashToken(token)
	}
	data, err := json.Marshal(settings)
	if err != nil {
		return "", err
	}
	if err := platform.WriteFileAtomic(s.path, data, 0o600); err != nil {
		return "", err
	}
	return token, nil
}

// hashToken needs no salt or slow hash: the token is 256 random bits.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
