package route

import (
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS/pkg/fileaccess"
)

// isolateTokenState gives the test its own token revocation file.
func isolateTokenState(t *testing.T) {
	t.Helper()
	t.Setenv(platform.EnvDataDir, t.TempDir())
}

// useRouteDataRoot makes root the only data folder for the test.
func useRouteDataRoot(t *testing.T, root string) {
	t.Helper()
	old := fileaccess.Roots
	fileaccess.Roots = func() []string { return []string{root} }
	t.Cleanup(func() { fileaccess.Roots = old })
}
