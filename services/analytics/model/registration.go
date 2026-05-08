package model

import "time"

type Registration struct {
	ID         uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	DeviceID   string    `gorm:"index;size:64"            json:"device_id"`
	Name       string    `gorm:"size:255"                 json:"name"`
	Email      string    `gorm:"size:255;index"           json:"email"`
	Profession string    `gorm:"size:512"                 json:"profession"`
	Experience string    `gorm:"size:255"                 json:"experience"`
	Source     string    `gorm:"size:255"                 json:"source"`
	Usage      string    `gorm:"size:512"                 json:"usage"`
	Payment    string    `gorm:"size:255"                 json:"payment"`
	Feature    string    `gorm:"size:1024"                json:"feature"`
	Version    string    `gorm:"size:64"                  json:"version"`
	IPAddress  string    `gorm:"size:64"                  json:"ip_address"`
	InstalledAt time.Time `                               json:"installed_at"`
}

type StatsResponse struct {
	Total      int64            `json:"total"`
	BySource   map[string]int64 `json:"by_source"`
	ByExperience map[string]int64 `json:"by_experience"`
	ByPayment  map[string]int64 `json:"by_payment"`
}
