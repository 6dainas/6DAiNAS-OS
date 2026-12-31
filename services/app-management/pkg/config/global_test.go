package config

import (
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"gotest.tools/v3/assert"
)

func useGlobalFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "env")
	if content != "" {
		assert.NilError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	oldPath, oldGlobal := AppManagementGlobalEnvFilePath, global
	AppManagementGlobalEnvFilePath, global = path, map[string]string{}
	t.Cleanup(func() { AppManagementGlobalEnvFilePath, global = oldPath, oldGlobal })
	return path
}

// Run with -race: a concurrent map read and write crashes the service (#54).
func TestGlobalConcurrentAccess(t *testing.T) {
	useGlobalFile(t, "")
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		key := "KEY" + strconv.Itoa(i)
		wg.Add(2)
		go func() {
			defer wg.Done()
			assert.Check(t, SetGlobal(key, "v"))
			if i%2 == 0 {
				assert.Check(t, DeleteGlobal(key))
			}
		}()
		go func() {
			defer wg.Done()
			for range GlobalSnapshot() {
			}
		}()
	}
	wg.Wait()

	// What was saved last is the final state, not an earlier one.
	want := GlobalSnapshot()
	assert.Equal(t, len(want), 4)
	global = map[string]string{}
	InitGlobal()
	assert.DeepEqual(t, GlobalSnapshot(), want)
}

// A line without = used to panic at every start, and values were cut at
// their first =.
func TestInitGlobalReadsAnyFile(t *testing.T) {
	useGlobalFile(t, "TOKEN=abc==\n\nnot a setting\n=no name\nEMPTY=\nWIN=dows\r\n")
	InitGlobal()
	assert.DeepEqual(t, GlobalSnapshot(), map[string]string{"TOKEN": "abc==", "EMPTY": "", "WIN": "dows"})
}

func TestSetGlobalRejectsWhatTheFileCannotHold(t *testing.T) {
	path := useGlobalFile(t, "")
	for _, kv := range [][2]string{{"", "v"}, {"A=B", "v"}, {"A\nB", "v"}, {"A", "v\nB=injected"}} {
		assert.ErrorIs(t, SetGlobal(kv[0], kv[1]), ErrInvalidGlobal)
	}
	_, err := os.Stat(path)
	assert.Assert(t, os.IsNotExist(err))
}

func TestGlobalStaysTheSameWhenItCannotBeSaved(t *testing.T) {
	useGlobalFile(t, "")
	assert.NilError(t, SetGlobal("A", "1"))
	AppManagementGlobalEnvFilePath = filepath.Join(t.TempDir(), "missing", "env")
	assert.Assert(t, SetGlobal("A", "2") != nil)
	assert.Assert(t, DeleteGlobal("A") != nil)
	assert.DeepEqual(t, GlobalSnapshot(), map[string]string{"A": "1"})
}
