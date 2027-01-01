package sqlite

import (
	"database/sql"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/sqlite/schemav1"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/sqlite/schemav2"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// migrations is the history of user.db (#53). To change the schema, change the
// model and append a migration here. Never edit, renumber or remove one that
// has been released: databases in the field have already recorded it.
var migrations = []platform.Migration{
	{Version: 1, Name: "baseline", Up: baseline},
	{Version: 2, Name: "roles and invitations", Up: rolesAndInvitations},
}

// baseline creates the tables of a new database. Databases from releases
// before versioned migrations have no recorded version, so it also runs on
// them, and adds the columns the older ones lack.
func baseline(tx *sql.Tx) error {
	db, err := gormTx(tx)
	if err != nil {
		return err
	}
	return db.AutoMigrate(&schemav1.User{}, &schemav1.Event{})
}

// rolesAndInvitations makes the first account, an admin until now, the owner
// (#122).
func rolesAndInvitations(tx *sql.Tx) error {
	db, err := gormTx(tx)
	if err != nil {
		return err
	}
	if err := db.AutoMigrate(&schemav2.User{}, &schemav2.Invitation{}); err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE o_users SET role = 'owner' WHERE id = (SELECT MIN(id) FROM o_users WHERE role = 'admin')`)
	return err
}

// gormTx returns a gorm handle that works inside tx.
func gormTx(tx *sql.Tx) (*gorm.DB, error) {
	return gorm.Open(sqlite.Dialector{Conn: tx}, &gorm.Config{})
}
