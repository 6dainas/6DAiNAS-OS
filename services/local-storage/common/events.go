package common

const SourceID = "local-storage"

// EventType names for local-storage. These mirror what CasaOS-LocalStorage emits
// and what user-service subscribes to via message bus websocket.
const (
	EventDiskAdded        = "local-storage:disk:added"
	EventDiskRemoved      = "local-storage:disk:removed"
	EventPartitionFormat  = "local-storage:partition:format"
	EventPartitionMount   = "local-storage:partition:mount"
	EventPartitionUmount  = "local-storage:partition:umount"
	EventRAIDStatus       = "local-storage:raid_status"
	EventRAIDAdd          = "local-storage:raid:add"
	EventRAIDDelete       = "local-storage:raid:delete"
	EventSMARTReport      = "local-storage:smart:report"
)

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
