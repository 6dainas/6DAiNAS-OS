package v1

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS/model"
)

// The UI reads the update log and the device info file, which live outside
// the data folders. Only those two files are readable, and only when they
// are real files, not symlinks put in their place.
func TestOnlyTheKnownSystemFilesAreReadableOutsideTheDataFolders(t *testing.T) {
	f := newConfineFixture(t)
	logDir, dataDir := t.TempDir(), t.TempDir()
	t.Setenv(platform.EnvLogDir, logDir)
	t.Setenv(platform.EnvDataDir, dataDir)
	upgradeLog := filepath.Join(logDir, "upgrade.log")
	if err := os.WriteFile(upgradeLog, []byte("upgraded to 0.6"), 0o644); err != nil {
		t.Fatal(err)
	}
	baseinfo := filepath.Join(dataDir, "baseinfo.conf")
	if err := os.Symlink(f.secret, baseinfo); err != nil {
		t.Fatal(err)
	}

	if rec := serveFileAPI(t, GetFilerContent, "GET", "/v1/file/content?path="+q(upgradeLog), nil); rec.Code != http.StatusOK {
		t.Fatalf("upgrade.log: status %d", rec.Code)
	}
	if rec := serveFileAPI(t, GetFilerContent, "GET", "/v1/file/content?path="+q(baseinfo), nil); rec.Code != http.StatusForbidden {
		t.Fatalf("symlinked baseinfo.conf: status %d, want 403", rec.Code)
	}
	if rec := serveFileAPI(t, GetFilerContent, "GET", "/v1/file/content?path="+q(filepath.Join(logDir, "core-api.log")), nil); rec.Code != http.StatusForbidden {
		t.Fatalf("other log file: status %d, want 403", rec.Code)
	}
}

// Listing "/" only shows the way to the data folders.
func TestEntriesTowardsRoots(t *testing.T) {
	f := newConfineFixture(t)
	parent := filepath.Dir(f.root)
	entries := []model.Path{
		{Name: filepath.Base(f.root), Path: f.root, IsDir: true},
		{Name: filepath.Base(f.outside), Path: f.outside, IsDir: true},
		{Name: "etc", Path: "/etc", IsDir: true},
	}
	kept := entriesTowardsRoots(entries)
	if len(kept) != 1 || kept[0].Path != f.root {
		t.Fatalf("kept %v under %s", kept, parent)
	}
}
