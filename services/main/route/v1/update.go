package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/iampmpksamy/6dainas-os/services/main/common"
	"github.com/iampmpksamy/6dainas-os/services/main/model"
	"github.com/iampmpksamy/6dainas-os/services/main/pkg/utils/common_err"
	versionutil "github.com/iampmpksamy/6dainas-os/services/main/pkg/utils/version"
	echo "github.com/labstack/echo/v4"
)

const (
	// updateProgressFile lives inside the service runtime directory so it is
	// always writable regardless of the process UID.  RuntimeDirectory=6dainas
	// in the systemd unit creates /var/run/6dainas/ before the service starts.
	updateProgressFile = "/var/run/6dainas/update.json"
	// updateTriggerFile is written by PostTriggerUpdate to signal the
	// 6dainas-update.path unit which then starts 6dainas-update.service.
	// The update service runs in its own systemd security context with write
	// access to /usr/bin, /etc/systemd/system, etc. — permissions that
	// 6dainas-main does not have under ProtectSystem=strict.
	updateTriggerFile = "/var/run/6dainas/update.trigger"
	updateScript      = "/usr/local/bin/6dainas-update.sh"
	updateTimeout     = 20 * 60 // 20 minutes — stale guard
	githubRepo        = "iampmpksamy/6dainas-os"
)

// UpdateStatusPayload is written by the update script and read by GetUpdateStatus.
type UpdateStatusPayload struct {
	Status    string   `json:"status"`     // idle | downloading | installing | restarting | success | failed
	Progress  int      `json:"progress"`   // 0–100
	Logs      []string `json:"logs"`
	UpdatedAt int64    `json:"updated_at"` // unix timestamp
}

// updateProgressFileLegacy is the path used by binaries prior to v2.9.7.
// readProgressFile checks it as a fallback so that updates triggered by an
// older binary (which writes to the legacy path) remain visible after the
// service restarts with the new binary mid-update.
const updateProgressFileLegacy = "/var/run/6dainas-update.json"

// readProgressFile reads the update status from disk.
// Returns an idle payload if the file is missing, corrupt, or stale.
// Checks the primary path first, then the legacy path for backward compat.
func readProgressFile() UpdateStatusPayload {
	for _, path := range []string{updateProgressFile, updateProgressFileLegacy} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var s UpdateStatusPayload
		if err := json.Unmarshal(data, &s); err != nil {
			continue
		}
		if s.Status == "" {
			s.Status = "idle"
		}
		// Treat active-but-ancient entries as stale to unblock future triggers.
		if isActiveStatus(s.Status) && time.Now().Unix()-s.UpdatedAt > updateTimeout {
			return UpdateStatusPayload{Status: "idle", Progress: 0, Logs: []string{"Previous update timed out"}}
		}
		return s
	}
	return UpdateStatusPayload{Status: "idle", Progress: 0, Logs: []string{}}
}

func writeProgressFile(s UpdateStatusPayload) {
	s.UpdatedAt = time.Now().Unix()
	data, err := json.Marshal(s)
	if err != nil {
		log.Printf("[6dainas-update] marshal progress: %v", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(updateProgressFile), 0o755); err != nil {
		log.Printf("[6dainas-update] create progress dir: %v", err)
		return
	}
	if err := os.WriteFile(updateProgressFile, data, 0o644); err != nil {
		log.Printf("[6dainas-update] write progress file: %v", err)
	}
}

func writeProgressFileErr(s UpdateStatusPayload) error {
	s.UpdatedAt = time.Now().Unix()
	data, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("marshal progress: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(updateProgressFile), 0o755); err != nil {
		return fmt.Errorf("create progress dir: %w", err)
	}
	if err := os.WriteFile(updateProgressFile, data, 0o644); err != nil {
		return fmt.Errorf("write progress file: %w", err)
	}
	return nil
}

func isActiveStatus(status string) bool {
	return status == "downloading" || status == "installing" || status == "restarting"
}

// ghRelease holds the fields we need from the GitHub releases API.
type ghRelease struct {
	TagName string `json:"tag_name"`
	Body    string `json:"body"`
}

// releaseCache caches the last GitHub release check for 30 minutes to stay
// within the 60 req/hour GitHub public API rate limit.
var releaseCache struct {
	sync.Mutex
	tag       string
	changelog string
	fetchedAt time.Time
}

const releaseCacheTTL = 30 * time.Minute

// fetchLatestRelease calls GitHub releases API with a 5s timeout.
// Results are cached for 30 minutes. Returns empty strings on any error.
func fetchLatestRelease() (tag, changelog string) {
	releaseCache.Lock()
	defer releaseCache.Unlock()

	if time.Since(releaseCache.fetchedAt) < releaseCacheTTL && releaseCache.tag != "" {
		return releaseCache.tag, releaseCache.changelog
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://api.github.com/repos/"+githubRepo+"/releases/latest", nil)
	if err != nil {
		return "", ""
	}
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return "", ""
	}
	defer resp.Body.Close()

	var rel ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return "", ""
	}

	releaseCache.tag = rel.TagName
	releaseCache.changelog = rel.Body
	releaseCache.fetchedAt = time.Now()
	return rel.TagName, rel.Body
}

// --------------------------------------------------------------------------
// GET /v1/sys/version-info
// Returns current version, latest release, whether an update is available,
// and the changelog body for the latest release.
// --------------------------------------------------------------------------
func GetVersionInfo(ctx echo.Context) error {
	latestTag, changelog := fetchLatestRelease()

	// Strip leading 'v' so semver comparison works (our VERSION is "0.4.15" style)
	latest := latestTag
	if len(latest) > 0 && latest[0] == 'v' {
		latest = latest[1:]
	}

	updateAvailable := false
	if latest != "" {
		lv := model.Version{Version: latest}
		updateAvailable, _ = versionutil.IsNeedUpdate(lv)
	}

	data := map[string]interface{}{
		"current":          common.VERSION,
		"latest":           latest,
		"latest_tag":       latestTag,
		"update_available": updateAvailable,
		"change_log":       changelog,
	}
	return ctx.JSON(http.StatusOK, model.Result{
		Success: common_err.SUCCESS,
		Message: common_err.GetMsg(common_err.SUCCESS),
		Data:    data,
	})
}

// --------------------------------------------------------------------------
// POST /v1/sys/update
// Triggers the update script non-blocking.
// Returns 409 (in body) if an update is already in progress.
// --------------------------------------------------------------------------
func PostTriggerUpdate(ctx echo.Context) error {
	current := readProgressFile()
	if isActiveStatus(current.Status) {
		return ctx.JSON(http.StatusOK, model.Result{
			Success: common_err.SERVICE_NOT_RUNNING,
			Message: "update already in progress",
			Data:    current,
		})
	}

	initial := UpdateStatusPayload{
		Status:   "downloading",
		Progress: 2,
		Logs:     []string{"Initiating 6DAiNAS-OS update…"},
	}
	if err := writeProgressFileErr(initial); err != nil {
		log.Printf("[6dainas-update] FATAL: cannot write initial progress: %v", err)
		return ctx.JSON(http.StatusOK, model.Result{
			Success: common_err.SERVICE_ERROR,
			Message: "update unavailable: cannot write progress file — check system logs",
		})
	}

	go func() {
		if _, err := os.Stat(updateScript); os.IsNotExist(err) {
			writeProgressFile(UpdateStatusPayload{
				Status:   "failed",
				Progress: 0,
				Logs:     []string{"Update script not found: " + updateScript},
			})
			return
		}
		// Signal the 6dainas-update.path unit by writing/overwriting the trigger
		// file.  Systemd detects the PathChanged event and starts 6dainas-update.service,
		// which runs in its own security context with the write permissions needed
		// to replace binaries and service units (permissions this process lacks under
		// ProtectSystem=strict).  Delete-then-write ensures a fresh inotify event
		// even on Retry (when the file already exists from a previous attempt).
		_ = os.Remove(updateTriggerFile)
		if err := os.WriteFile(updateTriggerFile, []byte(fmt.Sprintf("%d", time.Now().Unix())), 0o644); err != nil {
			writeProgressFile(UpdateStatusPayload{
				Status:   "failed",
				Progress: 0,
				Logs:     []string{"Failed to signal update service: " + err.Error()},
			})
		}
	}()

	return ctx.JSON(http.StatusOK, model.Result{
		Success: common_err.SUCCESS,
		Message: common_err.GetMsg(common_err.SUCCESS),
	})
}

// --------------------------------------------------------------------------
// GET /v1/sys/update/status
// Reads the progress file and returns the current update state.
// Safe to poll frequently — only disk read, no network.
// --------------------------------------------------------------------------
func GetUpdateStatus(ctx echo.Context) error {
	s := readProgressFile()
	return ctx.JSON(http.StatusOK, model.Result{
		Success: common_err.SUCCESS,
		Message: common_err.GetMsg(common_err.SUCCESS),
		Data:    s,
	})
}
