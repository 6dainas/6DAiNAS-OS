package service

import (
	"context"
	"sync"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/iampmpksamy/6dainas-os/common/utils/runtime"

	"github.com/iampmpksamy/6dainas-os/services/message-bus/common"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/model"
	"go.uber.org/zap"
)

type EventServiceWS struct {
	typeService *EventTypeService

	ctx  *context.Context
	stop chan struct{}

	inboundChannel     chan model.Event
	subscriberChannels map[string]map[string][]chan model.Event

	// Sprint.25: distributed consistency primitives
	dedup     *runtime.DedupFilter
	sequencer *runtime.Sequencer
	sessions  *SessionRegistry
}

var mutex = &sync.Mutex{}

func (s *EventServiceWS) Publish(event model.Event) {
	if s.inboundChannel == nil {
		logger.Error("error when publishing event via websocket", zap.Error(ErrInboundChannelNotFound))
	}

	if event.Timestamp == 0 {
		event.Timestamp = time.Now().Unix()
	}

	// Assign a globally unique, time-ordered EventID for deduplication.
	if event.UUID == "" {
		event.UUID = runtime.NewEventID()
	}

	// TODO - ensure properties are valid for event type

	select {
	case s.inboundChannel <- event:

	case <-(*s.ctx).Done():
		if err := (*s.ctx).Err(); err != nil {
			logger.Info(err.Error())
		}
		return

	default:
		logger.Warn("event dropped — inbound channel full",
			zap.String("source_id", event.SourceID),
			zap.String("name", event.Name),
		)
	}
}

func (s *EventServiceWS) Subscribe(sourceID string, names []string) (chan model.Event, error) {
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

	c := func() chan model.Event {
		mutex.Lock()
		defer mutex.Unlock()

		if s.subscriberChannels == nil {
			s.subscriberChannels = make(map[string]map[string][]chan model.Event)
		}

		if s.subscriberChannels[sourceID] == nil {
			s.subscriberChannels[sourceID] = make(map[string][]chan model.Event)
		}

		c := make(chan model.Event, 64)

		for _, name := range names {
			if s.subscriberChannels[sourceID][name] == nil {
				s.subscriberChannels[sourceID][name] = make([]chan model.Event, 0)
			}
			s.subscriberChannels[sourceID][name] = append(s.subscriberChannels[sourceID][name], c)
		}
		return c
	}()

	return c, nil
}

// SubscribeSession subscribes and registers all created channels under sessionID
// for bulk cleanup on disconnect. Returns the shared subscriber channel.
func (s *EventServiceWS) SubscribeSession(sessionID, sourceID string, names []string) (chan model.Event, error) {
	ch, err := s.Subscribe(sourceID, names)
	if err != nil {
		return nil, err
	}

	resolvedNames := names
	if len(resolvedNames) == 0 {
		eventTypes, _ := s.typeService.GetEventTypesBySourceID(sourceID)
		for _, et := range eventTypes {
			resolvedNames = append(resolvedNames, et.Name)
		}
	}

	for _, name := range resolvedNames {
		s.sessions.Track(sessionID, sourceID, name, ch)
	}

	return ch, nil
}

// UnsubscribeSession removes all subscriber channels registered to sessionID.
// Call this on WebSocket disconnect to eliminate ghost sessions.
func (s *EventServiceWS) UnsubscribeSession(sessionID string) {
	subs := s.sessions.Flush(sessionID)
	for _, sub := range subs {
		if err := s.Unsubscribe(sub.SourceID, sub.Name, sub.Ch); err != nil {
			logger.Warn("unsubscribe on session cleanup failed",
				zap.String("session_id", sessionID),
				zap.String("source_id", sub.SourceID),
				zap.String("name", sub.Name),
				zap.Error(err),
			)
		}
	}
}

func (s *EventServiceWS) Unsubscribe(sourceID string, name string, c chan model.Event) error {
	if s.subscriberChannels == nil {
		return ErrSubscriberChannelsNotFound
	}

	if s.subscriberChannels[sourceID] == nil {
		return ErrEventSourceIDNotFound
	}

	if s.subscriberChannels[sourceID][name] == nil {
		return ErrEventNameNotFound
	}

	for i, subscriber := range s.subscriberChannels[sourceID][name] {
		mutex.Lock()
		defer mutex.Unlock()

		if subscriber == c {
			logger.Info("unsubscribing from event type", zap.String("sourceID", sourceID), zap.String("name", name), zap.Int("subscriber", i))
			if i >= len(s.subscriberChannels[sourceID][name]) {
				logger.Error("the i-th subscriber is removed before we get here - concurrency issue?", zap.Int("subscriber", i), zap.Int("total", len(s.subscriberChannels[sourceID][name])))
				return ErrAlreadySubscribed
			}
			s.subscriberChannels[sourceID][name] = append(s.subscriberChannels[sourceID][name][:i], s.subscriberChannels[sourceID][name][i+1:]...)
			return nil
		}
	}

	return nil
}

func (s *EventServiceWS) Start(ctx *context.Context) {
	func() {
		mutex.Lock()
		defer mutex.Unlock()

		s.ctx = ctx

		s.inboundChannel = make(chan model.Event, 256)
		s.subscriberChannels = make(map[string]map[string][]chan model.Event)
		s.stop = make(chan struct{})
	}()

	// Start dedup eviction in background.
	s.dedup.Start(*ctx)

	defer func() {
		if s.subscriberChannels != nil {
			for sourceID, source := range s.subscriberChannels {
				for eventName, subscribers := range source {
					for _, subscriber := range subscribers {
						select {
						case _, ok := <-subscriber:
							if ok {
								close(subscriber)
							}
						default:
							continue
						}
					}
					delete(s.subscriberChannels[sourceID], eventName)
				}
				delete(s.subscriberChannels, sourceID)
			}
			s.subscriberChannels = nil
		}

		close(s.inboundChannel)
		s.inboundChannel = nil

		close(s.stop)
		s.stop = nil
	}()

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {

		case <-(*s.ctx).Done():
			return

		case event, ok := <-s.inboundChannel:
			if !ok {
				return
			}

			// Drop duplicates at the dispatch stage.
			if s.dedup.IsDuplicate(event.UUID) {
				logger.Warn("duplicate event dropped",
					zap.String("uuid", event.UUID),
					zap.String("source_id", event.SourceID),
					zap.String("name", event.Name),
				)
				continue
			}

			if s.subscriberChannels == nil {
				continue
			}

			if s.subscriberChannels[event.SourceID] == nil {
				continue
			}

			if s.subscriberChannels[event.SourceID][event.Name] == nil {
				continue
			}

			for _, c := range s.subscriberChannels[event.SourceID][event.Name] {
				select {
				case c <- event:
				case <-(*s.ctx).Done():
					return
				default:
					logger.Warn("event dropped — subscriber channel full",
						zap.String("source_id", event.SourceID),
						zap.String("name", event.Name),
					)
					continue
				}
			}

		case <-ticker.C:
			if s.subscriberChannels == nil {
				continue
			}

			heartbeat := model.Event{
				SourceID:  common.MessageBusSourceID,
				Name:      common.MessageBusHeartbeatName,
				Timestamp: time.Now().Unix(),
				UUID:      runtime.NewEventID(),
			}

			// Collect the unique set of subscriber channels across all sources
			// and event names, then send exactly one heartbeat per channel.
			// The N×M fan-out bug previously sent one heartbeat per (source, name)
			// slot, causing a subscriber registered for multiple event types to
			// receive the heartbeat multiple times per tick.
			seen := make(map[chan model.Event]struct{})
			for _, source := range s.subscriberChannels {
				for _, subscribers := range source {
					for _, subscriber := range subscribers {
						seen[subscriber] = struct{}{}
					}
				}
			}

			for subscriber := range seen {
				select {
				case subscriber <- heartbeat:
				case <-(*s.ctx).Done():
					return
				default:
					continue
				}
			}
		}
	}
}

func NewEventServiceWS(eventTypeService *EventTypeService) *EventServiceWS {
	return &EventServiceWS{
		typeService: eventTypeService,
		dedup:       runtime.NewDedupFilter(2 * time.Minute),
		sequencer:   runtime.NewSequencer(),
		sessions:    NewSessionRegistry(),
	}
}
