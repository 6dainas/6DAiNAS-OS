package mergerfs

import (
	"bytes"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"go.uber.org/zap"
)

func ControlFile(fspath string) string {
	return filepath.Join(fspath, ".mergerfs")
}

func ListValues(fspath string) (map[string]string, error) {
	ctrlfile := ControlFile(fspath)

	buf := make([]byte, 4096)
	size, err := syscall.Listxattr(ctrlfile, buf)
	if err != nil {
		return nil, err
	}

	buf = buf[:size]

	values := make(map[string]string)
	for _, keyBuf := range bytes.Split(buf, []byte{0}) {
		if len(keyBuf) == 0 {
			continue
		}
		key := string(keyBuf)
		value := make([]byte, 512)
		size, err := syscall.Getxattr(ctrlfile, key, value)
		if err != nil {
			return nil, err
		}
		value = value[:size]
		values[key] = string(value)
	}

	return values, nil
}

func SetSource(fspath string, sources []string) error {
	ctrlfile := ControlFile(fspath)

	key := "user.mergerfs.branches"

	// Keep the order: the pool's first branch stays first.
	seen := make(map[string]bool)
	dedupedSources := make([]string, 0, len(sources))
	for _, source := range sources {
		if !seen[source] {
			seen[source] = true
			dedupedSources = append(dedupedSources, source)
		}
	}

	value := []byte(strings.Join(dedupedSources, ":"))
	//str, err := command.ExecResultStr("setfattr -n " + key + " -v " + string(string(value)) + " " + ctrlfile)
	err := syscall.Setxattr(ctrlfile, key, value, 0)
	//logger.Error("SetSourceStr", zap.String("str", str))
	if err != nil {
		logger.Error("SetSource", zap.Error(err))
		return err
	}
	return err
}

// GetSource returns the branch paths of the pool mounted at fspath.
func GetSource(fspath string) ([]string, error) {
	value := make([]byte, 64*1024) // the kernel's limit for one value
	size, err := syscall.Getxattr(ControlFile(fspath), "user.mergerfs.branches", value)
	if err != nil {
		return nil, err
	}
	return parseBranches(string(value[:size])), nil
}

// parseBranches drops the mode mergerfs adds to each branch: "/a=RW:/b=NC,1M".
func parseBranches(value string) []string {
	branches := make([]string, 0)
	for _, branch := range strings.Split(value, ":") {
		if i := strings.LastIndex(branch, "="); i >= 0 {
			branch = branch[:i]
		}
		if branch != "" {
			branches = append(branches, branch)
		}
	}
	return branches
}

// IsMounted reports whether a working mergerfs pool is mounted at fspath.
func IsMounted(fspath string) bool {
	_, err := GetSource(fspath)
	return err == nil
}

func AddSource(fspath string, source string) error {
	ctrlfile := ControlFile(fspath)

	key := "user.mergerfs.branches"
	value := []byte("+" + source)

	return syscall.Setxattr(ctrlfile, key, value, 0)
}

func RemoveSource(fspath string, source string) error {
	ctrlfile := ControlFile(fspath)

	key := "user.mergerfs.branches"
	value := []byte("-" + source)

	return syscall.Setxattr(ctrlfile, key, value, 0)
}

func AddPath(fspath string, path string) error {
	ctrlfile := ControlFile(fspath)
	return AddSource(ctrlfile, path)
}

func RemovePath(fspath string, path string) error {
	ctrlfile := ControlFile(fspath)
	return RemoveSource(ctrlfile, path)
}
