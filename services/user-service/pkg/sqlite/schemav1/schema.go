// Package schemav1 is the schema that migration 1 creates: the database models
// as they were when versioned migrations were introduced (#53). It is frozen.
// To change a table, change the live model and add a migration for it; do not
// edit this package.
package schemav1

import "time"

type User struct {
	Id          int `gorm:"column:id;primary_key"`
	Username    string
	Password    string
	Role        string
	Email       string
	Nickname    string
	Avatar      string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (*User) TableName() string { return "o_users" }

type Event struct {
	UUID       string `gorm:"primaryKey"`
	SourceID   string `gorm:"index"`
	Name       string
	Properties string
	Timestamp  int64
}

func (*Event) TableName() string { return "events" }
