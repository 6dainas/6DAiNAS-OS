package service

import (
	json2 "encoding/json"
	"time"

	"github.com/iampmpksamy/6dainas-os/services/main/model"
	"github.com/iampmpksamy/6dainas-os/services/main/pkg/config"
	"github.com/iampmpksamy/6dainas-os/services/main/pkg/utils/httper"
	"github.com/tidwall/gjson"
)

type SystemVersionService interface {
	GetVersion() model.Version
}

type systemVersionService struct{}

func (o *systemVersionService) GetVersion() model.Version {
	keyName := "sys_version"
	var dataStr string
	var version model.Version
	if result, ok := Cache.Get(keyName); ok {
		dataStr, ok = result.(string)
		if ok {
			data := gjson.Get(dataStr, "data")
			json2.Unmarshal([]byte(data.String()), &version)
			return version
		}
	}

	v := httper.OasisGet(config.ServerInfo.ServerApi + "/v1/sys/version")
	data := gjson.Get(v, "data")
	json2.Unmarshal([]byte(data.String()), &version)

	if len(version.Version) > 0 {
		Cache.Set(keyName, v, time.Minute*20)
	}

	return version
}

func NewSystemVersionService() SystemVersionService {
	return &systemVersionService{}
}
