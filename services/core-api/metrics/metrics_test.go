package metrics

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/shirou/gopsutil/v3/disk"
)

func testCollector(t *testing.T) *Collector {
	t.Helper()
	sysfs := t.TempDir()
	write := func(path, content string) {
		t.Helper()
		path = filepath.Join(sysfs, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := func(target, name string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(sysfs, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(sysfs, target), filepath.Join(sysfs, name)); err != nil {
			t.Fatal(err)
		}
	}
	write("devices/pci/sda/size", "2000\n")
	write("devices/pci/sda/device/model", "Disk \"A\"  \n")
	write("devices/pci/sda/queue/rotational", "1\n")
	write("devices/pci/sdb/size", "0\n")
	write("devices/virtual/block/loop0/size", "8\n")
	link("devices/pci/sda", "block/sda")
	link("devices/pci/sdb", "block/sdb")
	link("devices/virtual/block/loop0", "block/loop0")

	c := NewCollector("1.2.3", func() map[string]bool { return map[string]bool{"gateway": true, "core-api": false} }, func() int { return 47 })
	c.sysfs = sysfs
	c.partitions = func() ([]disk.PartitionStat, error) {
		return []disk.PartitionStat{
			{Device: "/dev/null", Mountpoint: "/media/alice private", Fstype: "ext4"},
			{Device: "/dev/null", Mountpoint: "/DATA/alice", Fstype: "ext4"}, // mounted twice
			{Device: "/dev/mapper/bobs-secret-volume", Mountpoint: "/mnt/bob", Fstype: "ext4"},
			{Device: "tank/home/carol", Mountpoint: "/mnt/carol", Fstype: "zfs"},
		}, nil
	}
	c.usage = func(string) (*disk.UsageStat, error) { return &disk.UsageStat{Total: 100, Free: 40}, nil }
	c.smart = newSmartReader(func(string) (smartReport, bool) {
		failing := false
		return smartReport{passed: &failing, temperature: 38}, true
	})
	return c
}

func TestCollect(t *testing.T) {
	out := string(testCollector(t).Collect())
	for _, want := range []string{
		`sixdainas_info{version="1.2.3"} 1`,
		`sixdainas_cpu_temperature_celsius 47`,
		`sixdainas_filesystem_size_bytes{device="root",role="system"} 100`,
		`sixdainas_filesystem_available_bytes{device="null",role="storage"} 40`,
		`sixdainas_disk_size_bytes{device="sda",model="Disk \"A\""} 1.024e+06`,
		`sixdainas_disk_healthy{device="sda"} 0`,
		`sixdainas_disk_temperature_celsius{device="sda"} 38`,
		`sixdainas_service_up{service="core-api"} 0`,
		`sixdainas_service_up{service="gateway"} 1`,
		`# TYPE sixdainas_cpu_seconds_total counter`,
		`# TYPE sixdainas_network_receive_bytes_total counter`,
	} {
		if !strings.Contains(out, want+"\n") {
			t.Errorf("missing %s", want)
		}
	}
	// Names people chose must not appear, nor anything that isn't a real disk.
	for _, secret := range []string{"alice", "bob", "carol", "/media", "/mnt", "sdb", "loop0"} {
		if strings.Contains(out, secret) {
			t.Errorf("the output contains %q", secret)
		}
	}
	line := regexp.MustCompile(`^(# (HELP|TYPE) .+|[a-z_]+(\{([a-z]+="([^"\\]|\\.)*",?)+\})? [0-9.e+-]+)$`)
	seen := map[string]bool{}
	for _, l := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if !line.MatchString(l) {
			t.Errorf("not in the Prometheus format: %q", l)
		}
		series := l[:strings.LastIndex(l, " ")]
		if !strings.HasPrefix(l, "#") && seen[series] {
			t.Errorf("sent twice: %s", series)
		}
		seen[series] = true
	}
	if t.Failed() {
		t.Log(out)
	}
}

func TestHandlerNeedsTheToken(t *testing.T) {
	logger.LogInitConsoleOnly()
	store := NewStore(filepath.Join(t.TempDir(), "metrics.json"))
	handler := Handler(store, testCollector(t))
	expect := func(step, method, authorization string, want int) {
		t.Helper()
		r := httptest.NewRequest(method, Path, nil)
		r.Header.Set("Authorization", authorization)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Errorf("%s: status %d, want %d", step, rec.Code, want)
		}
		if served := strings.Contains(rec.Body.String(), "sixdainas_"); served != (want == http.StatusOK && method == http.MethodGet) {
			t.Errorf("%s: metrics served: %v", step, served)
		}
	}

	expect("off by default", "GET", "Bearer x", http.StatusNotFound)
	first, err := store.SetEnabled(true)
	if err != nil || first == "" {
		t.Fatalf("no token when turned on: %v", err)
	}
	expect("the token", "GET", "Bearer "+first, http.StatusOK)
	expect("HEAD", "HEAD", "Bearer "+first, http.StatusOK)
	expect("read-only", "POST", "Bearer "+first, http.StatusMethodNotAllowed)
	expect("no token", "GET", "", http.StatusUnauthorized)
	expect("empty token", "GET", "Bearer ", http.StatusUnauthorized)
	expect("wrong token", "GET", "Bearer x", http.StatusUnauthorized)
	expect("no scheme", "GET", first, http.StatusUnauthorized)

	second, err := store.ReplaceToken()
	if err != nil {
		t.Fatal(err)
	}
	expect("the replaced token", "GET", "Bearer "+first, http.StatusUnauthorized)
	expect("the new token", "GET", "Bearer "+second, http.StatusOK)

	data, err := os.ReadFile(store.path)
	if err != nil || strings.Contains(string(data), second) {
		t.Errorf("the token itself is stored (%v)", err)
	}
	if info, err := os.Stat(store.path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("settings file: %v %v", info, err)
	}

	if _, err := store.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	expect("turned off", "GET", "Bearer "+second, http.StatusNotFound)
	if again, err := store.SetEnabled(true); err != nil || again != "" {
		t.Errorf("turning on again must keep the token: %q, %v", again, err)
	}
	expect("turned on again", "GET", "Bearer "+second, http.StatusOK)

	if err := os.WriteFile(store.path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	expect("damaged settings", "GET", "Bearer "+second, http.StatusNotFound)
	if _, err := store.ReplaceToken(); err == nil {
		t.Error("damaged settings were overwritten")
	}
}

func TestSmartKeepsTheLastVerdict(t *testing.T) {
	healthy := true
	answers := []smartReport{{passed: &healthy, temperature: 30}, {}}
	asked := 0
	reader := newSmartReader(func(string) (smartReport, bool) {
		asked++
		return answers[min(asked, len(answers))-1], true
	})
	disks := []physicalDisk{{name: "sda"}}
	if r := reader.read(disks)["sda"]; r.passed == nil || r.temperature != 30 {
		t.Fatalf("first answer: %+v", r)
	}
	reader.read(disks)
	if asked != 1 {
		t.Errorf("asked %d times, want 1", asked)
	}
	// Later the disk sleeps: the verdict stands, the temperature is unknown.
	reader.entries["sda\x00"].askedAt = time.Now().Add(-smartInterval)
	if r := reader.read(disks)["sda"]; asked != 2 || r.passed == nil || !*r.passed || r.temperature != 0 {
		t.Errorf("sleeping disk: %+v after %d questions", r, asked)
	}
	// Another disk under the same name starts afresh.
	if r := reader.read([]physicalDisk{{name: "sda", model: "other"}})["sda"]; r.passed != nil {
		t.Errorf("new disk got the old verdict: %+v", r)
	}
}

func TestParseSmart(t *testing.T) {
	if r, ok := parseSmart([]byte(`{"smart_status":{"passed":false},"temperature":{"current":41}}`)); !ok || r.passed == nil || *r.passed || r.temperature != 41 {
		t.Errorf("failing disk: %+v %v", r, ok)
	}
	if r, ok := parseSmart([]byte(`{"smartctl":{"exit_status":2}}`)); !ok || r.passed != nil {
		t.Errorf("no verdict: %+v %v", r, ok)
	}
	if _, ok := parseSmart(nil); ok {
		t.Error("no output counts as an answer")
	}
}

func TestCollectWithoutPartitions(t *testing.T) {
	c := testCollector(t)
	c.partitions = func() ([]disk.PartitionStat, error) { return nil, errors.New("no") }
	if out := string(c.Collect()); !strings.Contains(out, `{device="root",role="system"} 40`) {
		t.Errorf("system disk space is missing:\n%s", out)
	}
}
