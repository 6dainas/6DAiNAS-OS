package service

import (
	"encoding/json"
	"fmt"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/iampmpksamy/6dainas-os/common/model"
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"go.uber.org/zap"
)

const RoutesFile = "routes.json"

type Management struct {
	mu                  sync.RWMutex
	pathTargetMap       map[string]string
	pathReverseProxyMap map[string]*httputil.ReverseProxy

	State *State
}

func NewManagementService(state *State) *Management {
	routesFilepath := filepath.Join(state.GetRuntimePath(), RoutesFile)

	// try to load routes from routes.json; missing on first run is expected
	pathTargetMap, err := loadPathTargetMapFrom(routesFilepath)
	if err != nil {
		logger.Info("No existing routes file; starting with empty route table", zap.Any("filepath", routesFilepath))
		pathTargetMap = make(map[string]string)
	}

	pathReverseProxyMap := make(map[string]*httputil.ReverseProxy)

	for path, target := range pathTargetMap {
		targetURL, err := url.Parse(target)
		if err != nil {
			logger.Error("Failed to parse target", zap.Any("error", err), zap.String("target", target))
			continue
		}
		pathReverseProxyMap[path] = httputil.NewSingleHostReverseProxy(targetURL)
	}

	return &Management{
		pathTargetMap:       pathTargetMap,
		pathReverseProxyMap: pathReverseProxyMap,
		State:               state,
	}
}

func (g *Management) CreateRoute(route *model.Route) error {
	targetURL, err := url.Parse(route.Target)
	if err != nil {
		return err
	}

	g.mu.Lock()
	g.pathTargetMap[route.Path] = route.Target
	g.pathReverseProxyMap[route.Path] = httputil.NewSingleHostReverseProxy(targetURL)
	snapshot := make(map[string]string, len(g.pathTargetMap))
	for k, v := range g.pathTargetMap {
		snapshot[k] = v
	}
	g.mu.Unlock()

	routesFilePath := filepath.Join(g.State.GetRuntimePath(), RoutesFile)
	return savePathTargetMapTo(routesFilePath, snapshot)
}

func (g *Management) GetRoutes() []*model.Route {
	g.mu.RLock()
	defer g.mu.RUnlock()

	routes := make([]*model.Route, 0, len(g.pathTargetMap))
	for path, target := range g.pathTargetMap {
		routes = append(routes, &model.Route{
			Path:   path,
			Target: target,
		})
	}
	return routes
}

func (g *Management) GetProxy(path string) *httputil.ReverseProxy {
	g.mu.RLock()
	defer g.mu.RUnlock()

	// sort paths by length in descending order so more-specific routes match first
	paths := getSortedKeys(g.pathReverseProxyMap)

	for _, p := range paths {
		// strip trailing wildcard before prefix comparison ("/*" → "/" matches everything)
		prefix := strings.TrimSuffix(p, "*")
		if strings.HasPrefix(path, prefix) {
			return g.pathReverseProxyMap[p]
		}
	}
	return nil
}

func (g *Management) GetGatewayPort() string {
	return g.State.GetGatewayPort()
}

func (g *Management) SetGatewayPort(port string) error {
	if err := g.State.SetGatewayPort(port); err != nil {
		return err
	}

	return nil
}

func getSortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))

	for key := range m {
		keys = append(keys, key)
	}

	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })

	return keys
}

func loadPathTargetMapFrom(routesFilepath string) (map[string]string, error) {
	content, err := os.ReadFile(routesFilepath)
	if err != nil {
		return nil, err
	}

	pathTargetMap := make(map[string]string)
	err = json.Unmarshal(content, &pathTargetMap)
	if err != nil {
		return nil, err
	}

	return pathTargetMap, nil
}

func savePathTargetMapTo(routesFilepath string, pathTargetMap map[string]string) error {
	content, err := json.Marshal(pathTargetMap)
	if err != nil {
		return err
	}

	// Atomic write: create a sibling temp file then rename into place.
	// rename(2) is atomic on Linux (same filesystem), so a crash between
	// WriteFile and Rename cannot leave a truncated or empty routes.json.
	dir := filepath.Dir(routesFilepath)
	tmp, err := os.CreateTemp(dir, ".routes-*.tmp")
	if err != nil {
		return fmt.Errorf("routes.json atomic write: create temp: %w", err)
	}
	tmpName := tmp.Name()
	// Ensure temp file is cleaned up if anything after this point fails.
	cleanupTmp := func() {
		_ = os.Remove(tmpName)
	}

	if _, err = tmp.Write(content); err != nil {
		tmp.Close()
		cleanupTmp()
		return fmt.Errorf("routes.json atomic write: write temp: %w", err)
	}
	if err = tmp.Chmod(0o600); err != nil {
		tmp.Close()
		cleanupTmp()
		return fmt.Errorf("routes.json atomic write: chmod temp: %w", err)
	}
	if err = tmp.Close(); err != nil {
		cleanupTmp()
		return fmt.Errorf("routes.json atomic write: close temp: %w", err)
	}
	if err = os.Rename(tmpName, routesFilepath); err != nil {
		cleanupTmp()
		return fmt.Errorf("routes.json atomic write: rename to %s: %w", routesFilepath, err)
	}
	return nil
}
