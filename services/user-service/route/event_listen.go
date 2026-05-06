package route

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/external"
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	message_bus "github.com/iampmpksamy/6dainas-os/services/user-service/codegen/message_bus"
	"github.com/iampmpksamy/6dainas-os/services/user-service/model"
	"github.com/iampmpksamy/6dainas-os/services/user-service/pkg/config"
	"github.com/iampmpksamy/6dainas-os/services/user-service/service"
	"go.uber.org/zap"
	"golang.org/x/net/websocket"
)

// EventListen subscribes to the local-storage source on the message bus and
// persists incoming events to the user-service SQLite database.
// It runs until ctx is cancelled (graceful shutdown) or the retry budget is exhausted.
func EventListen(ctx context.Context) {
	for i := 0; i < 1000; i++ {
		select {
		case <-ctx.Done():
			logger.Info("event listener stopping — context cancelled")
			return
		default:
		}

		messageBusUrl, err := external.GetMessageBusAddress(config.CommonInfo.RuntimePath)
		if err != nil {
			logger.Error("get message bus url error", zap.Any("err", err))
			return
		}

		wsURL := fmt.Sprintf("ws://%s/v2/message_bus/event/%s", strings.ReplaceAll(messageBusUrl, "http://", ""), "local-storage")
		ws, err := websocket.Dial(wsURL, "", "http://localhost")
		if err != nil {
			logger.Error("connect websocket err"+strconv.Itoa(i), zap.Any("error", err))
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			continue
		}
		defer ws.Close()

		logger.Info("subscribed to", zap.Any("url", wsURL))
		for {
			select {
			case <-ctx.Done():
				logger.Info("event listener stopping during read loop")
				return
			default:
			}

			msg := make([]byte, 1024)
			n, err := ws.Read(msg)
			if err != nil {
				logger.Error("websocket read error — reconnecting", zap.Any("err", err.Error()))
				break
			}

			var event message_bus.Event

			if err := json.Unmarshal(msg[:n], &event); err != nil {
				logger.Error("err", zap.Any("err", err.Error()))
				continue
			}
			propertiesStr, err := json.Marshal(event.Properties)
			if err != nil {
				logger.Error("marshal error", zap.Any("err", err.Error()), zap.Any("event", event))
				continue
			}
			m := model.EventModel{
				SourceID:   event.SourceID,
				Name:       event.Name,
				Properties: string(propertiesStr),
				UUID:       *event.Uuid,
			}
			if event.Name == "local-storage:raid_status" {
				continue
			}
			service.MyService.Event().CreateEvemt(m)
		}
	}
	logger.Error("error when try to connect to message bus")
}
