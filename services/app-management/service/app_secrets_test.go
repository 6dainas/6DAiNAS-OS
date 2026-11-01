package service

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"gotest.tools/v3/assert"
)

// useAppSecretKey points the app-secret key at a fresh file for one test.
func useAppSecretKey(t *testing.T) string {
	t.Helper()
	oldFile := AppSecretKeyFile
	AppSecretKeyFile = filepath.Join(t.TempDir(), "app-secrets.key")
	appSecretKeyVal = nil
	t.Cleanup(func() {
		AppSecretKeyFile = oldFile
		appSecretKeyVal = nil
	})
	return AppSecretKeyFile
}

func TestAppSecretValues(t *testing.T) {
	keyFile := useAppSecretKey(t)

	v1, err := AppSecretValue("mariadb", "AppSecret_root")
	assert.NilError(t, err)
	assert.Assert(t, regexp.MustCompile(`^[A-Za-z0-9]{20}-[A-Za-z0-9]{19}$`).MatchString(v1), v1)
	assert.Assert(t, strings.ContainsAny(v1, "ABCDEFGHIJKLMNOPQRSTUVWXYZ"), v1)
	assert.Assert(t, strings.ContainsAny(v1, "abcdefghijklmnopqrstuvwxyz"), v1)
	assert.Assert(t, strings.ContainsAny(v1, "0123456789"), v1)
	assert.Assert(t, v1 != "casaos")

	// stable for the same app and name
	again, err := AppSecretValue("mariadb", "AppSecret_root")
	assert.NilError(t, err)
	assert.Equal(t, again, v1)

	// different per name and per app
	other, _ := AppSecretValue("mariadb", "AppSecret_user")
	assert.Assert(t, other != v1)
	otherApp, _ := AppSecretValue("postgresql", "AppSecret_root")
	assert.Assert(t, otherApp != v1)

	hex32, err := AppSecretValue("librechat", "AppSecretHex32_creds_iv")
	assert.NilError(t, err)
	assert.Assert(t, regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(hex32), hex32)
	hex64, err := AppSecretValue("librechat", "AppSecretHex64_creds_key")
	assert.NilError(t, err)
	assert.Assert(t, regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(hex64), hex64)

	// the key file is private and survives a restart (new process = no cache)
	info, err := os.Stat(keyFile)
	assert.NilError(t, err)
	assert.Equal(t, info.Mode().Perm(), os.FileMode(0o600))
	appSecretKeyVal = nil
	afterRestart, _ := AppSecretValue("mariadb", "AppSecret_root")
	assert.Equal(t, afterRestart, v1)

	// another NAS (another key) gets another value
	useAppSecretKey(t)
	elsewhere, _ := AppSecretValue("mariadb", "AppSecret_root")
	assert.Assert(t, elsewhere != v1)
}

func TestAppSecretRejectsBadInput(t *testing.T) {
	keyFile := useAppSecretKey(t)

	for _, bad := range []string{"DefaultPassword", "AppSecret_", "AppSecret_x y", "AppSecretHex8_x", "appsecret_x"} {
		_, err := AppSecretValue("app", bad)
		assert.Assert(t, err != nil, bad)
	}
	_, err := AppSecretValue("", "AppSecret_x")
	assert.Assert(t, err != nil)

	// a damaged key file is an error, never a silently different secret
	assert.NilError(t, os.WriteFile(keyFile, []byte("not-hex\n"), 0o600))
	appSecretKeyVal = nil
	_, err = AppSecretValue("app", "AppSecret_x")
	assert.ErrorContains(t, err, "corrupt")
}

const secretComposeYAML = `name: secretdemo
services:
  db:
    image: postgres:16
    environment:
      POSTGRES_USER: demo
      POSTGRES_PASSWORD: ${AppSecret_db}
  web:
    image: example/web:1
    environment:
      - DATABASE_URL=postgres://demo:${AppSecret_db}@db:5432/demo
      - SECRET_KEY_BASE=${AppSecret_key_base}
      - AES_KEY=${AppSecretHex64_aes}
x-casaos:
  main: web
  index: /?token=${AppSecret_db}
`

func TestInstallResolvesAppSecrets(t *testing.T) {
	logger.LogInitConsoleOnly()
	useAppSecretKey(t)

	db, _ := AppSecretValue("secretdemo", "AppSecret_db")
	keyBase, _ := AppSecretValue("secretdemo", "AppSecret_key_base")
	aes, _ := AppSecretValue("secretdemo", "AppSecretHex64_aes")

	// install path: interpolated when the YAML is parsed
	app, err := NewComposeAppFromYAML([]byte(secretComposeYAML), false, true)
	assert.NilError(t, err)
	assert.Equal(t, *app.App("db").Environment["POSTGRES_PASSWORD"], db)
	assert.Equal(t, *app.App("web").Environment["DATABASE_URL"], "postgres://demo:"+db+"@db:5432/demo")
	assert.Equal(t, *app.App("web").Environment["SECRET_KEY_BASE"], keyBase)
	assert.Equal(t, *app.App("web").Environment["AES_KEY"], aes)

	// catalog listing: not interpolated, the variable stays visible
	listed, err := NewComposeAppFromYAML([]byte(secretComposeYAML), true, true)
	assert.NilError(t, err)
	assert.Equal(t, *listed.App("db").Environment["POSTGRES_PASSWORD"], "${AppSecret_db}")
}

// Every app in the shipped catalog installs with all its generated
// credentials filled in (#15).
func TestCatalogAppSecretsResolveOnInstall(t *testing.T) {
	logger.LogInitConsoleOnly()
	useAppSecretKey(t)

	appsDir := filepath.Join("..", "..", "..", "data", "app-store-catalog", "Apps")
	entries, err := os.ReadDir(appsDir)
	assert.NilError(t, err)

	withSecrets := 0
	for _, e := range entries {
		raw, err := os.ReadFile(filepath.Join(appsDir, e.Name(), "docker-compose.yml"))
		if err != nil {
			continue
		}
		if !strings.Contains(string(raw), "AppSecret") {
			continue
		}
		withSecrets++
		app, err := NewComposeAppFromYAML(raw, false, true)
		assert.NilError(t, err, e.Name())
		out, err := GenerateYAMLFromComposeApp(*app)
		assert.NilError(t, err, e.Name())
		assert.Assert(t, !strings.Contains(string(out), "AppSecret"), "%s: unresolved app secret after install", e.Name())
		for _, svc := range app.Services {
			for key, value := range svc.Environment {
				if value != nil && strings.Contains(strings.ToUpper(key), "PASS") {
					assert.Assert(t, *value != "casaos", "%s: %s.%s = %q", e.Name(), svc.Name, key, *value)
				}
			}
		}
	}
	assert.Assert(t, withSecrets >= 30, "only %d catalog apps use app secrets", withSecrets)
}

func TestLoadResolvesAppSecretsLeftInTheFile(t *testing.T) {
	logger.LogInitConsoleOnly()
	useAppSecretKey(t)

	dir := t.TempDir()
	composeFile := filepath.Join(dir, "docker-compose.yml")
	assert.NilError(t, os.WriteFile(composeFile, []byte(secretComposeYAML), 0o600))

	app, err := LoadComposeAppFromConfigFile("secretdemo", composeFile)
	assert.NilError(t, err)
	db, _ := AppSecretValue("secretdemo", "AppSecret_db")
	assert.Equal(t, *app.App("db").Environment["POSTGRES_PASSWORD"], db)
	assert.Equal(t, *app.App("web").Environment["DATABASE_URL"], "postgres://demo:"+db+"@db:5432/demo")

	// a key that cannot be read stops the load instead of using ""
	assert.NilError(t, os.WriteFile(AppSecretKeyFile, []byte("broken"), 0o600))
	appSecretKeyVal = nil
	_, err = LoadComposeAppFromConfigFile("secretdemo", composeFile)
	assert.ErrorContains(t, err, "app secret")
}
