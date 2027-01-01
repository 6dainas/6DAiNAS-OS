package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/common"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/model"
	"go.uber.org/zap"
)

// RAID and pool health (#202): the state of mdadm arrays, btrfs file systems
// on several disks and ZFS pools that already exist. It only reads what the
// kernel reports under /sys and /proc; it never creates or changes a pool.

const (
	// PoolHealthEvent has the same properties and rules as DiskHealthEvent.
	PoolHealthEvent = common.ServiceName + ":pool_health"

	PoolHealthy    = "healthy"
	PoolDegraded   = "degraded"
	PoolRebuilding = "rebuilding"
	PoolErrors     = "errors"
	PoolFailed     = "failed"

	poolHealthInterval = time.Minute
	poolHealthRepeat   = time.Hour // how often a lasting problem is published again
)

// PoolHealthMonitor watches the pools and publishes their problems.
type PoolHealthMonitor struct {
	sys, proc string
	stateFile func() string
	zpool     func(ctx context.Context, pool string) string
	publish   func(ctx context.Context, properties map[string]string) error
	now       func() time.Time

	mu        sync.Mutex
	loaded    bool
	published map[string]*poolNotice
}

// poolNotice remembers, also after a restart, what was published about a pool.
type poolNotice struct {
	Name     string    `json:"name"`
	State    string    `json:"state"`
	Since    time.Time `json:"since"`
	LastSent time.Time `json:"last_sent"`
}

var PoolHealth = &PoolHealthMonitor{
	sys: "/sys", proc: "/proc",
	stateFile: func() string { return filepath.Join(platform.DataDir(), "pool-health.json") },
	zpool:     zpoolStatus,
	publish: func(ctx context.Context, p map[string]string) error {
		return publishHealth(ctx, PoolHealthEvent, p)
	},
	now: time.Now,
}

// Run checks every minute, starting once the boot has settled and arrays had
// time to assemble.
func (h *PoolHealthMonitor) Run(ctx context.Context) {
	timer := time.NewTimer(diskHealthFirstCheck)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		h.Check(ctx)
		timer.Reset(poolHealthInterval)
	}
}

// Pools returns every pool and its state now, without touching the disks.
func (h *PoolHealthMonitor) Pools() []model.StoragePool {
	pools := append(h.mdArrays(), h.btrfsPools()...)
	pools = append(pools, h.zfsPools()...)
	for i := range pools {
		describePool(&pools[i])
	}
	sort.Slice(pools, func(i, j int) bool { return pools[i].ID < pools[j].ID })
	return pools
}

// Problems lists the pools that need attention, in the form of DiskHealth.
func (h *PoolHealthMonitor) Problems() []model.DiskProblem {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.load()
	problems := []model.DiskProblem{}
	for _, p := range h.Pools() {
		if p.Severity == "" {
			continue
		}
		since := h.now()
		if notice := h.published[p.ID]; notice != nil {
			since = notice.Since
		}
		problems = append(problems, model.DiskProblem{
			ID: p.ID, Device: p.Name, Model: p.Kind, Severity: p.Severity, Title: poolTitle(p), Message: p.Message, Since: since,
		})
	}
	return problems
}

// Check publishes problems that are new, changed or an hour old, and the end
// of a problem once.
func (h *PoolHealthMonitor) Check(ctx context.Context) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.load()
	now := h.now()
	open := map[string]bool{}
	changed := false
	send := func(properties map[string]string) bool {
		if err := h.publish(ctx, properties); err != nil {
			// Tried again at the next check.
			logger.Error("pool health check: could not publish the event", zap.Error(err), zap.String("id", properties["id"]))
			return false
		}
		changed = true
		return true
	}

	pools := map[string]model.StoragePool{}
	for _, p := range h.Pools() {
		pools[p.ID] = p
		if p.Severity == "" {
			continue
		}
		open[p.ID] = true
		notice := h.published[p.ID]
		if notice != nil && notice.State == p.State && now.Sub(notice.LastSent) < poolHealthRepeat {
			continue
		}
		if send(map[string]string{"id": p.ID, "severity": p.Severity, "title": poolTitle(p), "message": p.Message, "device": p.Name}) {
			since := now
			if notice != nil {
				since = notice.Since
			}
			h.published[p.ID] = &poolNotice{Name: p.Name, State: p.State, Since: since, LastSent: now}
		}
	}
	for id, notice := range h.published {
		if open[id] {
			continue
		}
		message := "All its disks are working again."
		if _, exists := pools[id]; !exists {
			message = "It is no longer there. If nobody removed it, check its disks and cables."
		}
		if send(map[string]string{"id": id, "severity": SeverityResolved, "title": "Storage pool alert closed: " + notice.Name, "message": message, "device": notice.Name}) {
			delete(h.published, id)
		}
	}
	if changed {
		h.save()
	}
}

// load and save need h.mu.
func (h *PoolHealthMonitor) load() {
	if h.loaded {
		return
	}
	h.loaded = true
	if err := readHealthState(h.stateFile(), &h.published); err != nil {
		logger.Error("pool health check: starting without the saved state", zap.Error(err))
		h.published = nil
	}
	for id, notice := range h.published {
		if notice == nil {
			delete(h.published, id)
		}
	}
	if h.published == nil {
		h.published = map[string]*poolNotice{}
	}
}

func (h *PoolHealthMonitor) save() {
	if err := writeHealthState(h.stateFile(), h.published); err != nil {
		logger.Error("pool health check: could not save the state", zap.Error(err))
	}
}

func poolTitle(p model.StoragePool) string {
	switch p.State {
	case PoolFailed:
		return "Storage pool has failed: " + p.Name
	case PoolRebuilding:
		return "Storage pool is rebuilding: " + p.Name
	case PoolErrors:
		return "Storage pool found errors: " + p.Name
	}
	return "Storage pool is missing a disk: " + p.Name
}

// describePool fills in the severity and the text from the state.
func describePool(p *model.StoragePool) {
	disks := ""
	if p.DisksTotal > 0 {
		disks = fmt.Sprintf(" %d of %d disks are working.", p.DisksWorking, p.DisksTotal)
	}
	switch p.State {
	case PoolDegraded:
		p.Severity = SeverityCritical
		p.Message = "It still works, but another failure can lose data." + disks + " Replace the failed disk."
	case PoolRebuilding:
		p.Severity = SeverityWarning
		p.Message = "Its data is being copied to a disk again. Keep the NAS on until it is done."
	case PoolErrors:
		p.Severity = SeverityWarning
		p.Message = fmt.Sprintf("Its disks reported %d read, write or checksum errors. Make sure its data is backed up.", p.Errors)
	case PoolFailed:
		p.Severity = SeverityCritical
		p.Message = "Its files can't be used." + disks + " Check the disks and cables before changing anything."
	}
}

func readTrimmed(path ...string) string {
	data, err := os.ReadFile(filepath.Join(path...))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func readInt(path ...string) int {
	n, _ := strconv.Atoi(readTrimmed(path...))
	return n
}

// mdArrays reads /sys/block/md*/md, documented in the kernel's
// Documentation/admin-guide/md.rst.
func (h *PoolHealthMonitor) mdArrays() []model.StoragePool {
	dirs, _ := filepath.Glob(filepath.Join(h.sys, "block", "md*", "md"))
	pools := []model.StoragePool{}
	for _, dir := range dirs {
		state := readTrimmed(dir, "array_state")
		level := readTrimmed(dir, "level")
		if state == "" || state == "clear" || level == "container" {
			continue
		}
		name := filepath.Base(filepath.Dir(dir))
		// The UUID is not in /sys on every kernel; udev links keep the name
		// (md0, md127) stable enough for an alert.
		p := model.StoragePool{ID: "pool-health:mdadm:" + name, Name: name, Kind: "mdadm", Level: level, State: PoolHealthy}
		// raid_disks reads "4 (3)" while the array is being reshaped.
		if fields := strings.Fields(readTrimmed(dir, "raid_disks")); len(fields) > 0 {
			p.DisksTotal, _ = strconv.Atoi(fields[0])
		}
		degraded := readInt(dir, "degraded")
		p.DisksWorking = max(0, p.DisksTotal-degraded)
		action := readTrimmed(dir, "sync_action")
		p.Progress = mdProgress(readTrimmed(dir, "sync_completed"))

		switch {
		case state == "inactive" || state == "broken" || mdLost(level, p.DisksTotal, degraded):
			p.State, p.Progress = PoolFailed, nil
			if state == "inactive" {
				p.DisksTotal, p.DisksWorking = 0, 0 // not counted until it runs
			}
		case action == "recover":
			p.State = PoolRebuilding
		case degraded > 0:
			p.State, p.Progress = PoolDegraded, nil
		}
		pools = append(pools, p)
	}
	return pools
}

// mdLost says whether more disks are gone than the RAID level survives. For
// raid10 that depends on which ones, so the kernel's "broken" state decides.
func mdLost(level string, total, degraded int) bool {
	switch level {
	case "raid1":
		return degraded >= total && total > 0
	case "raid4", "raid5":
		return degraded > 1
	case "raid6":
		return degraded > 2
	}
	return false
}

// mdProgress turns "1234 / 5678" into a percentage; "none" and "delayed" into nil.
func mdProgress(text string) *float64 {
	var done, total float64
	if n, _ := fmt.Sscanf(text, "%f / %f", &done, &total); n != 2 || total <= 0 {
		return nil
	}
	percent := min(100, done/total*100)
	return &percent
}

// btrfsPools reads /sys/fs/btrfs/<uuid>. A file system on a single disk is not
// a pool and is left out.
func (h *PoolHealthMonitor) btrfsPools() []model.StoragePool {
	dirs, _ := filepath.Glob(filepath.Join(h.sys, "fs", "btrfs", "*-*"))
	pools := []model.StoragePool{}
	for _, dir := range dirs {
		members, _ := filepath.Glob(filepath.Join(dir, "devinfo", "*"))
		missing, failures := 0, 0
		for _, member := range members {
			if readTrimmed(member, "missing") == "1" {
				missing++
			}
			for _, line := range strings.Split(readTrimmed(member, "error_stats"), "\n") {
				if fields := strings.Fields(line); len(fields) == 2 {
					n, _ := strconv.Atoi(fields[1])
					failures += n
				}
			}
		}
		if len(members) < 2 {
			continue
		}
		uuid := filepath.Base(dir)
		name := readTrimmed(dir, "label")
		if name == "" {
			name = "btrfs " + uuid[:min(8, len(uuid))]
		}
		p := model.StoragePool{
			ID: "pool-health:btrfs:" + uuid, Name: name, Kind: "btrfs", Level: btrfsProfile(dir), State: PoolHealthy,
			DisksTotal: len(members), DisksWorking: len(members) - missing, Errors: failures,
		}
		switch {
		case readTrimmed(dir, "exclusive_operation") == "device replace":
			p.State = PoolRebuilding
		case missing > 0:
			p.State = PoolDegraded // mounted, so its files can still be read
		case failures > 0:
			p.State = PoolErrors
		}
		pools = append(pools, p)
	}
	return pools
}

// btrfsProfile names the data profile; the directory for it exists under
// allocation/data.
func btrfsProfile(dir string) string {
	for _, profile := range []string{"raid1c4", "raid1c3", "raid10", "raid1", "raid6", "raid5", "raid0", "dup", "single"} {
		if _, err := os.Stat(filepath.Join(dir, "allocation", "data", profile)); err == nil {
			return profile
		}
	}
	return ""
}

var zpoolDone = regexp.MustCompile(`([0-9.]+)% done`)

// zfsPools reads /proc/spl/kstat/zfs/<pool>/state.
func (h *PoolHealthMonitor) zfsPools() []model.StoragePool {
	files, _ := filepath.Glob(filepath.Join(h.proc, "spl", "kstat", "zfs", "*", "state"))
	pools := []model.StoragePool{}
	for _, file := range files {
		name := filepath.Base(filepath.Dir(file))
		p := model.StoragePool{ID: "pool-health:zfs:" + name, Name: name, Kind: "zfs", State: PoolHealthy}
		switch readTrimmed(file) {
		case "DEGRADED":
			p.State = PoolDegraded
		case "FAULTED", "UNAVAIL", "SUSPENDED", "OFFLINE", "REMOVED":
			p.State = PoolFailed
		}
		if p.State != PoolFailed {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			status := h.zpool(ctx, name)
			cancel()
			if strings.Contains(status, "resilver in progress") {
				p.State = PoolRebuilding
				if m := zpoolDone.FindStringSubmatch(status); m != nil {
					if percent, err := strconv.ParseFloat(m[1], 64); err == nil {
						p.Progress = &percent
					}
				}
			}
		}
		pools = append(pools, p)
	}
	return pools
}

// zpoolStatus returns "" when the command is missing; the state from /proc is
// enough then, only the progress is not known.
func zpoolStatus(ctx context.Context, pool string) string {
	out, err := exec.CommandContext(ctx, "zpool", "status", "--", pool).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

// readHealthState reads a saved state; a missing file is not an error.
func readHealthState(file string, into any) error {
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

// writeHealthState replaces the file in one step, so a power cut leaves the
// old or the new state.
func writeHealthState(file string, state any) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}
