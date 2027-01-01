// Package schemav2 is what migration 2 adds: suspended accounts, the last
// sign-in and invitations (#122). It is frozen. To change a table, change the
// live model and add a migration for it; do not edit this package.
package schemav2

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
	Status      string `gorm:"not null;default:active"`
	LastLoginAt *time.Time
}

func (*User) TableName() string { return "o_users" }

type Invitation struct {
	ID         int    `gorm:"primaryKey"`
	TokenHash  string `gorm:"index"`
	Role       string
	Note       string
	TTLHours   int
	Status     string
	CreatedBy  int
	CreatedAt  time.Time
	ExpiresAt  time.Time
	AcceptedBy int
	AcceptedAt *time.Time
}

func (*Invitation) TableName() string { return "invitations" }
