package out

import (
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/codegen"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/model"
)

func EventAdapter(event model.Event) codegen.Event {
	props := event.Properties
	if props == nil {
		props = map[string]string{}
	}
	return codegen.Event{
		SourceID:   event.SourceID,
		Name:       event.Name,
		Properties: props,
		Timestamp:  utils.Ptr(time.Unix(event.Timestamp, 0)),
		Uuid:       &event.UUID,
	}
}
