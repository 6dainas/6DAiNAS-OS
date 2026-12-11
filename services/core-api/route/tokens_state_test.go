package route

import (
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS/pkg/fileaccess"
)

// isolateTokenState gives the test its own token revocation and role
// files. The accounts the tests sign tokens for (1 and 42) are admins.
func isolateTokenState(t *testing.T) {
	t.Helper()
	t.Setenv(platform.EnvDataDir, t.TempDir())
	if err := platform.SetUserRoles(map[int]string{1: platform.RoleAdmin, 42: platform.RoleAdmin}); err != nil {
		t.Fatal(err)
	}
}

// useRouteDataRoot makes root the only data folder for the test.
func useRouteDataRoot(t *testing.T, root string) {
	t.Helper()
	old := fileaccess.Roots
	fileaccess.Roots = func() []string { return []string{root} }
	t.Cleanup(func() { fileaccess.Roots = old })
}
