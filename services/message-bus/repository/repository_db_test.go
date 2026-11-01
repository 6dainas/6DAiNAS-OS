package repository

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/IceWhaleTech/CasaOS-MessageBus/model"
)

// #34: on a fresh install neither <RuntimePath> nor <DBPath>/db exists yet.
// Opening the repository must create both instead of failing first boot.
func TestNewDatabaseRepositoryCreatesMissingDirectories(t *testing.T) {
	root := t.TempDir()
	runtimeDB := filepath.Join(root, "run", "6dainas-os", "message-bus.db")
	persistDB := filepath.Join(root, "lib", "6dainas-os", "db", "message-bus.db")

	repo, err := NewDatabaseRepository(runtimeDB, persistDB)
	if err != nil {
		t.Fatalf("first boot: %v", err)
	}
	defer repo.Close()

	if err := repo.UpsertSettings(model.Settings{Key: "first_boot", Value: "ok"}); err != nil {
		t.Fatalf("write to the persistent database: %v", err)
	}
	for _, p := range []string{runtimeDB, persistDB} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("database file %s not created: %v", p, err)
		}
	}
	fi, err := os.Stat(filepath.Dir(persistDB))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o002 != 0 {
		t.Errorf("database directory is world-writable: %v", fi.Mode().Perm())
	}
}
