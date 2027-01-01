package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/model"
	"gotest.tools/v3/assert"
)

type poolBench struct {
	*PoolHealthMonitor
	t      *testing.T
	root   string
	clock  time.Time
	status string
	events []string
}

func newPoolBench(t *testing.T, root string) *poolBench {
	logger.LogInitConsoleOnly()
	b := &poolBench{t: t, root: root, clock: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}
	b.PoolHealthMonitor = &PoolHealthMonitor{
		sys: filepath.Join(root, "sys"), proc: filepath.Join(root, "proc"),
		stateFile: func() string { return filepath.Join(root, "state.json") },
		zpool:     func(context.Context, string) string { return b.status },
		publish: func(_ context.Context, p map[string]string) error {
			b.events = append(b.events, p["severity"])
			return nil
		},
		now: func() time.Time { return b.clock },
	}
	return b
}

func (b *poolBench) write(dir string, files map[string]string) {
	b.t.Helper()
	for name, content := range files {
		file := filepath.Join(b.root, dir, name)
		assert.NilError(b.t, os.MkdirAll(filepath.Dir(file), 0o755))
		assert.NilError(b.t, os.WriteFile(file, []byte(content+"\n"), 0o644))
	}
}

func (b *poolBench) only() model.StoragePool {
	b.t.Helper()
	pools := b.Pools()
	assert.Equal(b.t, len(pools), 1)
	return pools[0]
}

func TestMdArrayStates(t *testing.T) {
	for name, c := range map[string]struct {
		level, state, disks, degraded, action, completed string
		want                                             string
		progress                                         float64
	}{
		"healthy":               {"raid1", "clean", "2", "0", "idle", "none", PoolHealthy, 0},
		"monthly check":         {"raid5", "active", "3", "0", "check", "50 / 100", PoolHealthy, 50},
		"first sync":            {"raid1", "active", "2", "0", "resync", "1 / 4", PoolHealthy, 25},
		"degraded":              {"raid1", "clean", "2", "1", "idle", "none", PoolDegraded, 0},
		"rebuilding":            {"raid5", "active", "3", "1", "recover", "10 / 40", PoolRebuilding, 25},
		"raid5 lost two disks":  {"raid5", "clean", "3", "2", "idle", "none", PoolFailed, 0},
		"raid6 lost two disks":  {"raid6", "clean", "4", "2", "idle", "none", PoolDegraded, 0},
		"raid0 broken":          {"raid0", "broken", "2", "", "", "", PoolFailed, 0},
		"did not start":         {"raid1", "inactive", "0", "", "", "", PoolFailed, 0},
		"reshaping, disks text": {"raid5", "clean", "4 (3)", "0", "reshape", "1 / 2", PoolHealthy, 50},
	} {
		t.Run(name, func(t *testing.T) {
			b := newPoolBench(t, t.TempDir())
			b.write("sys/block/md0/md", map[string]string{
				"level": c.level, "array_state": c.state, "raid_disks": c.disks, "degraded": c.degraded, "sync_action": c.action, "sync_completed": c.completed,
			})
			p := b.only()
			assert.Equal(t, p.State, c.want)
			if c.progress == 0 {
				assert.Assert(t, p.Progress == nil)
			} else {
				assert.Equal(t, *p.Progress, c.progress)
			}
			assert.Equal(t, p.Severity == "", c.want == PoolHealthy)
		})
	}
}

func TestBtrfsPools(t *testing.T) {
	b := newPoolBench(t, t.TempDir())
	dir := "sys/fs/btrfs/0f2c1a7e-1111-2222-3333-444455556666"
	b.write(dir, map[string]string{"label": "media", "exclusive_operation": "none", "devinfo/1/missing": "0", "allocation/data/raid1/total_bytes": "1"})
	assert.Equal(t, len(b.Pools()), 0) // one disk is not a pool

	b.write(dir, map[string]string{"devinfo/2/missing": "0", "devinfo/2/error_stats": "write_errs 0\nread_errs 0\ncorruption_errs 0"})
	p := b.only()
	assert.Equal(t, p.State, PoolHealthy)
	assert.Equal(t, p.Name, "media")
	assert.Equal(t, p.Level, "raid1")

	b.write(dir, map[string]string{"devinfo/2/error_stats": "write_errs 0\nread_errs 3\ncorruption_errs 1"})
	p = b.only()
	assert.Equal(t, p.State, PoolErrors)
	assert.Equal(t, p.Errors, 4)

	b.write(dir, map[string]string{"devinfo/2/missing": "1"})
	assert.Equal(t, b.only().State, PoolDegraded)
	b.write(dir, map[string]string{"exclusive_operation": "device replace"})
	assert.Equal(t, b.only().State, PoolRebuilding)
}

func TestZfsPools(t *testing.T) {
	b := newPoolBench(t, t.TempDir())
	dir := "proc/spl/kstat/zfs/tank"
	b.write(dir, map[string]string{"state": "ONLINE"})
	b.status = "  scan: scrub repaired 0B in 00:10:00 with 0 errors"
	assert.Equal(t, b.only().State, PoolHealthy)
	b.write(dir, map[string]string{"state": "DEGRADED"})
	assert.Equal(t, b.only().State, PoolDegraded)
	b.status = "  scan: resilver in progress since Fri Jan  1\n\t1.2G resilvered, 31.50% done, 00:12:00 to go"
	p := b.only()
	assert.Equal(t, p.State, PoolRebuilding)
	assert.Equal(t, *p.Progress, 31.5)
	b.write(dir, map[string]string{"state": "SUSPENDED"})
	assert.Equal(t, b.only().State, PoolFailed)
}

func TestPoolHealthEvents(t *testing.T) {
	root := t.TempDir()
	b := newPoolBench(t, root)
	ctx := context.Background()
	b.Check(ctx)
	assert.Equal(t, len(b.Pools())+len(b.Problems())+len(b.events), 0) // a NAS without arrays

	md := func(degraded, action, completed string) {
		b.write("sys/block/md0/md", map[string]string{"level": "raid1", "array_state": "clean", "raid_disks": "2", "degraded": degraded, "sync_action": action, "sync_completed": completed})
	}
	md("1", "idle", "none")
	b.Check(ctx)
	b.Check(ctx)
	assert.DeepEqual(t, b.events, []string{SeverityCritical})
	assert.Equal(t, len(b.Problems()), 1)

	// Said again after an hour, for whoever sends alerts on and was down.
	b.clock = b.clock.Add(poolHealthRepeat)
	b.Check(ctx)
	assert.Equal(t, len(b.events), 2)

	// A restart in between still closes the alert, once.
	again := newPoolBench(t, root)
	md("1", "recover", "1 / 2")
	again.Check(ctx)
	assert.Assert(t, again.Problems()[0].Since.Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)))
	md("0", "idle", "none")
	again.Check(ctx)
	again.Check(ctx)
	assert.DeepEqual(t, again.events, []string{SeverityWarning, SeverityResolved})
	assert.Equal(t, len(again.Problems()), 0)
}
