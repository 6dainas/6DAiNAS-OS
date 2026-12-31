package sqlite

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/IceWhaleTech/CasaOS-LocalStorage/service/model"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func liveModels() []interface{} {
	return []interface{}{&model.Merge{}, &model.Volume{}}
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
	db := openTestDB(t, t.TempDir())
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
	old, err := gorm.Open(sqlite.Open(filepath.Join(dir, "local-storage.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := old.AutoMigrate(liveModels()...); err != nil {
		t.Fatal(err)
	}
	if err := old.Exec("INSERT INTO o_disk (uuid, mount_point) VALUES ('abcd', '/DATA')").Error; err != nil {
		t.Fatal(err)
	}
	before := schemaOf(t, old)
	if c, err := old.DB(); err == nil {
		_ = c.Close()
	}

	db := openTestDB(t, dir)
	if after := schemaOf(t, db); !reflect.DeepEqual(before, after) {
		t.Errorf("the schema changed.\nbefore: %q\nafter:  %q", before, after)
	}
	var rows int64
	if err := db.Raw("SELECT COUNT(*) FROM o_disk").Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Errorf("o_disk has %d rows, want the 1 from before", rows)
	}
}

func openTestDB(t *testing.T, dir string) *gorm.DB {
	t.Helper()
	db := GetDBByFile(filepath.Join(dir, "local-storage.db"))
	t.Cleanup(func() {
		if c, err := db.DB(); err == nil {
			_ = c.Close()
		}
	})
	return db
}
