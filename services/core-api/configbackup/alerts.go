package configbackup

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
)

// alertID is the same for every alert about the backups, so that "resolved"
// ends the alert that "critical" raised.
const alertID = "config-backup"

const (
	severityCritical = "critical"
	severityResolved = "resolved"
)

// Watch raises an alert when a backup failed and resolves it after the next
// good one, until ctx ends. publish sends one event to the message bus; when
// it fails, the alert is sent at the next check.
func (m *Manager) Watch(ctx context.Context, every time.Duration, publish func(context.Context, map[string]string) error, logError func(error)) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if err := m.checkAlert(ctx, publish); err != nil {
			logError(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// checkAlert compares the last backup with the last alert, which is on disk:
// a restart must neither repeat an alert nor lose one.
func (m *Manager) checkAlert(ctx context.Context, publish func(context.Context, map[string]string) error) error {
	file := filepath.Join(m.dir, ".last-alert")
	sent := readKeyValues(file)
	state := m.state(jobBackup)
	started := strconv.FormatInt(state.StartedAt, 10)

	event := map[string]string{"id": alertID}
	switch {
	case state.Result == ResultFailed && sent["STARTED"] != started:
		event["severity"] = severityCritical
		event["title"] = "Configuration backup failed"
		event["message"] = strings.TrimSuffix(state.Message, ".") + lastGood(state.LastSuccess)
	case state.Result == ResultOK && sent["SEVERITY"] == severityCritical:
		event["severity"] = severityResolved
		event["title"] = "Configuration backup works again"
		event["message"] = "The latest configuration backup finished without errors."
	default:
		return nil
	}
	if err := publish(ctx, event); err != nil {
		return fmt.Errorf("publish the backup alert: %w", err)
	}
	return platform.WriteFileAtomic(file, []byte("SEVERITY="+event["severity"]+"\nSTARTED="+started+"\n"), 0o600)
}

func lastGood(at int64) string {
	if at == 0 {
		return ". There is no good backup yet."
	}
	return ". The last good backup is from " + time.Unix(at, 0).Format("2 January 2006, 15:04") + "."
}
