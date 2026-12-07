package route

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/external"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	message_bus "github.com/IceWhaleTech/CasaOS-UserService/codegen/message_bus"
	"github.com/IceWhaleTech/CasaOS-UserService/model"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/config"
	"github.com/IceWhaleTech/CasaOS-UserService/service"
	"go.uber.org/zap"
	"golang.org/x/net/websocket"
)

// eventListenBackoff spaces out reconnects to the message bus. A connection
// that stayed up for a while resets it.
var eventListenBackoff = platform.Backoff{Initial: time.Second, Max: 30 * time.Second}

// EventListen subscribes to the message bus's local-storage events and stores
// them, until ctx ends. It reconnects with backoff for as long as the service
// runs (#34): it used to give up after 1000 attempts, keep every failed
// connection open (a defer inside the loop), and read 1 KB at a time, so
// larger events were cut and dropped.
func EventListen(ctx context.Context) {
	wait := eventListenBackoff.Initial
	for ctx.Err() == nil {
		started := time.Now()
		err := listenOnce(ctx, storeEvent)
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) > eventListenBackoff.Max {
			wait = eventListenBackoff.Initial
		}
		logger.Error("message bus event subscription ended, reconnecting", zap.Error(err), zap.Duration("retry_in", wait))

		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
		if wait *= 2; wait > eventListenBackoff.Max {
			wait = eventListenBackoff.Max
		}
	}
}

// listenOnce makes one websocket connection to the message bus and passes
// every complete message to handle until the connection fails or ctx ends.
// The connection is always closed before it returns.
func listenOnce(ctx context.Context, handle func(msg []byte)) error {
	messageBusURL, err := external.GetMessageBusAddress(config.CommonInfo.RuntimePath)
	if err != nil {
		return fmt.Errorf("get message bus address: %w", err)
	}

	wsURL := fmt.Sprintf("ws://%s/event/%s", strings.ReplaceAll(messageBusURL, "http://", ""), "local-storage")
	wsConfig, err := websocket.NewConfig(wsURL, "http://localhost")
	if err != nil {
		return fmt.Errorf("invalid message bus websocket url: %w", err)
	}
	// The message bus only accepts local callers that present the service
	// token (#4).
	platform.SetServiceTokenHeader(wsConfig.Header, wsConfig.Location)
	ws, err := wsConfig.DialContext(ctx)
	if err != nil {
		return fmt.Errorf("connect to %s: %w", wsURL, err)
	}
	defer ws.Close()
	// Unblock the read below when the service stops.
	stop := context.AfterFunc(ctx, func() { ws.Close() })
	defer stop()

	logger.Info("subscribed to", zap.Any("url", wsURL))
	for {
		// Message.Receive returns one whole websocket message, however
		// large; ws.Read returned at most one buffer's worth.
		var msg []byte
		if err := websocket.Message.Receive(ws, &msg); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("read: %w", err)
		}
		handle(msg)
	}
}

// storeEvent saves one message-bus event, as the old loop body did.
func storeEvent(msg []byte) {
	var event message_bus.Event
	if err := json.Unmarshal(msg, &event); err != nil {
		logger.Error("invalid event from message bus", zap.Error(err))
		return
	}
	if event.Uuid == nil {
		logger.Error("event uuid is nil, skipping", zap.Any("event", event))
		return
	}
	propertiesStr, err := json.Marshal(event.Properties)
	if err != nil {
		logger.Error("marshal error", zap.Any("err", err.Error()), zap.Any("event", event))
		return
	}
	if event.Name == "local-storage:raid_status" {
		return
	}
	if _, err := service.MyService.Event().CreateEvemt(model.EventModel{
		SourceID:   event.SourceID,
		Name:       event.Name,
		Properties: string(propertiesStr),
		UUID:       *event.Uuid,
	}); err != nil {
		logger.Error("failed to store event", zap.Error(err), zap.String("uuid", *event.Uuid))
	}
}
