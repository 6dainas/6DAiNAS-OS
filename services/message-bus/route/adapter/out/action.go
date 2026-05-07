package out

import (
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/codegen"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/model"
)

func ActionAdapter(action model.Action) codegen.Action {
	props := action.Properties
	if props == nil {
		props = map[string]string{}
	}
	return codegen.Action{
		SourceID:   action.SourceID,
		Name:       action.Name,
		Properties: props,
		Timestamp:  utils.Ptr(time.Unix(action.Timestamp, 0)),
	}
}
