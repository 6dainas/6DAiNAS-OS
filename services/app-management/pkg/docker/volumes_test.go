package docker_test

import (
	"fmt"
	"testing"

	"github.com/iampmpksamy/6dainas-os/services/app-management/pkg/docker"
)

func TestGetDir(t *testing.T) {
	fmt.Println(docker.GetDir("", "config"))
}
