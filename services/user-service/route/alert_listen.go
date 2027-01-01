package route

import (
	"context"
	"encoding/json"
	"net/url"
	"sync"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	message_bus "github.com/IceWhaleTech/CasaOS-UserService/codegen/message_bus"
	"github.com/IceWhaleTech/CasaOS-UserService/model"
	"github.com/IceWhaleTech/CasaOS-UserService/service"
	"github.com/IceWhaleTech/CasaOS-UserService/service/alerts"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// alertEvents are the message-bus events that carry an alert in the format
// of the alerts package, by source. To send a new kind of alert by webhook
// and email, publish it in that format and add it here.
var alertEvents = map[string]alertEvent{
	// Not stored: the UI reads the health of disks (#196) and of RAID and
	// pools (#202) from storage-service.
	"local-storage:disk_health": {source: "local-storage"},
	"local-storage:pool_health": {source: "local-storage"},
	"casaos:config_backup":      {source: "casaos", store: true}, // #199
}

type alertEvent struct {
	source string
	// store keeps the open problem in the events the Alerts page shows.
	store bool
}

// isAlertEvent reports whether name is handled by AlertListen.
func isAlertEvent(name string) bool {
	_, ok := alertEvents[name]
	return ok
}

// AlertListen passes alerts from the message bus to n until ctx ends. Every
// event has its own subscription by name, because the bus refuses a name
// that isn't registered yet and, asked for all events of a source, leaves
// out those registered later.
func AlertListen(ctx context.Context, n *alerts.Notifier) {
	var wg sync.WaitGroup
	for name, event := range alertEvents {
		wg.Add(1)
		go func() {
			defer wg.Done()
			listen(ctx, event.source+"?names="+url.QueryEscape(name), func(msg []byte) { forwardAlert(msg, n) })
		}()
	}
	wg.Wait()
}

func forwardAlert(msg []byte, n *alerts.Notifier) {
	var event message_bus.Event
	if err := json.Unmarshal(msg, &event); err != nil {
		logger.Error("invalid event from message bus", zap.Error(err))
		return
	}
	alert, err := alerts.FromEvent(event.Name, event.Properties)
	if err != nil {
		logger.Error("ignoring an alert that can't be read", zap.String("event", event.Name), zap.Error(err))
		return
	}
	n.Handle(alert)
	if alertEvents[event.Name].store {
		storeAlert(event, alert)
	}
}

// storeAlert keeps one stored event per open problem: a repeat replaces it
// and "resolved" removes it.
func storeAlert(event message_bus.Event, alert alerts.Alert) {
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte(alert.Key)).String()
	events := service.MyService.Event()
	err := events.DeleteEvent(id)
	if err == nil && alert.Severity != alerts.Resolved {
		var properties []byte
		if properties, err = json.Marshal(alert.StoredProperties()); err == nil {
			_, err = events.CreateEvemt(model.EventModel{
				SourceID: event.SourceID, Name: event.Name, Properties: string(properties), UUID: id,
			})
		}
	}
	if err != nil {
		logger.Error("failed to store an alert", zap.String("event", event.Name), zap.Error(err))
	}
}
