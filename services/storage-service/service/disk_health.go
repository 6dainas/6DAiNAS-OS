package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/common"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/model"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/pkg/utils/command"
	"go.uber.org/zap"
)

// Scheduled disk health check (#196). SMART data used to be read only when
// someone opened the Storage page, so a failing disk went unnoticed.

const (
	// DiskHealthEvent is published at every check for as long as a problem
	// lasts, and once when it is over. Whoever sends alerts on remembers by id
	// and severity what was already sent. Properties: id, severity (critical,
	// warning or resolved), title, message, device.
	DiskHealthEvent = common.ServiceName + ":disk_health"

	SeverityCritical = "critical"
	SeverityWarning  = "warning"
	SeverityResolved = "resolved"

	diskHealthFirstCheck = 2 * time.Minute // after the boot rush, when the message bus is up
	diskHealthInterval   = time.Hour

	// A few reallocated sectors are normal on an old disk. More than this, or
	// any growth since the first check, is a warning.
	reallocatedLimit = 10

	// NVMe critical warning bit for temperature; the other bits mean lost
	// spare blocks, reliability, read-only mode or backup power.
	nvmeWarnTemperature = 0x02
)

// diskRecord is what is remembered about one disk between checks and restarts.
type diskRecord struct {
	Checked  time.Time          `json:"checked"`
	Baseline *diskCounters      `json:"baseline,omitempty"`
	Problem  *model.DiskProblem `json:"problem,omitempty"`
	// Published is set once the open problem was published, so that its end
	// has to be published too.
	Published bool `json:"published,omitempty"`
}

// diskCounters are the error counters of the first check. Only growth from
// there counts as a new problem.
type diskCounters struct {
	Reallocated uint64 `json:"reallocated"`
	MediaErrors uint64 `json:"media_errors"`
}

type healthDisk struct{ Path, Serial, Model string }

// DiskHealthMonitor checks every disk on a schedule.
type DiskHealthMonitor struct {
	mu        sync.Mutex
	loaded    bool
	records   map[string]*diskRecord
	stateFile func() string
	list      func() ([]healthDisk, error)
	read      func(path string) model.SmartctlA
	publish   func(ctx context.Context, properties map[string]string) error
	now       func() time.Time
}

var DiskHealth = &DiskHealthMonitor{
	stateFile: func() string { return filepath.Join(platform.DataDir(), "disk-health.json") },
	list:      listHealthDisks,
	read:      readSmartNow,
	publish:   publishDiskHealth,
	now:       time.Now,
}

// Run checks shortly after the start and then every hour, until ctx ends.
func (h *DiskHealthMonitor) Run(ctx context.Context) {
	timer := time.NewTimer(diskHealthFirstCheck)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		h.Check(ctx)
		timer.Reset(diskHealthInterval)
	}
}

// Check reads every disk once and publishes what changed.
func (h *DiskHealthMonitor) Check(ctx context.Context) {
	disks, err := h.list()
	if err != nil {
		// Not the same as "no disks": keep what is known.
		logger.Error("disk health check: could not list the disks", zap.Error(err))
		return
	}

	// Read before taking the lock: a dying disk can take seconds to answer.
	type reading struct {
		disk  healthDisk
		smart model.SmartctlA
	}
	readings := map[string]reading{}
	for _, d := range disks {
		smart := h.read(d.Path)
		// lsblk's serial only: a sleeping disk gives no other, and the key must
		// not change when it falls asleep.
		key := diskKey(d.Serial, d.Path)
		if d.Serial == "" {
			d.Serial = smart.SerialNumber
		}
		if smart.ModelName != "" {
			d.Model = smart.ModelName
		}
		readings[key] = reading{d, smart}
	}

	h.mu.Lock()
	h.load()
	pending := map[string]map[string]string{}
	for key, r := range readings {
		if !hasSmartReading(r.smart) {
			// Asleep, no SMART support or no answer: says nothing new.
			continue
		}
		rec := h.records[key]
		if rec == nil {
			rec = &diskRecord{}
			h.records[key] = rec
		}
		rec.Checked = h.now()
		if rec.Baseline == nil {
			c := countersOf(r.smart)
			rec.Baseline = &c
		}
		severity, detail := evaluateSmart(r.smart, *rec.Baseline)
		if severity == "" {
			rec.Problem = nil
			continue
		}
		since := rec.Checked
		if rec.Problem != nil {
			since = rec.Problem.Since
		}
		title := "Disk needs attention: " + diskLabel(r.disk)
		if severity == SeverityCritical {
			title = "Disk is failing: " + diskLabel(r.disk)
		}
		rec.Problem = &model.DiskProblem{
			ID: "disk-health:" + key, Device: r.disk.Path, Model: r.disk.Model, Serial: r.disk.Serial,
			Severity: severity, Title: title, Message: detail, Since: since,
		}
	}
	for key, rec := range h.records {
		_, connected := readings[key]
		if !connected {
			rec.Problem = nil
		}
		switch {
		case rec.Problem != nil:
			pending[key] = map[string]string{
				"id": rec.Problem.ID, "severity": rec.Problem.Severity, "title": rec.Problem.Title,
				"message": rec.Problem.Message, "device": rec.Problem.Device,
			}
		case rec.Published:
			message := "The disk no longer reports a problem."
			if !connected {
				message = "The disk is no longer connected. If nobody removed it, it may have failed completely: check it and its cable."
			}
			pending[key] = map[string]string{
				"id": "disk-health:" + key, "severity": SeverityResolved, "title": "Disk alert closed", "message": message, "device": "",
			}
		case !connected:
			delete(h.records, key)
		}
	}
	h.save()
	h.mu.Unlock()

	// A failed publish is tried again at the next check, because Published is
	// only changed after a success.
	for key, properties := range pending {
		if err := h.publish(ctx, properties); err != nil {
			logger.Error("disk health check: could not publish the event", zap.Error(err), zap.String("id", properties["id"]))
			continue
		}
		h.mu.Lock()
		if rec := h.records[key]; rec != nil {
			rec.Published = properties["severity"] != SeverityResolved
			if _, connected := readings[key]; !connected && !rec.Published {
				delete(h.records, key)
			}
		}
		h.save()
		h.mu.Unlock()
	}
}

// Problems lists the open problems, worst first. Never nil.
func (h *DiskHealthMonitor) Problems() []model.DiskProblem {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.load()
	problems := []model.DiskProblem{}
	for _, rec := range h.records {
		if rec.Problem != nil {
			problems = append(problems, *rec.Problem)
		}
	}
	sort.Slice(problems, func(i, j int) bool {
		a, b := severityRank(problems[i].Severity), severityRank(problems[j].Severity)
		return a > b || a == b && problems[i].ID < problems[j].ID
	})
	return problems
}

// Status returns a disk's open problem and when it was last checked.
func (h *DiskHealthMonitor) Status(serial, path string) (*model.DiskProblem, *time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.load()
	rec := h.records[diskKey(serial, path)]
	if rec == nil || rec.Checked.IsZero() {
		return nil, nil
	}
	checked := rec.Checked
	if rec.Problem == nil {
		return nil, &checked
	}
	problem := *rec.Problem
	return &problem, &checked
}

// load and save need h.mu.
func (h *DiskHealthMonitor) load() {
	if h.loaded {
		return
	}
	h.loaded = true
	h.records = map[string]*diskRecord{}
	data, err := os.ReadFile(h.stateFile())
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err == nil {
		err = json.Unmarshal(data, &h.records)
	}
	for key, rec := range h.records {
		if rec == nil {
			delete(h.records, key)
		}
	}
	if err != nil || h.records == nil {
		logger.Error("disk health check: starting without the saved state", zap.Error(err))
		h.records = map[string]*diskRecord{}
	}
}

func (h *DiskHealthMonitor) save() {
	data, err := json.Marshal(h.records)
	if err == nil {
		tmp := h.stateFile() + ".tmp"
		if err = os.WriteFile(tmp, data, 0o600); err == nil {
			err = os.Rename(tmp, h.stateFile())
		}
	}
	if err != nil {
		logger.Error("disk health check: could not save the state", zap.Error(err))
	}
}

// diskKey identifies a disk by its serial number, since device names move
// between boots.
func diskKey(serial, path string) string {
	if serial = strings.TrimSpace(serial); serial != "" {
		return serial
	}
	return path
}

func diskLabel(d healthDisk) string {
	if name := strings.TrimSpace(d.Model); name != "" {
		return fmt.Sprintf("%s (%s)", name, d.Path)
	}
	return d.Path
}

func severityRank(severity string) int {
	switch severity {
	case SeverityCritical:
		return 2
	case SeverityWarning:
		return 1
	}
	return 0
}

func hasSmartReading(m model.SmartctlA) bool {
	return m.SmartStatus.Reported || len(m.AtaSmartAttributes.Table) > 0 || m.NvmeHealth != nil
}

// attribute returns the raw count of an ATA attribute, 0 when absent. Some
// disks pack other numbers into the high bytes of the raw value, so the
// decoded text ("3 (Average 2)") goes first.
func attribute(m model.SmartctlA, id int) uint64 {
	for _, a := range m.AtaSmartAttributes.Table {
		if a.ID != id {
			continue
		}
		if fields := strings.Fields(a.Raw.String); len(fields) > 0 {
			if n, err := strconv.ParseUint(fields[0], 10, 64); err == nil {
				return n
			}
		}
		return a.Raw.Value
	}
	return 0
}

func countersOf(m model.SmartctlA) diskCounters {
	c := diskCounters{Reallocated: attribute(m, 5)}
	if m.ScsiGrownDefects != nil {
		c.Reallocated = *m.ScsiGrownDefects
	}
	if m.NvmeHealth != nil {
		c.MediaErrors = m.NvmeHealth.MediaErrors
	}
	return c
}

// evaluateSmart judges one reading. An empty severity means no problem.
func evaluateSmart(m model.SmartctlA, baseline diskCounters) (severity, detail string) {
	var critical, warnings []string

	onlyHot := m.NvmeHealth != nil && m.NvmeHealth.CriticalWarning == nvmeWarnTemperature
	if m.SmartStatus.Reported && !m.SmartStatus.Passed && !onlyHot {
		critical = append(critical, "The disk's own health test reports a failure.")
	}
	if n := m.NvmeHealth; n != nil {
		if n.CriticalWarning&^nvmeWarnTemperature != 0 && len(critical) == 0 {
			critical = append(critical, "The disk reports a critical warning.")
		}
		if n.AvailableSpareThreshold > 0 && n.AvailableSpare < n.AvailableSpareThreshold {
			critical = append(critical, fmt.Sprintf("Only %d%% of its spare blocks are left.", n.AvailableSpare))
		}
		if n.CriticalWarning&nvmeWarnTemperature != 0 {
			warnings = append(warnings, "The disk is too hot.")
		}
		if n.PercentageUsed >= 100 {
			warnings = append(warnings, fmt.Sprintf("The disk has used %d%% of its rated lifetime.", n.PercentageUsed))
		}
	}
	counters := countersOf(m)
	if counters.MediaErrors > baseline.MediaErrors {
		warnings = append(warnings, fmt.Sprintf("Read or write errors rose from %d to %d.", baseline.MediaErrors, counters.MediaErrors))
	}
	if counters.Reallocated > baseline.Reallocated {
		warnings = append(warnings, fmt.Sprintf("Replaced bad sectors rose from %d to %d.", baseline.Reallocated, counters.Reallocated))
	} else if counters.Reallocated > reallocatedLimit {
		warnings = append(warnings, fmt.Sprintf("The disk has replaced %d bad sectors.", counters.Reallocated))
	}
	if n := attribute(m, 197); n > 0 {
		warnings = append(warnings, fmt.Sprintf("Sectors waiting to be replaced: %d.", n))
	}
	if n := attribute(m, 198); n > 0 {
		warnings = append(warnings, fmt.Sprintf("Sectors that could not be read: %d.", n))
	}

	switch {
	case len(critical) > 0:
		return SeverityCritical, strings.Join(append(critical, warnings...), " ") + " Copy its data elsewhere now and replace the disk."
	case len(warnings) > 0:
		return SeverityWarning, strings.Join(warnings, " ") + " Make sure its data is backed up."
	}
	return "", ""
}

// listHealthDisks lists whole disks. Read-only ones stay in: a disk that
// failed can turn read-only.
func listHealthDisks() ([]healthDisk, error) {
	out := command.ExecLSBLK()
	if len(out) == 0 {
		return nil, errors.New("lsblk gave no output")
	}
	devices, err := ParseBlockDevices(out)
	if err != nil {
		return nil, err
	}
	disks := []healthDisk{}
	for _, d := range devices {
		if d.Type == "disk" {
			disks = append(disks, healthDisk{Path: d.Path, Serial: d.Serial, Model: d.Model})
		}
	}
	return disks, nil
}

// readSmartNow reads a disk without the 24 hour cache and refreshes that cache,
// so the Storage page shows the same reading. smartctl runs with
// "-n standby", which leaves a sleeping disk asleep.
func readSmartNow(path string) model.SmartctlA {
	var m model.SmartctlA
	if err := json.Unmarshal(command.ExecSmartCTLByPath(path), &m); err != nil {
		return model.SmartctlA{}
	}
	if hasSmartReading(m) {
		Cache.Set("system_smart_"+path, m, 24*time.Hour)
	}
	return m
}

func publishDiskHealth(ctx context.Context, properties map[string]string) error {
	response, err := MyService.MessageBus().PublishEventWithResponse(ctx, common.ServiceName, DiskHealthEvent, properties)
	if err != nil {
		return err
	}
	if response.StatusCode() != http.StatusOK {
		return fmt.Errorf("message bus answered %s", response.Status())
	}
	return nil
}
