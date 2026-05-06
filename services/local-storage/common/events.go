package common

import (
	"fmt"
	"strconv"
	"strings"
)

const SourceID = "local-storage"

// Event name constants — mirror what CasaOS-LocalStorage emitted so that
// user-service websocket subscriptions remain compatible.
const (
	EventDiskAdded       = "local-storage:disk:added"
	EventDiskRemoved     = "local-storage:disk:removed"
	EventPartitionFormat = "local-storage:partition:format"
	EventPartitionMount  = "local-storage:partition:mount"
	EventPartitionUmount = "local-storage:partition:umount"
	EventRAIDStatus      = "local-storage:raid_status"
	EventRAIDAdd         = "local-storage:raid:add"
	EventRAIDDelete      = "local-storage:raid:delete"
	EventSMARTReport     = "local-storage:smart:report"
)

// AllEventNames is the ordered list used when registering event types with the
// message bus on startup.
var AllEventNames = []string{
	EventDiskAdded,
	EventDiskRemoved,
	EventPartitionFormat,
	EventPartitionMount,
	EventPartitionUmount,
	EventRAIDStatus,
	EventRAIDAdd,
	EventRAIDDelete,
	EventSMARTReport,
}

// PropertyNameLookupMaps maps event category → property name → udev env key.
// Rebranded from IceWhaleTech/CasaOS-LocalStorage; udev keys kept for
// compatibility with any future hotplug integration.
var PropertyNameLookupMaps = map[string]map[string]string{
	"disk": {
		fmt.Sprintf("%s:%s", SourceID, "bus"):    "ID_BUS",
		fmt.Sprintf("%s:%s", SourceID, "vendor"): "ID_VENDOR",
		fmt.Sprintf("%s:%s", SourceID, "model"):  "ID_MODEL",
		fmt.Sprintf("%s:%s", SourceID, "path"):   "DEVNAME",
		"tran":   "ID_BUS",
		"serial": "ID_SERIAL_SHORT",
	},
	"storage": {},
}

// EventPropertyDefs maps each event name to the property names it carries.
// These are sent to the message-bus during event type registration so clients
// know what fields to expect in each event payload.
var EventPropertyDefs = map[string][]string{
	EventDiskAdded:       propertyNamesFor("disk"),
	EventDiskRemoved:     propertyNamesFor("disk"),
	EventPartitionFormat: {"path", "fstype", "label", "uuid"},
	EventPartitionMount:  {"path", "target", "fstype"},
	EventPartitionUmount: {"path", "target"},
	EventRAIDStatus:      {"array", "state", "level", "active", "total"},
	EventRAIDAdd:         {"array", "path"},
	EventRAIDDelete:      {"array"},
	EventSMARTReport:     {"path", "model", "serial", "health"},
}

func propertyNamesFor(category string) []string {
	m, ok := PropertyNameLookupMaps[category]
	if !ok {
		return nil
	}
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	return names
}

// DiskProperties holds structured lsblk fields used when building event
// property maps for disk-added / disk-removed events.
type DiskProperties struct {
	Size       uint64
	Model      string
	Path       string
	Serial     string
	UUID       string
	Tran       string
	Children   []ChildProperties
}

// ChildProperties represents a partition or child block device.
type ChildProperties struct {
	FsType     string
	Path       string
	MountPoint string
	Size       string
	FSAvail    string
}

// AdditionalProperties converts a DiskProperties value into the flat
// property map attached to disk-added / disk-removed events.
// Rebranded from IceWhaleTech/CasaOS-LocalStorage AdditionalProperties().
func AdditionalProperties(d DiskProperties) map[string]string {
	props := make(map[string]string)
	props["size"] = strconv.FormatUint(d.Size, 10)
	props["model"] = d.Model
	props["path"] = d.Path
	props["serial"] = d.Serial
	props["uuid"] = d.UUID
	props["tran"] = d.Tran
	props["children:num"] = strconv.Itoa(len(d.Children))

	mountPoints := make([]string, 0, len(d.Children))
	for i, child := range d.Children {
		prefix := "children:" + strconv.Itoa(i)
		props[prefix+":fstype"] = child.FsType
		props[prefix+":path"] = child.Path
		props[prefix+":size"] = child.Size
		props[prefix+":avail"] = child.FSAvail
		mountPoints = append(mountPoints, child.MountPoint)
	}
	props["mount_point"] = strings.Join(mountPoints, ",")
	return props
}
