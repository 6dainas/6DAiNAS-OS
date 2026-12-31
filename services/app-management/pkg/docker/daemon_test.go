package docker_test

import (
	"testing"

	"github.com/IceWhaleTech/CasaOS-AppManagement/pkg/docker"
	"gotest.tools/v3/assert"
)

func TestCurrentArchitecture(t *testing.T) {
	requireIntegration(t) // asks the Docker daemon
	a, err := docker.CurrentArchitecture()
	assert.NilError(t, err)
	assert.Assert(t, a != "")
}
