package service

import (
	"testing"

	"github.com/IceWhaleTech/CasaOS-UserService/service/model"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestMoveUserFilePaths(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.UserDBModel{}); err != nil {
		t.Fatal(err)
	}
	users := []model.UserDBModel{
		{Id: 1, Username: "a", Avatar: "/var/lib/6dainas-os/1/avatar.png"},
		{Id: 2, Username: "b", Avatar: "/var/lib/6dainas-os/user-service/files/2/avatar.png"},
		{Id: 3, Username: "c", Avatar: "/usr/share/6dainas-os/www/avatar.svg"},
		{Id: 4, Username: "d", Avatar: "/var/lib/6dainas-os/1/avatar.png"}, // another user's folder
		{Id: 5, Username: "e", Avatar: ""},
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatal(err)
	}

	moved, err := MoveUserFilePaths(db, "/var/lib/6dainas-os", "/var/lib/6dainas-os/user-service/files")
	if err != nil {
		t.Fatal(err)
	}
	if moved != 1 {
		t.Fatalf("moved %d users, want 1", moved)
	}
	want := map[int]string{
		1: "/var/lib/6dainas-os/user-service/files/1/avatar.png",
		2: "/var/lib/6dainas-os/user-service/files/2/avatar.png",
		3: "/usr/share/6dainas-os/www/avatar.svg",
		4: "/var/lib/6dainas-os/1/avatar.png",
		5: "",
	}
	for id, path := range want {
		var u model.UserDBModel
		if err := db.First(&u, id).Error; err != nil {
			t.Fatal(err)
		}
		if u.Avatar != path {
			t.Errorf("user %d avatar = %q, want %q", id, u.Avatar, path)
		}
	}

	// Running it again changes nothing.
	if moved, err := MoveUserFilePaths(db, "/var/lib/6dainas-os", "/var/lib/6dainas-os/user-service/files"); err != nil || moved != 0 {
		t.Fatalf("second run moved %d (err %v), want 0", moved, err)
	}
}
