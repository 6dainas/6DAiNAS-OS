package service

import (
	"context"
	"time"

	"github.com/IceWhaleTech/CasaOS-MessageBus/common"
	"github.com/IceWhaleTech/CasaOS-MessageBus/model"
)

// heartbeatInterval is how often subscribers get a heartbeat, which the
// websocket routes turn into a ping to detect dead connections.
const heartbeatInterval = 10 * time.Second

type EventServiceWS struct {
	typeService *EventTypeService
	broker      *broker[model.Event]
}

// Publish queues event for every subscriber of its source and name. It never
// blocks, so callers can publish in order from the request goroutine.
func (s *EventServiceWS) Publish(event model.Event) {
	if event.Timestamp == 0 {
		event.Timestamp = time.Now().Unix()
	}

	// TODO - ensure properties are valid for event type

	s.broker.publish(event.SourceID, event.Name, event)
}

// Subscribe returns a channel that receives the named events of sourceID
// (all of its registered events when names is empty). The channel belongs to
// the service: release it with Unsubscribe or UnsubscribeAll, never close it.
// It is closed when the subscription ends or the bus stops.
func (s *EventServiceWS) Subscribe(sourceID string, names []string) (<-chan model.Event, error) {
	if len(names) == 0 {
		eventTypes, err := s.typeService.GetEventTypesBySourceID(sourceID)
		if err != nil {
			return nil, err
		}

		for _, eventType := range eventTypes {
			names = append(names, eventType.Name)
		}
	}

	for _, name := range names {
		eventType, err := s.typeService.GetEventType(sourceID, name)
		if err != nil {
			return nil, err
		}

		if eventType == nil {
			return nil, ErrEventNameNotFound
		}
	}

	return s.broker.subscribe(sourceID, names)
}

// Unsubscribe removes c from one event name. The channel is closed once it
// has no names left.
func (s *EventServiceWS) Unsubscribe(sourceID string, name string, c <-chan model.Event) error {
	return s.broker.unsubscribe(sourceID, name, c, ErrEventNameNotFound)
}

// UnsubscribeAll ends the subscription c and closes it. It is a no-op if c
// was already released (for example because the bus stopped).
func (s *EventServiceWS) UnsubscribeAll(c <-chan model.Event) {
	s.broker.unsubscribeAll(c)
}

// Stats reports the number of subscribers and events dropped so far because
// a subscriber's queue was full.
func (s *EventServiceWS) Stats() BusStats {
	return s.broker.stats()
}

// Start sends heartbeats until ctx is done, then closes every subscription
// so their consumers return.
func (s *EventServiceWS) Start(ctx *context.Context) {
	defer s.broker.close()

	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()

	for {
		select {
		case <-(*ctx).Done():
			return

		case <-ticker.C:
			s.broker.broadcast(model.Event{
				SourceID:  common.MessageBusSourceID,
				Name:      common.MessageBusHeartbeatName,
				Timestamp: time.Now().Unix(),
			})
		}
	}
}

func NewEventServiceWS(eventTypeService *EventTypeService) *EventServiceWS {
	return &EventServiceWS{
		typeService: eventTypeService,
		broker:      newBroker[model.Event]("event"),
	}
}
