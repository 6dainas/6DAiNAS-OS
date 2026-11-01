package config

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const testSample = `[common]
RuntimePath=/var/run/6dainas-os

[app]
LogPath=/var/log/6dainas-os
LogSaveName=message-bus
LogFileExt=log
DBPath=/var/lib/6dainas-os
`

// #32: saving the config must never expose an empty or partial file. The old
// SaveTo truncated the file in place, so a reader at the wrong moment (or a
// crash) saw zero bytes; with an empty config the service panics at boot.
func TestSaveSetupNeverExposesPartialFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "message-bus.conf")
	InitSetup(path, testSample)

	stop := make(chan struct{})
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		badSize = -1
	)
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				b, err := os.ReadFile(path)
				if err != nil || !strings.Contains(string(b), "[app]") {
					mu.Lock()
					if badSize < 0 {
						badSize = len(b)
					}
					mu.Unlock()
					return
				}
			}
		}()
	}

	for i := 0; i < 300; i++ {
		SaveSetup(path)
	}
	close(stop)
	wg.Wait()

	if badSize >= 0 {
		t.Fatalf("a reader saw an incomplete config file (%d bytes) while it was being saved", badSize)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "DBPath") {
		t.Fatalf("saved config lost its content:\n%s", b)
	}
}
