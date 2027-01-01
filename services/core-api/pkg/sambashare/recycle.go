package sambashare

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// RecycleDir is the folder at the top of a share that deleted files go to.
const RecycleDir = ".6dainas-recycle"

// RecycleAvailable reports whether Samba's recycle module is installed. Debian
// and Ubuntu keep it in samba-vfs-modules, which samba only recommends. A share
// that names a missing module refuses every connection, so check first.
func RecycleAvailable() bool {
	out, err := exec.Command("smbd", "-b").Output()
	if err != nil {
		return false
	}
	return recycleModuleIn(string(out))
}

func recycleModuleIn(buildInfo string) bool {
	for _, line := range strings.Split(buildInfo, "\n") {
		if dir, ok := strings.CutPrefix(strings.TrimSpace(line), "MODULESDIR: "); ok {
			info, err := os.Stat(filepath.Join(strings.TrimSpace(dir), "vfs", "recycle.so"))
			return err == nil && info.Mode().IsRegular()
		}
	}
	return false
}

// recycleConfig returns the share options that make Samba move deleted files
// to RecycleDir instead of removing them.
func recycleConfig() string {
	var b strings.Builder
	b.WriteString("vfs objects = recycle\n")
	fmt.Fprintf(&b, "recycle:repository = %s\n", RecycleDir)
	b.WriteString("recycle:keeptree = yes\n")
	b.WriteString("recycle:versions = yes\n")
	// Sets the access time to the time of deletion; pkg/recyclebin needs it.
	b.WriteString("recycle:touch = yes\n")
	b.WriteString("recycle:directory_mode = 0700\n")
	b.WriteString("recycle:subdir_mode = 0700\n")
	// Files that programs create and delete all the time.
	b.WriteString("recycle:exclude = ~$*, *.tmp, ._*, .DS_Store, Thumbs.db, desktop.ini\n")
	return b.String()
}

// hideRecycleDir keeps the bin out of reach of network clients: it is managed
// from the Files page only.
func hideRecycleDir() string { return fmt.Sprintf("veto files = /%s/\n", RecycleDir) }
