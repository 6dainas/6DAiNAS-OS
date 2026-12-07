package service

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func withRunning(t *testing.T, state map[string]error, up map[string]bool) {
	t.Helper()
	orig := isServiceRunning
	isServiceRunning = func(name string) (bool, error) {
		if err, ok := state[name]; ok {
			return false, err
		}
		return up[name], nil
	}
	t.Cleanup(func() { isServiceRunning = orig })
}

func TestServicesListsEveryCoreUnit(t *testing.T) {
	up := map[string]bool{}
	for _, name := range CoreServiceUnits {
		up[name] = true
	}
	withRunning(t, nil, up)

	result, err := NewHealthService().Services()
	assert.NoError(t, err)
	assert.ElementsMatch(t, CoreServiceUnits, *result[true])
	assert.Empty(t, *result[false])
	assert.Len(t, CoreServiceUnits, 6)
}

func TestServicesReportsStoppedAndUnknownUnits(t *testing.T) {
	up := map[string]bool{}
	for _, name := range CoreServiceUnits {
		up[name] = true
	}
	up["6dainas-gateway.service"] = false
	withRunning(t, map[string]error{"6dainas-message-bus.service": errors.New("dbus: no such unit")}, up)

	result, err := NewHealthService().Services()
	assert.NoError(t, err)
	assert.ElementsMatch(t, []string{"6dainas-gateway.service", "6dainas-message-bus.service"}, *result[false])
	assert.Len(t, *result[true], 4)
}

// Every listed unit must be a unit file the release ships, so a rename
// cannot silently empty the health list again (#55).
func TestCoreServiceUnitsMatchShippedUnitFiles(t *testing.T) {
	for _, name := range CoreServiceUnits {
		matches, err := filepath.Glob(filepath.Join("..", "..", "*", "build", "sysroot", "usr", "lib", "systemd", "system", name))
		assert.NoError(t, err)
		assert.Len(t, matches, 1, "no shipped unit file for %s", name)
	}
}
