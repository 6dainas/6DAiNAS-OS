package route

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-MessageBus/codegen"
	"github.com/IceWhaleTech/CasaOS-MessageBus/model"
	"github.com/IceWhaleTech/CasaOS-MessageBus/repository"
	"github.com/IceWhaleTech/CasaOS-MessageBus/service"
	"github.com/gobwas/ws"
	"github.com/gobwas/ws/wsutil"
	"github.com/labstack/echo/v4"
	"gotest.tools/assert"
)

// End to end through the websocket route (#30): two clients subscribe, the
// later one disconnects, its subscription is released by the route, and the
// earlier client and new clients keep working.
func TestSubscribeEventWSReleasesSubscriptionOnDisconnect(t *testing.T) {
	logger.LogInitConsoleOnly()

	const source = "ws-route-test"
	repo, err := repository.NewDatabaseRepositoryInMemory()
	assert.NilError(t, err)
	defer repo.Close()

	services := service.NewServices(&repo)
	_, err = services.EventTypeService.RegisterEventType(model.EventType{SourceID: source, Name: "a"})
	assert.NilError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go services.EventServiceWS.Start(&ctx)

	apiRoute := NewAPIRoute(&services)
	e := echo.New()
	e.GET("/ws", func(c echo.Context) error {
		return apiRoute.SubscribeEventWS(c, source, codegen.SubscribeEventWSParams{})
	})
	srv := httptest.NewServer(e)
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"

	dial := func() (conn interface {
		Close() error
	}, read func() string,
	) {
		c, _, _, err := ws.Dial(context.Background(), wsURL)
		assert.NilError(t, err)
		return c, func() string {
			c.SetReadDeadline(time.Now().Add(2 * time.Second))
			msg, err := wsutil.ReadServerText(c)
			assert.NilError(t, err)
			return string(msg)
		}
	}

	waitSubscribers := func(want int) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for services.EventServiceWS.Stats().Subscribers != want {
			if time.Now().After(deadline) {
				t.Fatalf("subscribers = %d, want %d", services.EventServiceWS.Stats().Subscribers, want)
			}
			// a write to the dead connection is what makes the route
			// notice the client left
			services.EventServiceWS.Publish(model.Event{SourceID: source, Name: "a"})
			time.Sleep(20 * time.Millisecond)
		}
	}

	first, readFirst := dial()
	defer first.Close()
	second, _ := dial()
	waitSubscribers(2)

	// The later subscriber leaves. The old route closed the channel itself
	// and its Unsubscribe deadlocked for any subscriber but the first.
	second.Close()
	waitSubscribers(1)

	third, readThird := dial()
	defer third.Close()
	waitSubscribers(2)

	services.EventServiceWS.Publish(model.Event{SourceID: source, Name: "a", Properties: map[string]string{"k": "last"}})
	for _, read := range []func() string{readFirst, readThird} {
		for {
			msg := read()
			if strings.Contains(msg, `"last"`) {
				break
			}
		}
	}
}
