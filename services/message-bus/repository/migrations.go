package repository

import (
	"database/sql"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-MessageBus/repository/schemav1"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// migrations is the history of the persistent message-bus.db (#53). To change the schema, change the
// model and append a migration here. Never edit, renumber or remove one that
// has been released: databases in the field have already recorded it.
var migrations = []platform.Migration{
	{Version: 1, Name: "baseline", Up: baseline},
}

// baseline creates the tables of a new database. Databases from releases
// before versioned migrations have no recorded version, so it also runs on
// them, and adds the columns the older ones lack.
func baseline(tx *sql.Tx) error {
	db, err := gormTx(tx)
	if err != nil {
		return err
	}
	return db.AutoMigrate(&schemav1.Card{}, &schemav1.Settings{})
}

// gormTx returns a gorm handle that works inside tx.
func gormTx(tx *sql.Tx) (*gorm.DB, error) {
	return gorm.Open(sqlite.Dialector{Conn: tx}, &gorm.Config{})
}
