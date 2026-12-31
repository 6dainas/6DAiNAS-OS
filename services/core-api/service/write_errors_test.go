package service

import (
	"path/filepath"
	"strings"
	"testing"

	model2 "github.com/IceWhaleTech/CasaOS/service/model"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func openWriteTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "casaOS.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model2.AppNotify{}, model2.SharesDBModel{}, model2.ConnectionsDBModel{}, model2.PeerDriveDBModel{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if c, err := db.DB(); err == nil {
			_ = c.Close()
		}
	})
	return db
}

// failWrites makes matching writes to table fail inside SQLite, the way a
// full disk or a locked database would, while reads keep working.
func failWrites(t *testing.T, db *gorm.DB, table, event string) {
	t.Helper()
	stmt := "CREATE TRIGGER fail_" + table + "_" + strings.ReplaceAll(event, " ", "_") + " BEFORE " + event + " ON " + table + " BEGIN SELECT RAISE(ABORT, 'simulated write failure'); END"
	if err := db.Exec(stmt).Error; err != nil {
		t.Fatal(err)
	}
}

// Writes used to drop their errors, so callers reported success for
// changes that never reached the database (#53).
func TestConnectionWritesReturnTheirErrors(t *testing.T) {
	db := openWriteTestDB(t)
	s := NewConnectionsService(db)

	connection := model2.ConnectionsDBModel{Username: "bob", Host: "192.168.1.5", Port: "445"}
	if err := s.CreateConnection(&connection); err != nil {
		t.Fatalf("create: %v", err)
	}

	failWrites(t, db, "o_connections", "DELETE")
	if err := s.DeleteConnection("1"); err == nil {
		t.Error("a failed delete reported success")
	}
	failWrites(t, db, "o_connections", "INSERT")
	if err := s.CreateConnection(&model2.ConnectionsDBModel{Username: "eve", Host: "192.168.1.6"}); err == nil {
		t.Error("a failed insert reported success")
	}
}

func TestShareDeleteReturnsItsError(t *testing.T) {
	db := openWriteTestDB(t)
	if err := db.Create(&model2.SharesDBModel{Path: "/DATA/Media", Name: "Media"}).Error; err != nil {
		t.Fatal(err)
	}
	failWrites(t, db, "o_shares", "DELETE")

	if err := NewSharesService(db).DeleteShare("1"); err == nil {
		t.Fatal("a failed share delete reported success")
	}
	var count int64
	db.Model(&model2.SharesDBModel{}).Count(&count)
	if count != 1 {
		t.Errorf("%d shares left, want 1", count)
	}
}

func TestNotifyWritesReturnTheirErrors(t *testing.T) {
	db := openWriteTestDB(t)
	n := NewNotifyService(db)
	if err := n.AddLog(model2.AppNotify{CustomId: "a", Name: "test"}); err != nil {
		t.Fatalf("add: %v", err)
	}
	failWrites(t, db, "o_notify", "UPDATE")
	if err := n.MarkRead("0", 1); err == nil {
		t.Error("a failed mark-read reported success")
	}
}

func TestPeerWritesReturnTheirErrors(t *testing.T) {
	db := openWriteTestDB(t)
	failWrites(t, db, "peer_drive_db_models", "INSERT")
	if err := NewPeerService(db).CreatePeer(&model2.PeerDriveDBModel{ID: "peer-1"}); err == nil {
		t.Error("a failed peer insert reported success")
	}
}

// Update notices had no id, so after the first one, ever, none was saved.
func TestAddLogOnceSavesOneNotificationPerID(t *testing.T) {
	db := openWriteTestDB(t)
	n := NewNotifyService(db)
	// Left by an older release.
	if err := n.AddLog(model2.AppNotify{Message: "old"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"system-update-1", "system-update-1", "system-update-2"} {
		if err := n.AddLogOnce(model2.AppNotify{CustomId: id}); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	var count int64
	db.Model(&model2.AppNotify{}).Count(&count)
	if count != 3 {
		t.Errorf("%d notifications, want the old one and one per version", count)
	}
	failWrites(t, db, "o_notify", "INSERT")
	if err := n.AddLogOnce(model2.AppNotify{CustomId: "system-update-3"}); err == nil {
		t.Error("a failed insert reported success")
	}
}
