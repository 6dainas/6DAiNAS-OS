// Package schemav1 is the schema that migration 1 creates: the database models
// as they were when versioned migrations were introduced (#53). It is frozen.
// To change a table, change the live model and add a migration for it; do not
// edit this package.
package schemav1

import "time"

// The type names Merge and Volume are part of the schema: gorm derives the
// columns of the join table o_merge_disk from them.

type Merge struct {
	ID             uint `gorm:"primarykey"`
	FSType         string
	MountPoint     string `gorm:"uniqueIndex,check:mount_point<>''"`
	SourceBasePath *string
	SourceVolumes  []*Volume `gorm:"many2many:o_merge_disk;"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (*Merge) TableName() string { return "o_merge" }

type Volume struct {
	ID         uint `gorm:"column:id;primary_key"`
	UUID       string
	MountPoint string
	CreatedAt  int64
}

func (*Volume) TableName() string { return "o_disk" }
