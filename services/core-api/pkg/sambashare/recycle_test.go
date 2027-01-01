package sambashare

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderConfigRecycle(t *testing.T) {
	share := filepath.Join(dataTempDir(t), "Photos")
	if err := os.Mkdir(share, 0o755); err != nil {
		t.Fatal(err)
	}
	with, _ := RenderConfig([]Share{{Path: share}}, true)
	for _, want := range []string{"vfs objects = recycle\n", "recycle:repository = " + RecycleDir + "\n", "recycle:keeptree = yes\n", "recycle:versions = yes\n", "recycle:touch = yes\n", "veto files = /" + RecycleDir + "/\n"} {
		if !strings.Contains(with, want) {
			t.Errorf("config missing %q:\n%s", want, with)
		}
	}
	// Naming a module that isn't installed makes Samba refuse the share.
	without, _ := RenderConfig([]Share{{Path: share}}, false)
	if strings.Contains(without, "vfs objects") || !strings.Contains(without, "veto files") {
		t.Errorf("unexpected config without the module:\n%s", without)
	}
}

func TestRecycleModuleIn(t *testing.T) {
	dir := t.TempDir()
	info := "Paths:\n   SBINDIR: /usr/sbin\n   MODULESDIR: " + dir + "\n"
	if recycleModuleIn(info) {
		t.Fatal("module reported before it exists")
	}
	if err := os.MkdirAll(filepath.Join(dir, "vfs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "vfs", "recycle.so"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if !recycleModuleIn(info) || recycleModuleIn("") {
		t.Fatal("module not detected")
	}
}
