// Package schemav1 is the schema that migration 1 creates: the database models
// as they were when versioned migrations were introduced (#53). It is frozen.
// To change a table, change the live model and add a migration for it; do not
// edit this package.
package schemav1

type Card struct {
	Id         string
	CardType   string
	RenderType string
	Content    []byte
	Updated    int64
	Created    int64
}

func (*Card) TableName() string { return "ysk_cards" }

type Settings struct {
	Key   string `gorm:"primaryKey"`
	Value string
}

func (*Settings) TableName() string { return "settings" }
