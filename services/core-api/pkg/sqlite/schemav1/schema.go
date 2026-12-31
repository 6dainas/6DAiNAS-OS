// Package schemav1 is the schema that migration 1 creates: the database models
// as they were when versioned migrations were introduced (#53). It is frozen.
// To change a table, change the live model and add a migration for it; do not
// edit this package.
package schemav1

type Notify struct {
	State     int
	Message   string
	CreatedAt string
	UpdatedAt string
	Id        string
	Type      int
	Icon      string
	Name      string
	Class     int
	CustomId  string `gorm:"column:custom_id;primary_key"`
}

func (*Notify) TableName() string { return "o_notify" }

type Share struct {
	ID        uint `gorm:"column:id;primary_key"`
	Anonymous bool
	Path      string
	Name      string
	Updated   int64
	Created   int64
}

func (*Share) TableName() string { return "o_shares" }

type Connection struct {
	ID          uint `gorm:"column:id;primary_key"`
	Updated     int64
	Created     int64
	Username    string
	Password    string
	Host        string
	Port        string
	Status      string
	Directories string
	MountPoint  string
}

func (*Connection) TableName() string { return "o_connections" }

type PeerDrive struct {
	ID          string `gorm:"column:id;primary_key"`
	Updated     int64
	Created     int64
	UserAgent   string
	DisplayName string
	DeviceName  string
	Model       string
	IP          string
	OS          string
	Browser     string
}

func (*PeerDrive) TableName() string { return "peer_drive_db_models" }
