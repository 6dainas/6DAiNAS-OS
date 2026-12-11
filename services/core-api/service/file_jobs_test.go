package service

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS/model"
)

// A copy started from the file manager is a tracked background job, so a
// shutdown waits for it instead of leaving half a folder behind (#33).
func TestFileCopyIsWaitedForOnShutdown(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	from := filepath.Join(src, "photos")
	if err := os.MkdirAll(from, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.jpg", "b.jpg", "c.jpg"} {
		if err := os.WriteFile(filepath.Join(from, name), make([]byte, 1<<20), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	const key = "test-copy"
	FileQueue.Store(key, model.FileOperate{Type: "copy", To: dst, Item: []model.FileItem{{From: from}}})
	savedOps := OpStrArr
	OpStrArr = []string{key}
	t.Cleanup(func() { OpStrArr = savedOps; FileQueue.Delete(key) })

	ExecOpFile()
	cancelled, abandoned := platform.WaitForJobs(10*time.Second, time.Second)
	if len(cancelled)+len(abandoned) != 0 {
		t.Fatalf("cancelled %v, still running %v", cancelled, abandoned)
	}
	// WaitForJobs returned only once the copy had finished.
	item, _ := FileQueue.Load(key)
	if !item.(model.FileOperate).Finished {
		t.Fatal("WaitForJobs returned before the copy finished")
	}
	for _, name := range []string{"a.jpg", "b.jpg", "c.jpg"} {
		if info, err := os.Stat(filepath.Join(dst, "photos", name)); err != nil || info.Size() != 1<<20 {
			t.Fatalf("%s not fully copied: %v", name, err)
		}
	}
}
