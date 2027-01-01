package sqlite

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-UserService/model"
	model2 "github.com/IceWhaleTech/CasaOS-UserService/service/model"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func liveModels() []interface{} {
	return []interface{}{&model2.UserDBModel{}, &model.EventModel{}, &model2.Invitation{}}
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
	db := openTestDb(t, t.TempDir())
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
	old, err := gorm.Open(sqlite.Open(filepath.Join(dir, "user.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := old.AutoMigrate(liveModels()...); err != nil {
		t.Fatal(err)
	}
	if err := old.Exec("INSERT INTO o_users (username, password, role) VALUES ('admin', 'hash', 'admin')").Error; err != nil {
		t.Fatal(err)
	}
	before := schemaOf(t, old)
	if c, err := old.DB(); err == nil {
		_ = c.Close()
	}

	db := openTestDb(t, dir)
	if after := schemaOf(t, db); !reflect.DeepEqual(before, after) {
		t.Errorf("the schema changed.\nbefore: %q\nafter:  %q", before, after)
	}
	var rows int64
	if err := db.Raw("SELECT COUNT(*) FROM o_users").Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Errorf("o_users has %d rows, want the 1 from before", rows)
	}
}

// The first account of an installed system was an admin; it becomes the
// owner (#122).
func TestMigrationMakesTheFirstAdminTheOwner(t *testing.T) {
	dir := t.TempDir()
	old, err := gorm.Open(sqlite.Open(filepath.Join(dir, "user.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	c, err := old.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := platform.MigrateSQLite(context.Background(), c, "", migrations[:1]); err != nil {
		t.Fatal(err)
	}
	if err := old.Exec("INSERT INTO o_users (id, username, password, role) VALUES (1, 'priya', 'hash', 'admin'), (2, 'bob', 'hash2', 'admin')").Error; err != nil {
		t.Fatal(err)
	}
	_ = c.Close()

	db := openTestDb(t, dir)
	var users []model2.UserDBModel
	if err := db.Order("id").Find(&users).Error; err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 || users[0].Role != "owner" || users[1].Role != "admin" {
		t.Fatalf("accounts after the migration: %+v", users)
	}
	for _, u := range users {
		if u.Status != model2.StatusActive || u.Password == "" {
			t.Errorf("account after the migration: %+v", u)
		}
	}
}
