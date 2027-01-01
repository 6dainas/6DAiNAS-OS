package metrics

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	exec2 "github.com/IceWhaleTech/CasaOS-Common/utils/exec"
)

const (
	smartTimeout = 10 * time.Second
	// smartWait is how long a request waits for disks that answer slowly.
	// Prometheus gives up after 10 s; later requests get the answer.
	smartWait = 4 * time.Second

	smartInterval = 5 * time.Minute
	// Asking more often can keep some hard disks from going to sleep.
	smartIntervalRotational = 30 * time.Minute
)

// smartReport is what a disk says about itself. passed is nil if it gave no
// verdict, and temperature 0 if it gave none.
type smartReport struct {
	passed      *bool
	temperature int
}

type smartEntry struct {
	report  smartReport
	askedAt time.Time
	busy    chan struct{} // closed when the running query ends; nil if none runs
}

// smartReader asks disks for their SMART data and remembers the answers.
type smartReader struct {
	query func(device string) (smartReport, bool)

	mu      sync.Mutex
	entries map[string]*smartEntry
}

func newSmartReader(query func(string) (smartReport, bool)) *smartReader {
	return &smartReader{query: query, entries: map[string]*smartEntry{}}
}

// read returns the latest report of each disk, after asking those whose
// report is old.
func (s *smartReader) read(disks []physicalDisk) map[string]smartReport {
	s.mu.Lock()
	var running []chan struct{}
	present := make(map[string]bool, len(disks))
	for _, d := range disks {
		// A different disk can get the name of a removed one.
		key := d.name + "\x00" + d.model
		present[key] = true
		entry := s.entries[key]
		if entry == nil {
			entry = &smartEntry{}
			s.entries[key] = entry
		}
		interval := smartInterval
		if d.rotational {
			interval = smartIntervalRotational
		}
		if entry.busy == nil && time.Since(entry.askedAt) >= interval {
			entry.busy = make(chan struct{})
			go s.refresh(entry, d.name)
		}
		if entry.busy != nil {
			running = append(running, entry.busy)
		}
	}
	for key := range s.entries {
		if !present[key] {
			delete(s.entries, key)
		}
	}
	s.mu.Unlock()

	timeout := time.NewTimer(smartWait)
	defer timeout.Stop()
wait:
	for _, done := range running {
		select {
		case <-done:
		case <-timeout.C:
			break wait
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	reports := make(map[string]smartReport, len(disks))
	for _, d := range disks {
		if entry := s.entries[d.name+"\x00"+d.model]; entry != nil {
			reports[d.name] = entry.report
		}
	}
	return reports
}

func (s *smartReader) refresh(entry *smartEntry, device string) {
	report, ok := s.query(device)
	s.mu.Lock()
	defer s.mu.Unlock()
	// A sleeping disk isn't woken and gives no verdict: the last one stands.
	if !ok || report.passed == nil {
		report.passed = entry.report.passed
	}
	entry.report, entry.askedAt = report, time.Now()
	close(entry.busy)
	entry.busy = nil
}

// runSmartctl asks one disk, without waking it if it sleeps. ok is false if
// smartctl is missing or its answer can't be read.
func runSmartctl(device string) (report smartReport, ok bool) {
	ctx, cancel := context.WithTimeout(context.Background(), smartTimeout)
	defer cancel()
	// The exit code is a set of flags that is also non-zero for a failing
	// disk, so only the output counts.
	data, _ := exec2.CommandContext(ctx, "smartctl", "-i", "-H", "-A", "-n", "standby", "-j", "/dev/"+device).Output()
	return parseSmart(data)
}

func parseSmart(data []byte) (report smartReport, ok bool) {
	var answer struct {
		Status struct {
			Passed *bool `json:"passed"`
		} `json:"smart_status"`
		Temperature struct {
			Current int `json:"current"`
		} `json:"temperature"`
	}
	if err := json.Unmarshal(data, &answer); err != nil {
		return smartReport{}, false
	}
	return smartReport{passed: answer.Status.Passed, temperature: answer.Temperature.Current}, true
}
