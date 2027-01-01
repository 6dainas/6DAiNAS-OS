package service_test

import (
	"errors"
	"net/netip"
	"testing"

	"github.com/IceWhaleTech/CasaOS-AppManagement/codegen"
	"github.com/IceWhaleTech/CasaOS-AppManagement/common"
	"github.com/IceWhaleTech/CasaOS-AppManagement/service"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"gotest.tools/v3/assert"
)

const convertInspect = "0123456789abcdef"

func containerToConvert() container.InspectResponse {
	return container.InspectResponse{
		ID:   convertInspect,
		Name: "/My.Web",
		Config: &container.Config{
			Image:    "nginx:1.27",
			Hostname: convertInspect[:12],
			Env:      []string{"PATH=/bin", "PASS=a$b", "EMPTY="},
			Cmd:      []string{"run"},
			Labels:   map[string]string{"casaos": "casaos", "name": "Web", "icon": "https://example.com/i.png", "maintainer": "x"},
		},
		HostConfig: &container.HostConfig{
			NetworkMode:   "home",
			RestartPolicy: container.RestartPolicy{Name: "on-failure", MaximumRetryCount: 3},
			ShmSize:       64 << 20,
			PortBindings: network.PortMap{
				network.MustParsePort("80/tcp"): {{HostPort: "8080"}},
				network.MustParsePort("53/udp"): {{HostIP: netip.MustParseAddr("127.0.0.1"), HostPort: "53"}},
			},
		},
		Mounts: []container.MountPoint{
			{Type: mount.TypeVolume, Name: "db", Source: "/var/lib/docker/volumes/db/_data", Destination: "/db", RW: true},
			{Type: mount.TypeBind, Source: "/DATA/web", Destination: "/web"},
		},
		NetworkSettings: &container.NetworkSettings{Networks: map[string]*network.EndpointSettings{
			"home": {Aliases: []string{convertInspect[:12], "www"}},
		}},
	}
}

// The app must use the same data as the container (#224): Docker volumes stay
// Docker volumes, and are external so that removing the app keeps them.
func TestComposeAppFromContainer(t *testing.T) {
	app, err := service.ComposeAppFromContainer(containerToConvert(), image.InspectResponse{})
	assert.NilError(t, err)

	assert.Equal(t, app.Name, "my-web")
	web := app.Services["my-web"]
	assert.Equal(t, web.ContainerName, "My.Web")
	assert.Equal(t, web.Image, "nginx:1.27")
	assert.Equal(t, web.Restart, "on-failure:3")
	assert.Equal(t, web.Hostname, "")
	assert.Equal(t, *web.Environment["PASS"], "a$b")
	assert.Equal(t, *web.Environment["EMPTY"], "")
	assert.Equal(t, web.Labels["casaos"], "")

	assert.Equal(t, len(web.Volumes), 2)
	assert.Equal(t, web.Volumes[0].Source, "db")
	assert.Equal(t, web.Volumes[0].Type, "volume")
	assert.Equal(t, bool(app.Volumes["db"].External), true)
	assert.Equal(t, web.Volumes[1].Source, "/DATA/web")
	assert.Equal(t, web.Volumes[1].ReadOnly, true)

	assert.Equal(t, len(web.Ports), 2)
	assert.Equal(t, web.Ports[0].HostIP, "127.0.0.1")
	assert.Equal(t, web.Ports[1].Published, "8080")
	assert.Equal(t, bool(app.Networks["home"].External), true)
	assert.DeepEqual(t, web.Networks["home"].Aliases, []string{"www"})

	info, ok := app.Extensions[common.ComposeExtensionNameXCasaOS].(codegen.ComposeAppStoreInfo)
	assert.Assert(t, ok)
	assert.Equal(t, info.Title[common.DefaultLanguage], "Web")
	assert.Equal(t, info.PortMap, "8080")
}

func TestComposeAppFromContainerRefuses(t *testing.T) {
	for name, change := range map[string]func(*container.InspectResponse){
		"part of a Compose project": func(c *container.InspectResponse) { c.Config.Labels["com.docker.compose.project"] = "x" },
		"part of 6DAiNAS-OS":        func(c *container.InspectResponse) { c.Config.Labels["io.6dainas.managed"] = "true" },
		"deleted when it stops":     func(c *container.InspectResponse) { c.HostConfig.AutoRemove = true },
		"links":                     func(c *container.InspectResponse) { c.HostConfig.Links = []string{"/db:/web/db"} },
		"no usable name":            func(c *container.InspectResponse) { c.Name = "/__" },
	} {
		info := containerToConvert()
		change(&info)
		_, err := service.ComposeAppFromContainer(info, image.InspectResponse{})
		assert.Assert(t, errors.Is(err, service.ErrContainerNotConvertible), name)
	}
}
