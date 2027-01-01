package common

import "github.com/IceWhaleTech/CasaOS/codegen/message_bus"

// EventTypeConfigBackup is the alert about configuration backups (#199), in
// the shared alert format: severity is critical or resolved, and id is the
// same for every alert about the same problem.
var EventTypeConfigBackup = message_bus.EventType{
	Name:     "casaos:config_backup",
	SourceID: SERVICENAME,
	PropertyTypeList: []message_bus.PropertyType{
		{Name: "severity"}, {Name: "title"}, {Name: "message"}, {Name: "id"},
	},
}
