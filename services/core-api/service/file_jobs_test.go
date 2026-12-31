package service

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/file"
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

	resetFileOperations(t)
	if !AddFileOperation("test-copy", model.FileOperate{Type: "copy", To: dst, Item: []model.FileItem{{From: from}}}) {
		t.Fatal("the only operation was not reported as the first")
	}

	ExecOpFile()
	cancelled, abandoned := platform.WaitForJobs(10*time.Second, time.Second)
	if len(cancelled)+len(abandoned) != 0 {
		t.Fatalf("cancelled %v, still running %v", cancelled, abandoned)
	}
	// WaitForJobs returned only once the copy had finished.
	if ops := FileOperations(); len(ops) != 1 || !ops[0].Finished {
		t.Fatal("WaitForJobs returned before the copy finished")
	}
	for _, name := range []string{"a.jpg", "b.jpg", "c.jpg"} {
		if info, err := os.Stat(filepath.Join(dst, "photos", name)); err != nil || info.Size() != 1<<20 {
			t.Fatalf("%s not fully copied: %v", name, err)
		}
	}
}

func resetFileOperations(t *testing.T) {
	t.Helper()
	logger.LogInitConsoleOnly()
	CancelFileOperation("0")
	t.Cleanup(func() { CancelFileOperation("0") })
}

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func wantFile(t *testing.T, path, want string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Errorf("%s = %q, %v; want %q", path, got, err, want)
	}
}

func move(from, to, style string) {
	runFileOperation(fileOperation{id: "m", FileOperate: model.FileOperate{Type: "move", To: to, Style: style, Item: []model.FileItem{{From: from}}}})
}

// A move used to delete the source even when copying part of it had failed.
func TestMoveKeepsTheSourceWhenACopyFails(t *testing.T) {
	resetFileOperations(t)
	src := writeTree(t, map[string]string{"photos/a.jpg": "a", "photos/b.jpg": "b"})
	// Opening a dangling link fails for every user, root too.
	broken := filepath.Join(src, "broken")
	if err := os.Symlink(filepath.Join(src, "missing"), broken); err != nil {
		t.Fatal(err)
	}
	dst := writeTree(t, map[string]string{"keep": ""})
	// A folder in the way of photos/b.jpg makes that one copy fail.
	if err := os.MkdirAll(filepath.Join(dst, "photos", "b.jpg", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := file.CopyDir(filepath.Join(src, "photos"), dst, "overwrite"); err == nil {
		t.Error("CopyDir did not report the file it could not copy")
	}
	wantFile(t, filepath.Join(dst, "photos", "a.jpg"), "a") // the others are copied

	move(broken, dst, "overwrite")
	if _, err := os.Lstat(broken); err != nil {
		t.Errorf("the source of a failed move is gone: %v", err)
	}
	move(filepath.Join(src, "photos"), filepath.Join(dst, "keep"), "overwrite") // the target is a file
	wantFile(t, filepath.Join(src, "photos", "a.jpg"), "a")
	wantFile(t, filepath.Join(src, "photos", "b.jpg"), "b")
}

func TestMove(t *testing.T) {
	resetFileOperations(t)
	src := writeTree(t, map[string]string{"docs/a.txt": "new", "docs/sub/b.txt": "b"})
	dst := writeTree(t, map[string]string{"docs/a.txt": "old", "docs/only-here.txt": "x"})
	docs := filepath.Join(src, "docs")

	move(docs, dst, "skip")
	wantFile(t, filepath.Join(docs, "a.txt"), "new")
	wantFile(t, filepath.Join(dst, "docs", "a.txt"), "old")

	move(docs, dst, "overwrite")
	wantFile(t, filepath.Join(dst, "docs", "a.txt"), "new")
	wantFile(t, filepath.Join(dst, "docs", "sub", "b.txt"), "b")
	if _, err := os.Stat(docs); !os.IsNotExist(err) {
		t.Errorf("the moved folder is still at its old place: %v", err)
	}
}

// Operations run one after another. An empty file, or a target that already
// has the right size, used to count as done, and was dropped unstarted.
func TestQueuedOperationsAllRun(t *testing.T) {
	resetFileOperations(t)
	src := writeTree(t, map[string]string{"first": "1", "empty": "", "same-size": "new"})
	dst := writeTree(t, map[string]string{"same-size": "old"})
	for i, name := range []string{"first", "empty", "same-size"} {
		first := AddFileOperation(name, model.FileOperate{Type: "copy", To: dst, Style: "overwrite", TotalSize: int64(len(name)), Item: []model.FileItem{{From: filepath.Join(src, name)}}})
		if first != (i == 0) {
			t.Errorf("%s: first = %v", name, first)
		}
	}
	for _, op := range FileOperations() {
		checkProgress(op)
	}
	if done := takeFinishedFileOperations(); len(done) != 0 {
		t.Fatalf("finished before they started: %v", done)
	}

	for _, want := range []string{"first", "empty", "same-size"} {
		ExecOpFile()
		ExecOpFile() // must not start it twice
		platform.WaitForJobs(10*time.Second, time.Second)
		done := takeFinishedFileOperations()
		if len(done) != 1 || done[0].id != want {
			t.Fatalf("finished %v, want %s", done, want)
		}
		if task := fileOperateTask(done[0]); !task.Finished || task.Status != "FINISHED" {
			t.Errorf("task = %+v", task)
		}
	}
	wantFile(t, filepath.Join(dst, "empty"), "")
	wantFile(t, filepath.Join(dst, "same-size"), "new")
}

func TestCancelFileOperation(t *testing.T) {
	resetFileOperations(t)
	for _, id := range []string{"a", "b", "c"} {
		AddFileOperation(id, model.FileOperate{})
	}
	CancelFileOperation("b")
	if ops := FileOperations(); len(ops) != 2 || ops[0].id != "a" || ops[1].id != "c" {
		t.Errorf("queue = %v, want a and c", ops)
	}
	CancelFileOperation("0")
	if ops := FileOperations(); len(ops) != 0 {
		t.Errorf("queue = %v, want none", ops)
	}
}
