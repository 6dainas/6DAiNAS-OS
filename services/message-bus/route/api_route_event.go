package route

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils"
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/codegen"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/common"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/model"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/route/adapter/in"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/route/adapter/out"
	"github.com/gobwas/ws"
	"github.com/gobwas/ws/wsutil"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"go.uber.org/zap"
)

func (r *APIRoute) GetEventTypes(ctx echo.Context) error {
	eventTypes, err := r.services.EventTypeService.GetEventTypes()
	if err != nil {
		message := err.Error()
		return ctx.JSON(http.StatusInternalServerError, codegen.ResponseInternalServerError{Message: &message})
	}

	results := make([]codegen.EventType, 0)
	for _, eventType := range eventTypes {
		results = append(results, out.EventTypeAdapter(eventType))
	}
	return ctx.JSON(http.StatusOK, struct {
		Success int                  `json:"success"`
		Data    []codegen.EventType  `json:"data"`
		Message string               `json:"message"`
	}{Success: 0, Data: results, Message: "ok"})
}

func (r *APIRoute) RegisterEventTypes(ctx echo.Context) error {
	var eventTypes []codegen.EventType
	if err := ctx.Bind(&eventTypes); err != nil {
		message := err.Error()
		return ctx.JSON(http.StatusBadRequest, codegen.ResponseBadRequest{Message: &message})
	}

	for _, eventType := range eventTypes {
		if _, err := r.services.EventTypeService.RegisterEventType(in.EventTypeAdapter(eventType)); err != nil {
			message := err.Error()
			return ctx.JSON(http.StatusBadRequest, codegen.ResponseBadRequest{Message: &message})
		}
	}
	return ctx.JSON(http.StatusOK, codegen.ResponseOK{})
}

func (r *APIRoute) GetEventTypesBySourceID(ctx echo.Context, sourceID codegen.SourceID) error {
	results, err := r.services.EventTypeService.GetEventTypesBySourceID(sourceID)
	if err != nil {
		message := err.Error()
		return ctx.JSON(http.StatusBadRequest, codegen.ResponseBadRequest{Message: &message})
	}
	return ctx.JSON(http.StatusOK, results)
}

func (r *APIRoute) GetEventType(ctx echo.Context, sourceID codegen.SourceID, name codegen.EventName) error {
	result, err := r.services.EventTypeService.GetEventType(sourceID, name)
	if err != nil {
		message := err.Error()
		return ctx.JSON(http.StatusNotFound, codegen.ResponseNotFound{Message: &message})
	}
	if result == nil {
		return ctx.JSON(http.StatusNotFound, codegen.ResponseNotFound{Message: utils.Ptr("not found")})
	}
	return ctx.JSON(http.StatusOK, result)
}

func (r *APIRoute) PublishEvent(ctx echo.Context, sourceID codegen.SourceID, name codegen.EventName) error {
	body, err := io.ReadAll(ctx.Request().Body)
	if err != nil {
		message := err.Error()
		return ctx.JSON(http.StatusBadRequest, codegen.ResponseBadRequest{Message: &message})
	}

	var properties map[string]string
	if err = json.Unmarshal(body, &properties); err != nil {
		message := err.Error()
		return ctx.JSON(http.StatusBadRequest, codegen.ResponseBadRequest{Message: &message})
	}

	uuidStr := uuid.New().String()
	event := in.EventAdapter(codegen.Event{
		SourceID:   sourceID,
		Name:       name,
		Properties: properties,
		Timestamp:  utils.Ptr(time.Now()),
		Uuid:       &uuidStr,
	})

	go r.services.SocketIOService.Publish(event)
	go r.services.EventServiceWS.Publish(event)

	return ctx.JSON(http.StatusOK, out.EventAdapter(event))
}

// SubscribeEventWS upgrades the HTTP connection to a WebSocket and streams
// events matching sourceID to the client.
//
// Critical ordering constraint
// ─────────────────────────────
// ws.UpgradeHTTP hijacks the underlying TCP connection, making Echo's response
// writer invalid for further use.  All validation and channel setup MUST happen
// before the upgrade so that proper HTTP error codes can still be returned.
// After a successful upgrade, returning c.JSON(...) or any other Echo response
// write is strictly forbidden — it corrupts the websocket stream and produces
// "http: wrote more than the declared Content-Length".
func (r *APIRoute) SubscribeEventWS(c echo.Context, sourceID codegen.SourceID, params codegen.SubscribeEventWSParams) error {

	// ── Step 1: resolve event names (pre-upgrade — HTTP 4xx still possible) ────
	var eventNames []string
	if params.Names != nil {
		for _, eventName := range *params.Names {
			eventType, err := r.services.EventTypeService.GetEventType(sourceID, eventName)
			if err != nil {
				message := err.Error()
				return c.JSON(http.StatusBadRequest, codegen.ResponseBadRequest{Message: &message})
			}
			if eventType == nil {
				message := fmt.Sprintf("event type %q of source %q not found", eventName, sourceID)
				return c.JSON(http.StatusBadRequest, codegen.ResponseBadRequest{Message: &message})
			}
			eventNames = append(eventNames, eventName)
		}
	} else {
		eventTypes, err := r.services.EventTypeService.GetEventTypesBySourceID(sourceID)
		if err != nil || len(eventTypes) == 0 {
			if err != nil {
				message := err.Error()
				return c.JSON(http.StatusBadRequest, codegen.ResponseBadRequest{Message: &message})
			}
			message := fmt.Sprintf("no event types registered for source %q — register them first via POST /v2/message_bus/event_type", sourceID)
			return c.JSON(http.StatusBadRequest, codegen.ResponseBadRequest{Message: &message})
		}
		for _, et := range eventTypes {
			eventNames = append(eventNames, et.Name)
		}
	}

	// ── Step 2: subscribe to channels (pre-upgrade — HTTP 5xx still possible) ──
	channel, err := r.services.EventServiceWS.Subscribe(sourceID, eventNames)
	if err != nil {
		message := err.Error()
		return c.JSON(http.StatusInternalServerError, codegen.ResponseInternalServerError{Message: &message})
	}

	// ── Step 3: upgrade — connection is hijacked beyond this point ─────────────
	// DO NOT call c.JSON(), c.String(), c.Blob(), c.Response().WriteHeader(),
	// or any Echo/net-http response write after this line succeeds.
	logger.Info("websocket upgrade starting",
		zap.String("source_id", string(sourceID)),
		zap.String("remote", c.Request().RemoteAddr),
		zap.Int("event_names", len(eventNames)),
	)

	conn, _, _, err := ws.UpgradeHTTP(c.Request(), c.Response())
	if err != nil {
		// The gobwas/ws library already wrote its own error response (e.g. 400).
		// Writing anything else would corrupt the already-sent response.
		// Unsubscribe the channel we reserved and return nil so Echo does not
		// attempt any further response writes.
		logger.Error("websocket upgrade failed — channel released",
			zap.String("source_id", string(sourceID)),
			zap.Error(err),
		)
		for _, name := range eventNames {
			_ = r.services.EventServiceWS.Unsubscribe(sourceID, name, channel)
		}
		return nil // must NOT be c.JSON(...)
	}

	logger.Info("websocket upgrade succeeded",
		zap.String("source_id", string(sourceID)),
		zap.String("remote", conn.RemoteAddr().String()),
	)

	// ── Step 4: stream events from channel to client ───────────────────────────
	go func(conn net.Conn, channel chan model.Event, eventNames []string) {
		// Unsubscribe before closing the channel so the dispatcher removes the
		// reference before we signal closure, minimising the send-to-closed-chan race.
		defer func(names []string) {
			for _, name := range names {
				if err := r.services.EventServiceWS.Unsubscribe(sourceID, name, channel); err != nil {
					logger.Error("error unsubscribing from event type via websocket",
						zap.Error(err),
						zap.String("source_id", string(sourceID)),
						zap.String("name", name),
					)
				}
			}
		}(eventNames)
		defer conn.Close()

		logger.Info("websocket event stream active",
			zap.String("source_id", string(sourceID)),
			zap.String("remote", conn.RemoteAddr().String()),
		)

		for {
			event, ok := <-channel
			if !ok {
				logger.Info("websocket channel closed — disconnecting client",
					zap.String("source_id", string(sourceID)),
				)
				return
			}

			// Heartbeat → ping frame (keeps the connection alive)
			if event.SourceID == common.MessageBusSourceID && event.Name == common.MessageBusHeartbeatName {
				_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := wsutil.WriteServerMessage(conn, ws.OpPing, []byte{}); err != nil {
					logger.Warn("websocket ping failed — disconnecting",
						zap.String("source_id", string(sourceID)),
						zap.Error(err),
					)
					return
				}
				continue
			}

			message, err := json.Marshal(out.EventAdapter(event))
			if err != nil {
				logger.Error("failed to marshal event for websocket",
					zap.String("source_id", string(sourceID)),
					zap.Error(err),
				)
				continue
			}

			logger.Info("sending event via websocket",
				zap.String("source_id", string(sourceID)),
				zap.String("remote", conn.RemoteAddr().String()),
				zap.String("event_name", event.Name),
			)

			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := wsutil.WriteServerText(conn, message); err != nil {
				if _, isOpErr := err.(*net.OpError); isOpErr {
					logger.Info("websocket client disconnected",
						zap.String("source_id", string(sourceID)),
						zap.String("reason", err.Error()),
					)
				} else {
					logger.Error("websocket write error",
						zap.String("source_id", string(sourceID)),
						zap.Error(err),
					)
				}
				return
			}
		}
	}(conn, channel, eventNames)

	return nil
}
