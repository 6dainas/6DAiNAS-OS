package service

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/model"
	"gotest.tools/v3/assert"
)

// Trimmed "smartctl -a -j" output.
const (
	ataGood = `{"model_name":"WDC WD40EFRX","serial_number":"WD1","smart_status":{"passed":true},"ata_smart_attributes":{"table":[
		{"id":5,"raw":{"value":2,"string":"2"}},{"id":197,"raw":{"value":0,"string":"0"}},{"id":198,"raw":{"value":0,"string":"0"}}]}}`
	ataPending = `{"model_name":"WDC WD40EFRX","serial_number":"WD1","smart_status":{"passed":true},"ata_smart_attributes":{"table":[
		{"id":5,"raw":{"value":2,"string":"2"}},{"id":197,"raw":{"value":8,"string":"8"}}]}}`
	ataGrown = `{"model_name":"WDC WD40EFRX","serial_number":"WD1","smart_status":{"passed":true},"ata_smart_attributes":{"table":[
		{"id":5,"raw":{"value":4,"string":"4"}}]}}`
	ataFailed  = `{"model_name":"WDC WD40EFRX","serial_number":"WD1","smart_status":{"passed":false}}`
	ataPacked  = `{"smart_status":{"passed":true},"ata_smart_attributes":{"table":[{"id":5,"raw":{"value":4295032833,"string":"1 (1 1)"}}]}}`
	asleep     = `{"smartctl":{"exit_status":2,"messages":[{"string":"Device is in STANDBY mode, exit(2)","severity":"information"}]}}`
	noSmart    = `{"smartctl":{"exit_status":4},"model_name":"Msft Virtual Disk"}`
	nvmeGood   = `{"model_name":"Samsung 980","smart_status":{"passed":true},"nvme_smart_health_information_log":{"critical_warning":0,"available_spare":100,"available_spare_threshold":10,"percentage_used":3,"media_errors":0}}`
	nvmeHot    = `{"smart_status":{"passed":false},"nvme_smart_health_information_log":{"critical_warning":2,"available_spare":100,"available_spare_threshold":10}}`
	nvmeSpare  = `{"smart_status":{"passed":false},"nvme_smart_health_information_log":{"critical_warning":1,"available_spare":4,"available_spare_threshold":10}}`
	nvmeWorn   = `{"smart_status":{"passed":true},"nvme_smart_health_information_log":{"critical_warning":0,"available_spare":90,"available_spare_threshold":10,"percentage_used":104}}`
	nvmeErrors = `{"smart_status":{"passed":true},"nvme_smart_health_information_log":{"critical_warning":0,"available_spare":90,"available_spare_threshold":10,"media_errors":5}}`
)

func smartOf(t *testing.T, text string) model.SmartctlA {
	t.Helper()
	var m model.SmartctlA
	assert.NilError(t, json.Unmarshal([]byte(text), &m))
	return m
}

func TestEvaluateSmart(t *testing.T) {
	for name, c := range map[string]struct{ smart, severity, contains string }{
		"healthy ATA":               {ataGood, "", ""},
		"failed verdict":            {ataFailed, SeverityCritical, "reports a failure"},
		"pending sectors":           {ataPending, SeverityWarning, "waiting to be replaced: 8"},
		"reallocated sectors grew":  {ataGrown, SeverityWarning, "rose from 2 to 4"},
		"packed raw value":          {ataPacked, "", ""},
		"no SMART":                  {noSmart, "", ""},
		"healthy NVMe":              {nvmeGood, "", ""},
		"hot NVMe is not a failure": {nvmeHot, SeverityWarning, "too hot"},
		"NVMe out of spare":         {nvmeSpare, SeverityCritical, "Only 4%"},
		"worn NVMe":                 {nvmeWorn, SeverityWarning, "104%"},
		"NVMe media errors":         {nvmeErrors, SeverityWarning, "rose from 0 to 5"},
	} {
		t.Run(name, func(t *testing.T) {
			severity, detail := evaluateSmart(smartOf(t, c.smart), diskCounters{Reallocated: 2})
			assert.Equal(t, severity, c.severity)
			assert.Assert(t, strings.Contains(detail, c.contains), detail)
		})
	}
}

type healthBench struct {
	*DiskHealthMonitor
	disks      []healthDisk
	smart      string
	listErr    error
	publishErr error
	events     []string
}

func newHealthBench(t *testing.T, file string) *healthBench {
	logger.LogInitConsoleOnly()
	b := &healthBench{disks: []healthDisk{{Path: "/dev/sdb", Serial: "WD1"}}}
	b.DiskHealthMonitor = &DiskHealthMonitor{
		stateFile: func() string { return file },
		list:      func() ([]healthDisk, error) { return b.disks, b.listErr },
		read:      func(string) model.SmartctlA { return smartOf(t, b.smart) },
		publish: func(_ context.Context, p map[string]string) error {
			if b.publishErr == nil {
				b.events = append(b.events, p["severity"])
			}
			return b.publishErr
		},
		now: time.Now,
	}
	return b
}

func (b *healthBench) check(smart string) { b.smart = smart; b.Check(context.Background()) }

func TestDiskHealthKeepsOneProblemPerDisk(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state.json")
	b := newHealthBench(t, file)

	b.check(ataGood)
	assert.Equal(t, len(b.events), 0)
	assert.Equal(t, len(b.Problems()), 0)

	b.check(ataPending)
	b.check(ataPending)
	assert.Equal(t, len(b.Problems()), 1)
	assert.DeepEqual(t, b.events, []string{SeverityWarning, SeverityWarning})

	// Asleep, and a failed listing, change nothing.
	b.check(asleep)
	b.listErr = errors.New("lsblk failed")
	b.check(ataPending)
	b.listErr = nil
	assert.Equal(t, len(b.Problems()), 1)
	assert.Equal(t, len(b.events), 2+1) // asleep: still the same problem

	// Worse: the same problem, and the time the problem started is kept.
	since := b.Problems()[0].Since
	b.check(ataFailed)
	assert.Equal(t, b.events[len(b.events)-1], SeverityCritical)
	assert.Equal(t, len(b.Problems()), 1)
	assert.Assert(t, b.Problems()[0].Since.Equal(since))

	// A restart does not forget the problem, also when the device name changed.
	again := newHealthBench(t, file)
	again.disks[0].Path = "/dev/sdc"
	assert.Equal(t, len(again.Problems()), 1)
	again.check(ataFailed)
	problem, checked := again.Status("WD1", "/dev/sdc")
	assert.Equal(t, problem.Device, "/dev/sdc")
	assert.Assert(t, checked != nil)

	// Replaced by another disk: closed once.
	again.events = nil
	again.disks = []healthDisk{{Path: "/dev/sdc", Serial: "NEW"}}
	again.check(ataGood)
	again.check(ataGood)
	assert.DeepEqual(t, again.events, []string{SeverityResolved})
	assert.Equal(t, len(again.Problems()), 0)
	assert.Equal(t, len(again.records), 1)
}

func TestDiskHealthRetriesFailedPublish(t *testing.T) {
	b := newHealthBench(t, filepath.Join(t.TempDir(), "state.json"))
	b.publishErr = errors.New("message bus is down")
	b.check(ataFailed)
	assert.Equal(t, len(b.Problems()), 1)
	b.publishErr = nil
	b.check(ataFailed)
	assert.DeepEqual(t, b.events, []string{SeverityCritical})
}

func TestDiskHealthIgnoresDisksWithoutSmart(t *testing.T) {
	b := newHealthBench(t, filepath.Join(t.TempDir(), "state.json"))
	b.check(noSmart)
	assert.Equal(t, len(b.events), 0)
	_, checked := b.Status("WD1", "/dev/sdb")
	assert.Assert(t, checked == nil)
}

// Without a serial number from lsblk, a disk that falls asleep is still there.
func TestDiskHealthSleepingDiskWithoutSerial(t *testing.T) {
	b := newHealthBench(t, filepath.Join(t.TempDir(), "state.json"))
	b.disks = []healthDisk{{Path: "/dev/sdb"}}
	b.check(ataFailed)
	b.check(asleep)
	assert.Equal(t, len(b.Problems()), 1)
	problem, _ := b.Status("", "/dev/sdb")
	assert.Equal(t, problem.Serial, "WD1")
}
