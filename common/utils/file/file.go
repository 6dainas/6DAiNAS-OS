package file

import (
	"bufio"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// IsNotExistMkDir creates the directory at path if it does not exist.
func IsNotExistMkDir(path string) error {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return os.MkdirAll(path, 0o755)
	}
	return nil
}

// MkDir creates the full directory path.
func MkDir(path string) error {
	return os.MkdirAll(path, 0o755)
}

// Exists reports whether path exists on the filesystem.
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// IsExist is an alias for Exists.
func IsExist(path string) bool { return Exists(path) }

// CheckNotExist returns true when path does NOT exist (inverse of Exists).
func CheckNotExist(path string) bool { return !Exists(path) }

// IsDir reports whether path is an existing directory.
func IsDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// RMDir removes path and all its contents.
func RMDir(path string) error {
	return os.RemoveAll(path)
}

// CreateFile creates an empty file (and parent dirs) if it does not exist.
func CreateFile(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}

// IsNotExistCreateFile creates the file only if it does not already exist.
func IsNotExistCreateFile(path string) error {
	if Exists(path) {
		return nil
	}
	return CreateFile(path)
}

// CreateFileAndWriteContent creates (or truncates) a file and writes content.
func CreateFileAndWriteContent(path string, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// WriteToFullPath writes content to path with the given permission bits.
func WriteToFullPath(content []byte, path string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, content, mode)
}

// WriteToPath writes content to dir/filename.
func WriteToPath(content []byte, dir, filename string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, filename), content, 0o644)
}

// ReadFullFile reads the entire file and returns its bytes. Returns nil on error.
func ReadFullFile(path string) []byte {
	data, _ := os.ReadFile(path)
	return data
}

// ReadLine reads a specific 1-based line number from the file.
func ReadLine(path string, lineNum int) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	current := 0
	for scanner.Scan() {
		current++
		if current == lineNum {
			return scanner.Text(), nil
		}
	}
	return "", fmt.Errorf("file has fewer than %d lines", lineNum)
}

// CopySingleFile copies src to dst, optionally backing up dst as dst+backupSuffix.
func CopySingleFile(src, dst, backupSuffix string) error {
	if backupSuffix != "" && Exists(dst) {
		if err := os.Rename(dst, dst+backupSuffix); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

// CopyDir recursively copies src directory to dst.
func CopyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode())
		}
		return CopySingleFile(path, target, "")
	})
}

// GetExt returns the file extension including the dot (e.g. ".gz").
func GetExt(path string) string {
	return filepath.Ext(path)
}

// GetFileOrDirSize returns the total byte size of a file or directory tree.
func GetFileOrDirSize(path string) (int64, error) {
	var total int64
	err := filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total, err
}

// GetHashByContent returns the MD5 hex digest of the file at path.
func GetHashByContent(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ReadOSRelease parses /etc/os-release and returns a key→value map.
func ReadOSRelease() (map[string]string, error) {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return nil, err
	}
	result := make(map[string]string)
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.Trim(strings.TrimSpace(parts[1]), `"`)
		result[key] = val
	}
	return result, nil
}

// GetCompressionAlgorithm guesses the compression type from the file extension.
func GetCompressionAlgorithm(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".gz", ".tgz":
		return "gzip"
	case ".bz2":
		return "bzip2"
	case ".xz":
		return "xz"
	case ".zst":
		return "zstd"
	case ".zip":
		return "zip"
	default:
		return ""
	}
}

// CheckPermission returns true when path is not readable by the current process.
func CheckPermission(path string) bool {
	_, err := os.Open(path)
	return err != nil
}
