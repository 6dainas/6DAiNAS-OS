package service

import (
	"context"
	"time"

	"github.com/IceWhaleTech/CasaOS-MessageBus/common"
	"github.com/IceWhaleTech/CasaOS-MessageBus/model"
)

type ActionServiceWS struct {
	typeService *ActionTypeService
	broker      *broker[model.Action]
}

// Trigger queues action for every subscriber of its source and name. It never
// blocks.
func (s *ActionServiceWS) Trigger(action model.Action) {
	if action.Timestamp == 0 {
		action.Timestamp = time.Now().Unix()
	}

	// TODO - ensure properties are valid for action type

	s.broker.publish(action.SourceID, action.Name, action)
}

// Subscribe returns a channel that receives the named actions of sourceID
// (all of its registered actions when names is empty). The channel belongs to
// the service: release it with Unsubscribe or UnsubscribeAll, never close it.
func (s *ActionServiceWS) Subscribe(sourceID string, names []string) (<-chan model.Action, error) {
	if len(names) == 0 {
		actionTypes, err := s.typeService.GetActionTypesBySourceID(sourceID)
		if err != nil {
			return nil, err
		}

		for _, actionType := range actionTypes {
			names = append(names, actionType.Name)
		}
	}

	for _, name := range names {
		actionType, err := s.typeService.GetActionType(sourceID, name)
		if err != nil {
			return nil, err
		}

		if actionType == nil {
			return nil, ErrActionNameNotFound
		}
	}

	return s.broker.subscribe(sourceID, names)
}

// Unsubscribe removes c from one action name. The channel is closed once it
// has no names left.
func (s *ActionServiceWS) Unsubscribe(sourceID string, name string, c <-chan model.Action) error {
	return s.broker.unsubscribe(sourceID, name, c, ErrActionNameNotFound)
}

// UnsubscribeAll ends the subscription c and closes it. It is a no-op if c
// was already released.
func (s *ActionServiceWS) UnsubscribeAll(c <-chan model.Action) {
	s.broker.unsubscribeAll(c)
}

// Stats reports the number of subscribers and actions dropped so far because
// a subscriber's queue was full.
func (s *ActionServiceWS) Stats() BusStats {
	return s.broker.stats()
}

// Start sends heartbeats until ctx is done, then closes every subscription.
func (s *ActionServiceWS) Start(ctx *context.Context) {
	defer s.broker.close()

	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()

	for {
		select {
		case <-(*ctx).Done():
			return

		case <-ticker.C:
			s.broker.broadcast(model.Action{
				SourceID:  common.MessageBusSourceID,
				Name:      common.MessageBusHeartbeatName,
				Timestamp: time.Now().Unix(),
			})
		}
	}
}

func NewActionServiceWS(actionTypeService *ActionTypeService) *ActionServiceWS {
	return &ActionServiceWS{
		typeService: actionTypeService,
		broker:      newBroker[model.Action]("action"),
	}
}
