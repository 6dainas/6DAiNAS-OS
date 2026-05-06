package sqlite

import (
	"sync"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/iampmpksamy/6dainas-os/services/user-service/model"
	"github.com/iampmpksamy/6dainas-os/services/user-service/pkg/utils/file"
	model2 "github.com/iampmpksamy/6dainas-os/services/user-service/service/model"
	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var (
	gdb  *gorm.DB
	once sync.Once
)

// GetDb returns the singleton GORM database handle for the user-service.
// sync.Once guarantees safe concurrent initialisation — callers that race
// during startup all receive the same *gorm.DB once it is ready.
// Panics on database-open failure; the service is non-functional without a DB.
func GetDb(dbPath string) *gorm.DB {
	once.Do(func() {
		file.IsNotExistMkDir(dbPath)
		db, err := gorm.Open(sqlite.Open(dbPath+"/user.db"), &gorm.Config{})
		if err != nil {
			panic(err)
		}

		c, _ := db.DB()
		c.SetMaxOpenConns(1)
		c.SetMaxIdleConns(1)
		c.SetConnMaxIdleTime(30 * time.Second)
		c.SetConnMaxLifetime(5 * time.Minute)

		// Enable WAL mode for concurrent reads and better write performance
		db.Exec("PRAGMA journal_mode=WAL")
		db.Exec("PRAGMA synchronous=NORMAL")
		db.Exec("PRAGMA foreign_keys=ON")
		db.Exec("PRAGMA busy_timeout=5000")

		gdb = db

		err = db.AutoMigrate(model2.UserDBModel{}, model2.OnboardingDBModel{}, model.EventModel{})
		if err != nil {
			logger.Error("check or create db error", zap.Any("error", err))
		}
	})
	return gdb
}
