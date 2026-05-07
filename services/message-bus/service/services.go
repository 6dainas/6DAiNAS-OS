package service

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/model"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/repository"
	"go.uber.org/zap"
)

type Services struct {
	EventTypeService *EventTypeService
	EventServiceWS   *EventServiceWS

	ActionTypeService *ActionTypeService
	ActionServiceWS   *ActionServiceWS

	SocketIOService *SocketIOService

	YSKService *YSKService

	// Sprint.26 — distributed consistency components
	DedupCache    *DedupCache
	Ownership     *OwnershipRegistry
	ACKReplay     *ACKReplay
	Dispatcher    *PriorityDispatcher
}

var (
	ErrInboundChannelNotFound     = errors.New("inbound channel not found")
	ErrSubscriberChannelsNotFound = errors.New("subscriber channels not found")
	ErrAlreadySubscribed          = errors.New("already subscribed")
)

// builtinLocalStorageEventTypes seeds "local-storage" source event types so that
// user-service can subscribe via websocket before the local-storage binary is running.
// The local-storage service will re-register when it starts; GORM upserts on primary key.
var builtinLocalStorageEventTypes = []model.EventType{
	{SourceID: "local-storage", Name: "local-storage:disk:added", PropertyTypeList: []model.PropertyType{}},
	{SourceID: "local-storage", Name: "local-storage:disk:removed", PropertyTypeList: []model.PropertyType{}},
	{SourceID: "local-storage", Name: "local-storage:partition:format", PropertyTypeList: []model.PropertyType{}},
	{SourceID: "local-storage", Name: "local-storage:partition:mount", PropertyTypeList: []model.PropertyType{}},
	{SourceID: "local-storage", Name: "local-storage:partition:umount", PropertyTypeList: []model.PropertyType{}},
	{SourceID: "local-storage", Name: "local-storage:raid_status", PropertyTypeList: []model.PropertyType{}},
	{SourceID: "local-storage", Name: "local-storage:raid:add", PropertyTypeList: []model.PropertyType{}},
	{SourceID: "local-storage", Name: "local-storage:raid:delete", PropertyTypeList: []model.PropertyType{}},
	{SourceID: "local-storage", Name: "local-storage:smart:report", PropertyTypeList: []model.PropertyType{}},
}

func (s *Services) seedBuiltinEventTypes() {
	for _, et := range builtinLocalStorageEventTypes {
		if _, err := s.EventTypeService.RegisterEventType(et); err != nil {
			// Duplicate registration is expected on restart — not an error.
			logger.Info("seeding local-storage event type (may already exist)",
				zap.String("name", et.Name), zap.String("err", err.Error()))
		}
	}
	logger.Info("local-storage event types seeded in message bus")
}

func (s *Services) Start(ctx *context.Context) {
	// Seed built-in event types before starting the websocket dispatcher so that
	// user-service can subscribe to "local-storage" events on first boot.
	s.seedBuiltinEventTypes()

	go s.EventServiceWS.Start(ctx)
	go s.ActionServiceWS.Start(ctx)

	go s.SocketIOService.Start(ctx)
}

// NewServices creates and wires all message-bus services.
// dbBasePath is the directory where the ACK offsets DB will be created
// (typically the same directory as the main events DB).
func NewServices(repo *repository.Repository, dbBasePath string) Services {
	eventTypeService := NewEventTypeService(repo)
	actionTypeService := NewActionTypeService(repo)

	stopCh := make(chan struct{}) // owned by the process; never closed in normal operation
	dedupCache := NewDedupCache()
	dedupCache.Start(stopCh)

	ownership := NewOwnershipRegistry(stopCh)

	var ackReplay *ACKReplay
	if dbBasePath != "" {
		ackPath := filepath.Join(dbBasePath, "message-bus-offsets.db")
		var err error
		ackReplay, err = NewACKReplay(ackPath)
		if err != nil {
			logger.Warn("ack_replay: failed to open offsets DB (replay cursor disabled)",
				zap.String("path", ackPath),
				zap.Error(err),
			)
		}
	}

	dispatcher := NewPriorityDispatcher()
	eventServiceWS := NewEventServiceWS(eventTypeService)

	return Services{
		EventTypeService: eventTypeService,
		SocketIOService:  NewSocketIOService(),
		EventServiceWS:   eventServiceWS,

		ActionTypeService: actionTypeService,
		ActionServiceWS:   NewActionServiceWS(actionTypeService),
		YSKService:        NewYSKService(repo, eventServiceWS, eventTypeService),

		DedupCache: dedupCache,
		Ownership:  ownership,
		ACKReplay:  ackReplay,
		Dispatcher: dispatcher,
	}
}
