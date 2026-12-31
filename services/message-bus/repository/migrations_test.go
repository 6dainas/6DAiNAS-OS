package repository

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/IceWhaleTech/CasaOS-MessageBus/model"
	"github.com/IceWhaleTech/CasaOS-MessageBus/pkg/ysk"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func liveModels() []interface{} {
	return []interface{}{&ysk.YSKCard{}, &model.Settings{}}
}

func schemaOf(t *testing.T, db *gorm.DB) []string {
	t.Helper()
	var ddl []string
	if err := db.Raw("SELECT sql FROM sqlite_master WHERE sql IS NOT NULL AND name <> 'schema_migrations' ORDER BY type, name").Scan(&ddl).Error; err != nil {
		t.Fatal(err)
	}
	return ddl
}

// A model changed without a migration would work in tests that create their
// own tables, and fail on every installed system. AutoMigrate finding
// something to do after the migrations ran means one is missing (#53).
func TestMigrationsMatchTheModels(t *testing.T) {
	db := openPersistDB(t, t.TempDir())
	before := schemaOf(t, db)
	if err := db.AutoMigrate(liveModels()...); err != nil {
		t.Fatal(err)
	}
	if after := schemaOf(t, db); !reflect.DeepEqual(before, after) {
		t.Errorf("the models differ from what migrations.go creates; add a migration.\nmigrations: %q\nmodels:     %q", before, after)
	}
}

// A database from a release that ran AutoMigrate and recorded no version is
// adopted as it is: same tables, same rows.
func TestMigrationsAdoptAnUnversionedDatabase(t *testing.T) {
	dir := t.TempDir()
	old, err := gorm.Open(sqlite.Open(filepath.Join(dir, "message-bus.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := old.AutoMigrate(liveModels()...); err != nil {
		t.Fatal(err)
	}
	if err := old.Exec("INSERT INTO settings (key, value) VALUES ('a', 'b')").Error; err != nil {
		t.Fatal(err)
	}
	before := schemaOf(t, old)
	if c, err := old.DB(); err == nil {
		_ = c.Close()
	}

	db := openPersistDB(t, dir)
	if after := schemaOf(t, db); !reflect.DeepEqual(before, after) {
		t.Errorf("the schema changed.\nbefore: %q\nafter:  %q", before, after)
	}
	var rows int64
	if err := db.Raw("SELECT COUNT(*) FROM settings").Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Errorf("settings has %d rows, want the 1 from before", rows)
	}
}

func openPersistDB(t *testing.T, dir string) *gorm.DB {
	t.Helper()
	repo, err := NewDatabaseRepository(filepath.Join(t.TempDir(), "runtime.db"), filepath.Join(dir, "message-bus.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(repo.Close)
	return repo.(*DatabaseRepository).persistDB
}
