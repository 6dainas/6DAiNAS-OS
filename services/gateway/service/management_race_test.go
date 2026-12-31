package service

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/model"
)

// TestConcurrentRouteRegistrationAndProxying reproduces #10: services
// register routes while proxied requests look them up. Run with -race; on the
// unfixed code this reports data races or dies with "concurrent map
// iteration and map write".
func TestConcurrentRouteRegistrationAndProxying(t *testing.T) {
	state := NewState()
	if err := state.SetRuntimePath(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	m := NewManagementService(state)

	const writers, routesEach, readers = 8, 25, 8
	var wg sync.WaitGroup
	stop := make(chan struct{})

	for r := 0; r < readers; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					m.GetProxy("/v1/service-3/route-7/anything")
					m.GetRoutes()
				}
			}
		}()
	}

	var writersWG sync.WaitGroup
	for w := 0; w < writers; w++ {
		writersWG.Add(1)
		go func(w int) {
			defer writersWG.Done()
			for i := 0; i < routesEach; i++ {
				route := &model.Route{Path: fmt.Sprintf("/v1/service-%d/route-%d", w, i), Target: fmt.Sprintf("http://127.0.0.1:%d", 20000+w*100+i)}
				if err := m.CreateRoute(route); err != nil {
					t.Error(err)
					return
				}
			}
		}(w)
	}
	writersWG.Wait()
	close(stop)
	wg.Wait()

	if got := len(m.GetRoutes()); got != writers*routesEach {
		t.Fatalf("routes registered = %d, want %d", got, writers*routesEach)
	}
	if m.GetProxy("/v1/service-3/route-7/anything") == nil {
		t.Fatal("registered route is not proxied")
	}

	// routes.json must be complete and valid after concurrent writes.
	path := filepath.Join(state.GetRuntimePath(), RoutesFile)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	saved := map[string]string{}
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("routes.json is corrupt: %v", err)
	}
	if len(saved) != writers*routesEach {
		t.Fatalf("routes.json has %d routes, want %d", len(saved), writers*routesEach)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o640 {
		t.Fatalf("routes.json mode = %v, want 0640", info.Mode().Perm())
	}
	if leftovers, _ := filepath.Glob(filepath.Join(state.GetRuntimePath(), ".routes.json.tmp-*")); len(leftovers) > 0 {
		t.Fatalf("temporary files left behind: %v", leftovers)
	}
}
