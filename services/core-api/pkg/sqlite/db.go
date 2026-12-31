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
	"context"
	"fmt"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

var gdb *gorm.DB

// connectionPragmas run on every new connection (#53): wait up to 5s for a
// lock instead of failing at once with SQLITE_BUSY, and use the write-ahead
// log so readers do not block the writer. busy_timeout comes first because
// switching to WAL needs a lock.
const connectionPragmas = "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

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
	path := dbPath + "/casaOS.db"
	db, err := gorm.Open(sqlite.Open(path+connectionPragmas), &gorm.Config{})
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

	if err := platform.MigrateSQLite(context.Background(), c, path, migrations); err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("migrate casaOS database: %w", err)
	}

	gdb = db
	return db, nil
}
