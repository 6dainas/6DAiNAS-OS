package service

import (
	"sync"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/iampmpksamy/6dainas-os/services/analytics/model"
	"gorm.io/gorm"
)

var (
	gdb  *gorm.DB
	once sync.Once
)

func InitDB(dbPath string) *gorm.DB {
	once.Do(func() {
		db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
		if err != nil {
			panic(err)
		}
		conn, _ := db.DB()
		conn.SetMaxOpenConns(1)
		conn.SetMaxIdleConns(1)
		conn.SetConnMaxIdleTime(30 * time.Second)
		conn.SetConnMaxLifetime(5 * time.Minute)
		db.Exec("PRAGMA journal_mode=WAL")
		db.Exec("PRAGMA synchronous=NORMAL")
		db.Exec("PRAGMA busy_timeout=5000")
		if err := db.AutoMigrate(&model.Registration{}); err != nil {
			panic(err)
		}
		gdb = db
	})
	return gdb
}

func GetDB() *gorm.DB { return gdb }

func SaveRegistration(r *model.Registration) error {
	// Upsert by device_id: if the same device re-installs, update rather than duplicate.
	if r.DeviceID != "" {
		var existing model.Registration
		if err := gdb.Where("device_id = ?", r.DeviceID).First(&existing).Error; err == nil {
			r.ID = existing.ID
			return gdb.Save(r).Error
		}
	}
	if r.InstalledAt.IsZero() {
		r.InstalledAt = time.Now()
	}
	return gdb.Create(r).Error
}

func ListRegistrations() ([]model.Registration, error) {
	var list []model.Registration
	err := gdb.Order("installed_at desc").Find(&list).Error
	return list, err
}

func GetStats() (model.StatsResponse, error) {
	var stats model.StatsResponse
	stats.BySource = make(map[string]int64)
	stats.ByExperience = make(map[string]int64)
	stats.ByPayment = make(map[string]int64)

	gdb.Model(&model.Registration{}).Count(&stats.Total)

	type kv struct {
		Key   string
		Count int64
	}
	var rows []kv
	gdb.Model(&model.Registration{}).Select("source as key, count(*) as count").Group("source").Scan(&rows)
	for _, r := range rows {
		stats.BySource[r.Key] = r.Count
	}

	rows = nil
	gdb.Model(&model.Registration{}).Select("experience as key, count(*) as count").Group("experience").Scan(&rows)
	for _, r := range rows {
		stats.ByExperience[r.Key] = r.Count
	}

	rows = nil
	gdb.Model(&model.Registration{}).Select("payment as key, count(*) as count").Group("payment").Scan(&rows)
	for _, r := range rows {
		stats.ByPayment[r.Key] = r.Count
	}

	return stats, nil
}
