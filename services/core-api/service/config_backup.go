package service

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/common"
	"github.com/IceWhaleTech/CasaOS/configbackup"
	"go.uber.org/zap"
)

// WatchConfigBackups publishes the alerts about configuration backups (#199)
// on the message bus until ctx ends.
func WatchConfigBackups(ctx context.Context) {
	publish := func(ctx context.Context, event map[string]string) error {
		response, err := MyService.MessageBus().PublishEventWithResponse(ctx, common.SERVICENAME, common.EventTypeConfigBackup.Name, event)
		if err != nil {
			return err
		}
		if response.StatusCode() != http.StatusOK {
			return fmt.Errorf("message bus answered %s", response.Status())
		}
		return nil
	}
	configbackup.New().Watch(ctx, time.Minute, publish, func(err error) {
		logger.Error("could not raise the backup alert; trying again in a minute", zap.Error(err))
	})
}
