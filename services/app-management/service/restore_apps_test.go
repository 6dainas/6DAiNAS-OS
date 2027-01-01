package service

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"testing"
	"time"

	"gotest.tools/v3/assert"
)

func TestReadRestoredAppsSkipsNamesThatAreNotFolders(t *testing.T) {
	useAppsPath(t)
	assert.Equal(t, len(readRestoredApps()), 0)
	assert.NilError(t, os.WriteFile(restoredAppsPath(), []byte("jellyfin\n\n../etc\n..\n.hidden\nimmich\n"), 0o600))
	assert.DeepEqual(t, readRestoredApps(), []string{"jellyfin", "immich"})

	writeRestoredApps([]string{"immich"})
	assert.DeepEqual(t, readRestoredApps(), []string{"immich"})
	writeRestoredApps(nil)
	_, err := os.Stat(restoredAppsPath())
	assert.Assert(t, errors.Is(err, fs.ErrNotExist))
}

func TestInstallRestoredApps(t *testing.T) {
	old := restoreRetryDelay
	restoreRetryDelay = time.Millisecond
	t.Cleanup(func() { restoreRetryDelay = old })

	lists := 0
	installed := func(context.Context) (map[string]bool, error) {
		if lists++; lists == 1 {
			return nil, errors.New("docker is starting")
		}
		return map[string]bool{"present": true}, nil
	}
	calls := map[string]int{}
	install := func(_ context.Context, name string) error {
		calls[name]++
		switch name {
		case "flaky":
			if calls[name] == 1 {
				return errors.New("no network yet")
			}
		case "broken":
			return errors.New("image is gone")
		case "removed":
			return fs.ErrNotExist
		}
		return nil
	}

	left := installRestoredApps(context.Background(), []string{"present", "good", "flaky", "broken", "removed"}, installed, install)
	assert.DeepEqual(t, left, []string{"broken"})
	assert.DeepEqual(t, calls, map[string]int{"good": 1, "flaky": 2, "broken": 2, "removed": 1})
}

func TestInstallRestoredAppsKeepsTheRestWhenTheServiceStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	left := installRestoredApps(ctx, []string{"one", "two"},
		func(context.Context) (map[string]bool, error) { return nil, nil },
		func(context.Context, string) error { cancel(); return nil })
	assert.DeepEqual(t, left, []string{"two"})
}
