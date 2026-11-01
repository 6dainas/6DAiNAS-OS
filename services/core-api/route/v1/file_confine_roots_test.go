package v1

import (
	"testing"

	"github.com/IceWhaleTech/CasaOS/pkg/fileaccess"
)

// useDataRoot makes root the only data folder for the test.
func useDataRoot(t *testing.T, root string) {
	t.Helper()
	old := fileaccess.Roots
	fileaccess.Roots = func() []string { return []string{root} }
	t.Cleanup(func() { fileaccess.Roots = old })
}
