package service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
)

// App secrets (#15).
//
// A compose file can ask for a credential with ${AppSecret_<name>} instead
// of shipping a literal one. Every NAS derives its own value: an HMAC of the
// app and variable name under a random key created once per installation
// (AppSecretKeyFile). The value is the same each time the same app asks for
// the same name, so it survives reinstalls next to kept app data, and it
// differs between NASes, so no catalog value is a known password anywhere.
//
// Formats:
//
//	${AppSecret_<name>}       40 characters: letters, digits and one "-"
//	                          (upper, lower and digit guaranteed), safe in
//	                          URLs, YAML and shell words
//	${AppSecretHex32_<name>}  32 hex digits (16 bytes), e.g. an AES IV
//	${AppSecretHex64_<name>}  64 hex digits (32 bytes), e.g. an AES-256 key
var appSecretVariable = regexp.MustCompile(`^AppSecret(Hex32|Hex64)?_[A-Za-z0-9_]{1,64}$`)

// appSecretReference finds the variables a compose file uses.
var appSecretReference = regexp.MustCompile(`\$\{?(AppSecret(?:Hex32|Hex64)?_[A-Za-z0-9_]{1,64})\}?`)

var (
	appSecretKeyMu  sync.Mutex
	appSecretKeyVal []byte
	// AppSecretKeyFile holds the per-installation key (hex, mode 0600).
	AppSecretKeyFile = filepath.Join(platform.DataDir(), "app-secrets.key")
)

// IsAppSecretVariable reports whether key names an app secret.
func IsAppSecretVariable(key string) bool {
	return appSecretVariable.MatchString(key)
}

func appSecretKey() ([]byte, error) {
	appSecretKeyMu.Lock()
	defer appSecretKeyMu.Unlock()
	if appSecretKeyVal != nil {
		return appSecretKeyVal, nil
	}

	if data, err := os.ReadFile(AppSecretKeyFile); err == nil {
		key, decodeErr := hex.DecodeString(strings.TrimSpace(string(data)))
		if decodeErr != nil || len(key) != 32 {
			return nil, fmt.Errorf("app secret key %s is corrupt; refusing to derive app secrets", AppSecretKeyFile)
		}
		appSecretKeyVal = key
		return key, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(AppSecretKeyFile), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(AppSecretKeyFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	if _, err := f.WriteString(hex.EncodeToString(key) + "\n"); err != nil {
		f.Close()
		os.Remove(AppSecretKeyFile)
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	appSecretKeyVal = key
	return key, nil
}

// AppSecretValue returns the value of app secret variable for app appName.
func AppSecretValue(appName, variable string) (string, error) {
	if !IsAppSecretVariable(variable) {
		return "", fmt.Errorf("%q is not an app secret variable", variable)
	}
	if appName == "" {
		return "", errors.New("app secrets need the app name")
	}
	key, err := appSecretKey()
	if err != nil {
		return "", err
	}

	derive := func(counter int) []byte {
		mac := hmac.New(sha256.New, key)
		fmt.Fprintf(mac, "6dainas-app-secret-v1\x00%s\x00%s\x00%d", appName, variable, counter)
		return mac.Sum(nil)
	}

	switch {
	case strings.HasPrefix(variable, "AppSecretHex32_"):
		return hex.EncodeToString(derive(0))[:32], nil
	case strings.HasPrefix(variable, "AppSecretHex64_"):
		return hex.EncodeToString(derive(0)), nil
	}

	for counter := 0; ; counter++ {
		s := base62(derive(counter))
		value := s[:20] + "-" + s[20:39]
		if strings.ContainsAny(value, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") &&
			strings.ContainsAny(value, "abcdefghijklmnopqrstuvwxyz") &&
			strings.ContainsAny(value, "0123456789") {
			return value, nil
		}
	}
}

const base62Digits = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// base62 encodes 32 bytes as 43 base62 digits (zero padded).
func base62(b []byte) string {
	n := new(big.Int).SetBytes(b)
	base := big.NewInt(62)
	mod := new(big.Int)
	out := make([]byte, 0, 43)
	for n.Sign() > 0 {
		n.DivMod(n, base, mod)
		out = append(out, base62Digits[mod.Int64()])
	}
	for len(out) < 43 {
		out = append(out, '0')
	}
	return string(out)
}

// appSecretEnvironment returns "NAME=value" entries for every app secret
// variable used in composeYAML.
func appSecretEnvironment(appName string, composeYAML []byte) ([]string, error) {
	seen := map[string]bool{}
	env := []string{}
	for _, match := range appSecretReference.FindAllSubmatch(composeYAML, -1) {
		variable := string(match[1])
		if seen[variable] {
			continue
		}
		seen[variable] = true
		value, err := AppSecretValue(appName, variable)
		if err != nil {
			return nil, err
		}
		env = append(env, variable+"="+value)
	}
	return env, nil
}
