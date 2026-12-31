package service_test

import (
	"encoding/json"
	"testing"

	"github.com/IceWhaleTech/CasaOS-AppManagement/service"
	"gotest.tools/v3/assert"
)

// compose-go v2 keeps services in a map and parses devices into
// {source, target, permissions}. The UI (ComposeConfig.vue) reads that JSON.
func TestComposeGoV2ServicesAndDevices(t *testing.T) {
	yaml := []byte(`
name: devtest
services:
  web:
    image: nginx:1.27
    devices:
      - /dev/dri:/dev/dri
      - /dev/ttyUSB0:/dev/ttyACM0:rw
  db:
    image: postgres:17
x-casaos:
  main: web
`)

	app, err := service.NewComposeAppFromYAML(yaml, true, true)
	assert.NilError(t, err)

	assert.DeepEqual(t, app.ServiceNames(), []string{"db", "web"})

	web, ok := app.Services["web"]
	assert.Assert(t, ok)
	assert.Equal(t, web.Name, "web")
	assert.Equal(t, len(web.Devices), 2)
	assert.Equal(t, web.Devices[0].Source, "/dev/dri")
	assert.Equal(t, web.Devices[0].Target, "/dev/dri")
	assert.Equal(t, web.Devices[1].Source, "/dev/ttyUSB0")
	assert.Equal(t, web.Devices[1].Target, "/dev/ttyACM0")
	assert.Equal(t, web.Devices[1].Permissions, "rw")

	out, err := json.Marshal(web.Devices[0])
	assert.NilError(t, err)
	var decoded map[string]any
	assert.NilError(t, json.Unmarshal(out, &decoded))
	assert.Equal(t, decoded["source"], "/dev/dri")
	assert.Equal(t, decoded["target"], "/dev/dri")
}
