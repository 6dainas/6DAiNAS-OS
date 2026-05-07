package out

import (
	"github.com/iampmpksamy/6dainas-os/services/message-bus/codegen"
	"github.com/iampmpksamy/6dainas-os/services/message-bus/model"
)

func PropertyTypeAdapter(propertyType model.PropertyType) codegen.PropertyType {
	// Always emit example and description so the UI never receives undefined.
	// JSON.parse(undefined) crashes getMessageFromLetter; "{}" parses safely.
	emptyJSON := "{}"
	emptyStr := ""
	return codegen.PropertyType{
		Name:        propertyType.Name,
		Example:     &emptyJSON,
		Description: &emptyStr,
	}
}
