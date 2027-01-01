package service

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/compose-spec/compose-go/v2/cli"
)

// composeAppCache keeps parsed compose apps until anything they were parsed
// from changes. It compares contents, not modification times, so an edit is
// never missed.
type composeAppCache struct {
	mu      sync.Mutex
	entries map[string]composeAppCacheEntry
}

type composeAppCacheEntry struct {
	fingerprint [sha256.Size]byte
	app         *ComposeApp
}

func (c *composeAppCache) load(appID, configFile string) (*ComposeApp, error) {
	// Taken before parsing: a change made meanwhile is seen on the next call.
	fingerprint, cacheable := composeFingerprint(appID, configFile)
	if !cacheable {
		return LoadComposeAppFromConfigFile(appID, configFile)
	}

	c.mu.Lock()
	entry, ok := c.entries[appID]
	c.mu.Unlock()
	if ok && entry.fingerprint == fingerprint {
		return entry.app, nil
	}

	app, err := LoadComposeAppFromConfigFile(appID, configFile)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]composeAppCacheEntry{}
	}
	c.entries[appID] = composeAppCacheEntry{fingerprint: fingerprint, app: app}
	return app, nil
}

// keepOnly forgets the apps that are no longer installed.
func (c *composeAppCache) keepOnly(apps map[string]*ComposeApp) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id := range c.entries {
		if _, ok := apps[id]; !ok {
			delete(c.entries, id)
		}
	}
}

// otherFileKey finds the compose keys whose files are read while parsing.
var otherFileKey = regexp.MustCompile(`\b(include|extends|env_file|label_file)["']?\s*:`)

// composeFingerprint covers everything LoadComposeAppFromConfigFile reads: the
// compose files and .env in the app's folder, and the variables it fills in.
// It reports false when the files may pull in others, which it cannot follow.
func composeFingerprint(appID, configFile string) ([sha256.Size]byte, bool) {
	var none [sha256.Size]byte
	hash := sha256.New()
	add := func(name string, content []byte) {
		fmt.Fprintf(hash, "%q %d\n", name, len(content))
		hash.Write(content)
	}

	add("id", []byte(appID))
	dir := filepath.Dir(configFile)
	foundDefault := false
	var secretSource []byte
	names := slices.Concat([]string{filepath.Base(configFile)}, cli.DefaultFileNames, cli.DefaultOverrideFileNames)
	for i, name := range names {
		content, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) && i > 0 {
			continue
		}
		if err != nil {
			return none, false
		}
		if otherFileKey.Match(content) {
			return none, false
		}
		if i == 0 {
			secretSource = content
		}
		foundDefault = foundDefault || slices.Contains(cli.DefaultFileNames, name)
		add(name, content)
	}
	// Otherwise compose-go looks for a file in the parent folders.
	if !foundDefault {
		return none, false
	}

	dotEnv, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return none, false
	}
	// COMPOSE_FILE and the like choose other files.
	if bytes.Contains(dotEnv, []byte("COMPOSE_")) {
		return none, false
	}
	add(".env", dotEnv)

	secrets, err := appSecretEnvironment(appID, secretSource)
	if err != nil {
		return none, false
	}
	env := slices.Concat(os.Environ(), secrets)
	for k, v := range baseInterpolationMap() {
		env = append(env, k+"="+v)
	}
	slices.Sort(env)
	for _, variable := range env {
		if strings.HasPrefix(variable, "COMPOSE_") {
			return none, false
		}
		add("env", []byte(variable))
	}

	return [sha256.Size]byte(hash.Sum(nil)), true
}
