package ysk_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-MessageBus/model"
	"github.com/IceWhaleTech/CasaOS-MessageBus/pkg/ysk"
	"github.com/IceWhaleTech/CasaOS-MessageBus/repository"
	"github.com/IceWhaleTech/CasaOS-MessageBus/service"
	"github.com/IceWhaleTech/CasaOS-MessageBus/utils"
	"gotest.tools/assert"
)

var ws *service.EventServiceWS

func setup(t *testing.T) (*service.EventServiceWS, *service.YSKService, func()) {
	repository, err := repository.NewDatabaseRepositoryInMemory()
	assert.NilError(t, err)
	s := service.NewServices(&repository)
	wsService := s.EventServiceWS
	yskService := s.YSKService

	ctx := context.Background()
	go s.Start(&ctx)
	return wsService, yskService, func() {
		repository.Close()
	}
}
func mockPublish(ctx context.Context, sourceID string, eventName string, body map[string]string) {
	if ws != nil {
		ws.Publish(model.Event{
			SourceID:   sourceID,
			Name:       eventName,
			Properties: body,
		})
	}
}

func TestUpdateProgress(t *testing.T) {
	logger.LogInitConsoleOnly()

	wsService, yskService, cleanup := setup(t)
	defer cleanup()
	ws = wsService

	yskService.Start(false)

	err := ysk.NewYSKCard(context.Background(), utils.ApplicationInstallProgress.WithTaskContent(
		"jellyfin logo",
		"Installing LinuxServer/Jellyfin",
	).WithProgress(
		"Installing LinuxServer/Jellyfin", 25,
	), mockPublish)
	assert.NilError(t, err)

	err = ysk.NewYSKCard(context.Background(), utils.ApplicationInstallProgress.WithProgress(
		"Installing LinuxServer/Jellyfin", 50,
	), mockPublish)
	assert.NilError(t, err)

	waitForCards(t, yskService, utils.ApplicationInstallProgress.Id)

	err = ysk.DeleteCard(context.Background(), utils.ApplicationInstallProgress.Id, mockPublish)
	assert.NilError(t, err)
	waitForCards(t, yskService)
}

func TestLongAndShortNoticeInsert(t *testing.T) {
	logger.LogInitConsoleOnly()

	wsService, yskService, cleanup := setup(t)
	defer cleanup()
	ws = wsService

	yskService.Start(false)

	// Short notices are not stored. Events are handled in order, so once the
	// long notice is there the short one has been handled too.
	err := ysk.NewYSKCard(context.Background(), utils.ApplicationUpdateNotice, mockPublish)
	assert.NilError(t, err)
	err = ysk.NewYSKCard(context.Background(), utils.ZimaOSDataStationNotice, mockPublish)
	assert.NilError(t, err)
	waitForCards(t, yskService, utils.ZimaOSDataStationNotice.Id)
}

// waitForCards waits until exactly the cards with these ids are stored.
func waitForCards(t *testing.T, yskService *service.YSKService, ids ...string) {
	t.Helper()
	var got []string
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		cards, err := yskService.YskCardList(context.Background())
		assert.NilError(t, err)
		got = nil
		for _, card := range cards {
			got = append(got, card.Id)
		}
		if slices.Equal(got, ids) {
			return
		}
	}
	t.Fatalf("stored cards = %v, want %v", got, ids)
}
