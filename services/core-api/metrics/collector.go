package metrics

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/shirou/gopsutil/v3/net"
)

// Collector gathers the metrics.
//
// Labels must never hold anything a person chose: mount points, volume
// labels, share names and network mounts can contain people's names, so
// file systems and disks are named by their kernel device only.
type Collector struct {
	version        string
	services       func() map[string]bool
	cpuTemperature func() int

	sysfs      string
	partitions func() ([]disk.PartitionStat, error)
	usage      func(path string) (*disk.UsageStat, error)
	smart      *smartReader
}

// NewCollector takes the facts that other parts of core-api already know:
// which services run, and the CPU temperature in °C (0 if unknown).
func NewCollector(version string, services func() map[string]bool, cpuTemperature func() int) *Collector {
	return &Collector{
		version:        version,
		services:       services,
		cpuTemperature: cpuTemperature,
		sysfs:          "/sys",
		partitions:     func() ([]disk.PartitionStat, error) { return disk.Partitions(false) },
		usage:          disk.Usage,
		smart:          newSmartReader(runSmartctl),
	}
}

// Collect returns all metrics in the Prometheus text format. What the
// hardware doesn't report is left out rather than sent as 0.
func (c *Collector) Collect() []byte {
	var out output
	// Metric names can't start with a digit, hence "sixdainas".
	out.family("sixdainas_info", "gauge", "Installed 6DAiNAS-OS version.")
	out.sample(1, "version", c.version)
	c.collectSystem(&out)
	c.collectFilesystems(&out)
	c.collectDisks(&out)
	c.collectNetwork(&out)

	out.family("sixdainas_service_up", "gauge", "Whether the 6DAiNAS service runs (1) or not (0).")
	services := c.services()
	names := make([]string, 0, len(services))
	for name := range services {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		out.sample(boolValue(services[name]), "service", name)
	}
	return out.Bytes()
}

func (c *Collector) collectSystem(out *output) {
	if times, err := cpu.Times(false); err == nil && len(times) > 0 {
		t := times[0]
		out.family("sixdainas_cpu_seconds_total", "counter", "CPU time of all cores by mode, in seconds.")
		for _, mode := range []struct {
			name    string
			seconds float64
		}{
			{"user", t.User}, {"nice", t.Nice}, {"system", t.System}, {"idle", t.Idle},
			{"iowait", t.Iowait}, {"irq", t.Irq}, {"softirq", t.Softirq}, {"steal", t.Steal},
		} {
			out.sample(mode.seconds, "mode", mode.name)
		}
	}
	if celsius := c.cpuTemperature(); celsius > 0 {
		out.family("sixdainas_cpu_temperature_celsius", "gauge", "CPU temperature.")
		out.sample(float64(celsius))
	}
	if memory, err := mem.VirtualMemory(); err == nil {
		out.family("sixdainas_memory_total_bytes", "gauge", "Installed memory.")
		out.sample(float64(memory.Total))
		out.family("sixdainas_memory_available_bytes", "gauge", "Memory that programs can still get.")
		out.sample(float64(memory.Available))
	}
}

func (c *Collector) collectFilesystems(out *output) {
	type filesystem struct{ device, role, mountpoint string }
	// The system comes first and is always there, even if its device has no
	// name of its own (ZFS, overlay).
	found := []filesystem{{device: "root", role: "system", mountpoint: "/"}}
	index := map[string]int{}
	partitions, _ := c.partitions()
	for _, p := range partitions {
		if p.Mountpoint == "/" {
			if device := deviceName(p.Device); device != "" {
				found[0].device = device
				index[device] = 0
			}
		}
	}
	for _, p := range partitions {
		if p.Mountpoint == "/" || p.Fstype == "squashfs" || p.Fstype == "iso9660" {
			continue
		}
		device := deviceName(p.Device)
		if device == "" {
			continue
		}
		boot := p.Mountpoint == "/boot" || strings.HasPrefix(p.Mountpoint, "/boot/")
		// A device can be mounted more than once (bind mounts, subvolumes).
		if i, seen := index[device]; seen {
			if boot && found[i].role == "storage" {
				found[i].role = "boot"
			}
			continue
		}
		role := "storage"
		if boot {
			role = "boot"
		}
		index[device] = len(found)
		found = append(found, filesystem{device, role, p.Mountpoint})
	}

	usages := make([]*disk.UsageStat, len(found))
	for i, fs := range found {
		if usage, err := c.usage(fs.mountpoint); err == nil {
			usages[i] = usage
		}
	}
	out.family("sixdainas_filesystem_size_bytes", "gauge", "Size of the file system.")
	for i, fs := range found {
		if usages[i] != nil {
			out.sample(float64(usages[i].Total), "device", fs.device, "role", fs.role)
		}
	}
	out.family("sixdainas_filesystem_available_bytes", "gauge", "Free space that programs can use.")
	for i, fs := range found {
		if usages[i] != nil {
			out.sample(float64(usages[i].Free), "device", fs.device, "role", fs.role)
		}
	}
}

// deviceName returns the kernel's name of a mounted device, such as sda1, or
// "" if it has none. Links like /dev/mapper/<name> are followed, because
// that name was chosen by a person.
func deviceName(device string) string {
	real, err := filepath.EvalSymlinks(device)
	if err != nil || filepath.Dir(real) != "/dev" {
		return ""
	}
	return filepath.Base(real)
}

func (c *Collector) collectDisks(out *output) {
	disks := c.disks()
	reports := c.smart.read(disks)

	out.family("sixdainas_disk_size_bytes", "gauge", "Size of the disk.")
	for _, d := range disks {
		out.sample(float64(d.size), "device", d.name, "model", d.model)
	}
	out.family("sixdainas_disk_healthy", "gauge", "The disk's own SMART verdict: passed (1) or failing (0). Missing if the disk gives none.")
	for _, d := range disks {
		if passed := reports[d.name].passed; passed != nil {
			out.sample(boolValue(*passed), "device", d.name)
		}
	}
	out.family("sixdainas_disk_temperature_celsius", "gauge", "Disk temperature. Missing while the disk sleeps.")
	for _, d := range disks {
		if celsius := reports[d.name].temperature; celsius > 0 {
			out.sample(float64(celsius), "device", d.name)
		}
	}
}

type physicalDisk struct {
	name, model string
	size        uint64
	rotational  bool
}

// disks lists the physical disks: not loop devices, RAID or LVM volumes,
// optical drives, empty card readers, or the boot areas of eMMC chips.
func (c *Collector) disks() []physicalDisk {
	dir := filepath.Join(c.sysfs, "block")
	entries, _ := os.ReadDir(dir)
	var disks []physicalDisk
	for _, entry := range entries {
		name := entry.Name()
		if isVirtual(filepath.Join(dir, name)) || strings.HasPrefix(name, "sr") ||
			strings.HasPrefix(name, "mmcblk") && (strings.Contains(name, "boot") || strings.Contains(name, "rpmb")) {
			continue
		}
		read := func(file string) string {
			data, _ := os.ReadFile(filepath.Join(dir, name, file))
			return strings.TrimSpace(string(data))
		}
		sectors, err := strconv.ParseUint(read("size"), 10, 64) // always in units of 512 bytes
		if err != nil || sectors == 0 {
			continue
		}
		disks = append(disks, physicalDisk{
			name: name, model: read("device/model"), size: sectors * 512, rotational: read("queue/rotational") == "1",
		})
	}
	return disks
}

func (c *Collector) collectNetwork(out *output) {
	counters, err := net.IOCounters(true)
	if err != nil {
		return
	}
	physical := counters[:0]
	for _, counter := range counters {
		// Only real network cards: an app's bridge would count its
		// traffic a second time.
		path := filepath.Join(c.sysfs, "class", "net", counter.Name)
		if _, err := os.Lstat(path); err == nil && !isVirtual(path) {
			physical = append(physical, counter)
		}
	}
	out.family("sixdainas_network_receive_bytes_total", "counter", "Bytes received by the network card.")
	for _, counter := range physical {
		out.sample(float64(counter.BytesRecv), "interface", counter.Name)
	}
	out.family("sixdainas_network_transmit_bytes_total", "counter", "Bytes sent by the network card.")
	for _, counter := range physical {
		out.sample(float64(counter.BytesSent), "interface", counter.Name)
	}
}

// isVirtual reports whether a device link in sysfs leads to a device that
// the kernel made up.
func isVirtual(link string) bool {
	target, err := os.Readlink(link)
	return err == nil && strings.Contains(target, "/virtual/")
}

func boolValue(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// output writes the Prometheus text format.
type output struct {
	bytes.Buffer
	name string
}

func (o *output) family(name, kind, help string) {
	o.name = name
	fmt.Fprintf(o, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, kind)
}

var labelEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

// sample adds a value to the current family; labels are name, value pairs.
func (o *output) sample(value float64, labels ...string) {
	o.WriteString(o.name)
	for i := 0; i < len(labels); i += 2 {
		separator := ","
		if i == 0 {
			separator = "{"
		}
		fmt.Fprintf(o, `%s%s="%s"`, separator, labels[i], labelEscaper.Replace(strings.ToValidUTF8(labels[i+1], "")))
	}
	if len(labels) > 0 {
		o.WriteString("}")
	}
	o.WriteString(" " + strconv.FormatFloat(value, 'g', -1, 64) + "\n")
}
