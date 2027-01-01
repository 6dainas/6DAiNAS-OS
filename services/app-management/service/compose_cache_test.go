package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/docker/compose/v5/pkg/api"
	"github.com/moby/moby/api/types/container"
	"gotest.tools/v3/assert"
)

func TestComposeAppCache(t *testing.T) {
	logger.LogInitConsoleOnly()
	dir := t.TempDir()
	file := filepath.Join(dir, "docker-compose.yml")
	write := func(name, content string) {
		t.Helper()
		assert.NilError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}
	write("docker-compose.yml", "name: demo\nservices:\n  web:\n    image: demo:${TAG:-one}\n")

	cache := &composeAppCache{}
	load := func() *ComposeApp {
		t.Helper()
		app, err := cache.load("demo", file)
		assert.NilError(t, err)
		return app
	}

	first := load()
	assert.Equal(t, first.Services["web"].Image, "demo:one")
	assert.Assert(t, load() == first, "an unchanged app must not be parsed again")

	// Same size and modification time: only the contents differ.
	info, err := os.Stat(file)
	assert.NilError(t, err)
	write("docker-compose.yml", "name: demo\nservices:\n  web:\n    image: demo:${TAG:-two}\n")
	assert.NilError(t, os.Chtimes(file, info.ModTime(), info.ModTime()))
	assert.Equal(t, load().Services["web"].Image, "demo:two")

	write(".env", "TAG=three\n")
	assert.Equal(t, load().Services["web"].Image, "demo:three")

	write("docker-compose.override.yml", "services:\n  web:\n    image: demo:four\n")
	assert.Equal(t, load().Services["web"].Image, "demo:four")

	cache.keepOnly(map[string]*ComposeApp{})
	assert.Equal(t, len(cache.entries), 0)

	// Files that may refer to others are parsed every time.
	write("docker-compose.override.yml", "services:\n  web:\n    env_file: [web.env]\n")
	write("web.env", "A=1\n")
	assert.Equal(t, *load().Services["web"].Environment["A"], "1")
	write("web.env", "A=2\n")
	assert.Equal(t, *load().Services["web"].Environment["A"], "2")
}

func TestGroupContainersByApp(t *testing.T) {
	summary := func(id, project, service string, state container.ContainerState) container.Summary {
		return container.Summary{
			ID: id, Names: []string{"/" + id}, State: state,
			Labels: map[string]string{api.ProjectLabel: project, api.ServiceLabel: service},
		}
	}
	got := groupContainersByApp([]container.Summary{
		summary("a1", "a", "web", container.StateRunning),
		summary("a2", "a", "web", container.StateExited),
		summary("a3", "a", "db", container.StateRunning),
		summary("b1", "b", "web", container.StateExited),
	})
	assert.Equal(t, len(got), 2)
	assert.Equal(t, len(got["a"]["web"]), 2)
	assert.Equal(t, got["a"]["web"][0].ID, "a1")
	assert.Equal(t, got["a"]["db"][0].Name, "a3")
	assert.Equal(t, got["b"]["web"][0].State, container.StateExited)
}
