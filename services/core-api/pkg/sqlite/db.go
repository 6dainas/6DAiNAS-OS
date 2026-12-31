/*
 * @Author: LinkLeong link@icewhale.com
 * @Date: 2022-05-13 18:15:46
 * @LastEditors: LinkLeong
 * @LastEditTime: 2022-08-31 13:39:24
 * @FilePath: /CasaOS/pkg/sqlite/db.go
 * @Description:
 * @Website: https://www.casaos.io
 * Copyright (c) 2022 by icewhale, All Rights Reserved.
 */
package sqlite

import (
	"fmt"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	model2 "github.com/IceWhaleTech/CasaOS/service/model"
	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var gdb *gorm.DB

// connectionPragmas run on every new connection (#53): wait up to 5s for a
// lock instead of failing at once with SQLITE_BUSY, and use the write-ahead
// log so readers do not block the writer. busy_timeout comes first because
// switching to WAL needs a lock.
const connectionPragmas = "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

// legacyTables were created by CasaOS releases before v0.3.3/v0.3.4 (2022)
// for features that have since been removed; no code in this repository
// reads, writes or recreates them. Dropping them is idempotent (IF EXISTS),
// so it is safe to do at every start.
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

// GetDb opens <dbPath>/casaOS.db and brings its schema up to date. A schema
// that cannot be migrated is an error: the service must not run against it.
func GetDb(dbPath string) (*gorm.DB, error) {
	if gdb != nil {
		return gdb, nil
	}
	// Refer https://github.com/go-sql-driver/mysql#dsn-data-source-name
	// dsn := fmt.Sprintf("%v:%v@tcp(%v:%v)/%v?charset=utf8mb4&parseTime=True&loc=Local", m.User, m.PWD, m.IP, m.Port, m.DBName)
	// db, err := gorm.Open(mysql2.Open(dsn), &gorm.Config{})
	if err := platform.EnsureStateDir(dbPath); err != nil {
		return nil, fmt.Errorf("prepare the casaOS database directory: %w", err)
	}
	db, err := gorm.Open(sqlite.Open(dbPath+"/casaOS.db"+connectionPragmas), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("open casaOS database: %w", err)
	}

	c, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("open casaOS database: %w", err)
	}
	c.SetMaxIdleConns(10)
	c.SetMaxOpenConns(1)
	c.SetConnMaxIdleTime(time.Second * 1000)

	if err := db.AutoMigrate(&model2.AppNotify{}, model2.SharesDBModel{}, model2.ConnectionsDBModel{}, model2.PeerDriveDBModel{}); err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("migrate casaOS database: %w", err)
	}

	// Leftover tables hold nothing the service uses, so failing to drop one
	// is logged and startup goes on.
	for _, table := range legacyTables {
		if err := db.Exec("DROP TABLE IF EXISTS " + table).Error; err != nil {
			logger.Error("failed to drop legacy table", zap.String("table", table), zap.Error(err))
		}
	}

	gdb = db
	return db, nil
}
