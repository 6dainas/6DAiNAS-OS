package route

import (
	"encoding/json"
	"fmt"
	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"strconv"
	"strings"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/external"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	message_bus "github.com/IceWhaleTech/CasaOS-UserService/codegen/message_bus"
	"github.com/IceWhaleTech/CasaOS-UserService/model"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/config"
	"github.com/IceWhaleTech/CasaOS-UserService/service"
	"go.uber.org/zap"
	"golang.org/x/net/websocket"
)

func EventListen() {
	for i := 0; i < 1000; i++ {

		messageBusUrl, err := external.GetMessageBusAddress(config.CommonInfo.RuntimePath)
		if err != nil {
			logger.Error("get message bus url error", zap.Any("err", err))
			return
		}

		wsURL := fmt.Sprintf("ws://%s/event/%s", strings.ReplaceAll(messageBusUrl, "http://", ""), "local-storage")
		wsConfig, err := websocket.NewConfig(wsURL, "http://localhost")
		if err != nil {
			logger.Error("invalid message bus websocket url", zap.Any("error", err))
			return
		}
		// The message bus only accepts local callers that present the service
		// token (#4).
		platform.SetServiceTokenHeader(wsConfig.Header, wsConfig.Location)
		ws, err := websocket.DialConfig(wsConfig)
		if err != nil {
			logger.Error("connect websocket err"+strconv.Itoa(i), zap.Any("error", err))
			time.Sleep(time.Second * 1)
			continue
		}
		defer ws.Close()

		logger.Info("subscribed to", zap.Any("url", wsURL))
		for {

			msg := make([]byte, 1024)
			n, err := ws.Read(msg)
			if err != nil {
				logger.Error("websocket read error, reconnecting", zap.Any("err", err.Error()))
				break
			}

			var event message_bus.Event

			if err := json.Unmarshal(msg[:n], &event); err != nil {
				logger.Error("err", zap.Any("err", err.Error()))
				continue
			}
			if event.Uuid == nil {
				logger.Error("event uuid is nil, skipping", zap.Any("event", event))
				continue
			}
			propertiesStr, err := json.Marshal(event.Properties)
			if err != nil {
				logger.Error("marshal error", zap.Any("err", err.Error()), zap.Any("event", event))
				continue
			}
			model := model.EventModel{
				SourceID:   event.SourceID,
				Name:       event.Name,
				Properties: string(propertiesStr),
				UUID:       *event.Uuid,
			}
			if event.Name == "local-storage:raid_status" {
				continue
			}
			service.MyService.Event().CreateEvemt(model)
			// logger.Info("info", zap.Any("写入信息1", model))
			// output, err := json.MarshalIndent(event, "", "  ")
			// if err != nil {
			// 	logger.Error("err", zap.Any("err", err.Error()))
			// }
			// logger.Info("info", zap.Any("写入信息", string(output)))
		}
	}
	logger.Error("error when try to connect to message bus")
}
