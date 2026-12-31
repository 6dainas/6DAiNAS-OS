package sqlite

import (
	"database/sql"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/pkg/sqlite/schemav1"
	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// migrations is the history of casaOS.db (#53). To change the schema, change the
// model and append a migration here. Never edit, renumber or remove one that
// has been released: databases in the field have already recorded it.
var migrations = []platform.Migration{
	{Version: 1, Name: "baseline", Up: baseline},
}

// legacyTables were created by CasaOS releases before v0.3.3/v0.3.4 (2022)
// for features that have since been removed; no code in this repository
// reads, writes or recreates them. The baseline migration drops them.
//
//   - o_application: removed with ApplicationModel in v0.3.3
//   - o_friend, o_person_download, o_person_down_record: removed with
//     FriendModel, PersonDownloadDBModel and PersonDownRecordDBModel in v0.3.4
var legacyTables = []string{
	"o_application",
	"o_friend",
	"o_person_download",
	"o_person_down_record",
}

// baseline creates the tables of a new database. Databases from releases
// before versioned migrations have no recorded version, so it also runs on
// them, and adds the columns the older ones lack.
func baseline(tx *sql.Tx) error {
	db, err := gormTx(tx)
	if err != nil {
		return err
	}
	if err := db.AutoMigrate(&schemav1.Notify{}, &schemav1.Share{}, &schemav1.Connection{}, &schemav1.PeerDrive{}); err != nil {
		return err
	}
	// Leftover tables hold nothing the service uses, so failing to drop one
	// is logged and startup goes on.
	for _, table := range legacyTables {
		if err := db.Exec("DROP TABLE IF EXISTS " + table).Error; err != nil {
			logger.Error("failed to drop legacy table", zap.String("table", table), zap.Error(err))
		}
	}
	return nil
}

// gormTx returns a gorm handle that works inside tx.
func gormTx(tx *sql.Tx) (*gorm.DB, error) {
	return gorm.Open(sqlite.Dialector{Conn: tx}, &gorm.Config{})
}
