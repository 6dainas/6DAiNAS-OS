package v1

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"html"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/drivers/dropbox"
	"github.com/IceWhaleTech/CasaOS/drivers/google_drive"
	"github.com/IceWhaleTech/CasaOS/drivers/onedrive"
	"github.com/IceWhaleTech/CasaOS/pkg/oauthstate"
	"github.com/IceWhaleTech/CasaOS/service"
	"github.com/labstack/echo/v4"
	"go.uber.org/zap"
)

// The OAuth callback is opened in a pop-up by the provider's redirect, so
// it sits outside the JWT group. It used to mount whatever account the
// `code` belonged to, for anyone who opened the URL, and reflected errors
// into the page unescaped (#21). It now requires a one-time state issued
// to a logged-in user by GET /v1/driver (see pkg/oauthstate), and escapes
// everything it writes.

const recoverEvent = "casaos:file:recover"

// recoverCloseScript closes the pop-up. Its hash is the only script the
// page's Content-Security-Policy allows.
const recoverCloseScript = "window.close()"

var recoverCSP = func() string {
	sum := sha256.Sum256([]byte(recoverCloseScript))
	return "default-src 'none'; script-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'; " +
		"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
}()

// recoverPage writes a short HTML page with message escaped, and closes
// the pop-up.
func recoverPage(ctx echo.Context, status int, message string) error {
	ctx.Response().Header().Set("Content-Security-Policy", recoverCSP)
	ctx.Response().Header().Set("Cache-Control", "no-store")
	return ctx.HTML(status, "<p>"+html.EscapeString(message)+"</p><script>"+recoverCloseScript+"</script>")
}

// auditCloudAdd records the sign-in in the audit log (#200). The provider's
// redirect carries no token: the state says who started it.
func auditCloudAdd(ctx echo.Context, userID, target, result string) {
	id, _ := strconv.Atoi(userID)
	platform.RecordAudit(platform.AuditEntry{UserID: id, Address: ctx.RealIP(), Action: "storage.cloud_add", Target: target, Result: result})
}

// notifyRecover tells the UI how the sign-in went. A variable so tests can
// run without the message bus.
var notifyRecover = func(status, message, driver string) {
	notify := map[string]interface{}{"status": status, "message": message}
	if driver != "" {
		notify["driver"] = driver
	}
	service.MyService.Notify().SendNotify(recoverEvent, notify)
}

var unsafeRemoteNameChars = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// remoteName turns the account name reported by the provider into the
// rclone remote name and /mnt/<name> mount point: one path component made
// of safe characters.
func remoteName(username, suffix string) string {
	if i := strings.Index(username, "@"); i >= 0 {
		username = username[:i]
	}
	username = strings.TrimLeft(unsafeRemoteNameChars.ReplaceAllString(username, "_"), ".")
	if len(username) > 64 {
		username = username[:64]
	}
	if username == "" {
		username = "account"
	}
	return username + "_" + suffix + "_" + strconv.FormatInt(time.Now().Unix(), 10)
}

// recoverDriver is one cloud provider's part of the callback.
type recoverDriver struct {
	rcloneType string
	notifyName string
	// connect exchanges the code and returns the account name and the
	// rclone config entries for it.
	connect func(ctx context.Context, code string) (username string, fields map[string]string, err error)
	suffix  string
}

func tokenExpiry(d time.Duration) string {
	now := time.Now().UTC()
	return now.Format("2006-01-02") + "T" + now.Add(d).Format("15:04:05")
}

var recoverDrivers = map[string]recoverDriver{
	recoverGoogleDrive: {
		rcloneType: "drive",
		notifyName: "GoogleDrive",
		suffix:     "google_drive",
		connect: func(ctx context.Context, code string) (string, map[string]string, error) {
			d := google_drive.GetConfig()
			d.Code = code
			if err := d.Init(ctx); err != nil {
				return "", nil, recoverStepError{"Initialization failure", err}
			}
			username, err := d.GetUserInfo(ctx)
			if err != nil {
				return "", nil, recoverStepError{"Failed to get user information", err}
			}
			return username, map[string]string{
				"client_id":     d.ClientID,
				"client_secret": d.ClientSecret,
				"scope":         "drive",
				"token":         `{"access_token":"` + d.AccessToken + `","token_type":"Bearer","refresh_token":"` + d.RefreshToken + `","expiry":"` + tokenExpiry(time.Hour+50*time.Minute) + `Z"}`,
			}, nil
		},
	},
	recoverDropbox: {
		rcloneType: "dropbox",
		notifyName: "Dropbox",
		suffix:     "dropbox",
		connect: func(ctx context.Context, code string) (string, map[string]string, error) {
			d := dropbox.GetConfig()
			d.Code = code
			if err := d.Init(ctx); err != nil {
				return "", nil, recoverStepError{"Initialization failure", err}
			}
			username, err := d.GetUserInfo(ctx)
			if err != nil {
				return "", nil, recoverStepError{"Failed to get user information", err}
			}
			return username, map[string]string{
				"client_id":     d.AppKey,
				"client_secret": d.AppSecret,
				"token":         `{"access_token":"` + d.AccessToken + `","token_type":"bearer","refresh_token":"` + d.Addition.RefreshToken + `","expiry":"` + tokenExpiry(3*time.Hour+50*time.Minute) + `.780385354Z"}`,
			}, nil
		},
	},
	recoverOnedrive: {
		rcloneType: "onedrive",
		notifyName: "Onedrive",
		suffix:     "onedrive",
		connect: func(ctx context.Context, code string) (string, map[string]string, error) {
			d := onedrive.GetConfig()
			d.Code = code
			if err := d.Init(ctx); err != nil {
				return "", nil, recoverStepError{"Initialization failure", err}
			}
			username, driveID, driveType, err := d.GetInfo(ctx)
			if err != nil {
				return "", nil, recoverStepError{"Failed to get user information", err}
			}
			return username, map[string]string{
				"client_id":     d.ClientID,
				"client_secret": d.ClientSecret,
				"token":         `{"access_token":"` + d.AccessToken + `","token_type":"bearer","refresh_token":"` + d.RefreshToken + `","expiry":"` + tokenExpiry(3*time.Hour+50*time.Minute) + `.780385354Z"}`,
				"drive_id":      driveID,
				"drive_type":    driveType,
			}, nil
		},
	},
}

type recoverStepError struct {
	step string
	err  error
}

func (e recoverStepError) Error() string { return e.step + ": " + e.err.Error() }

func GetRecoverStorage(ctx echo.Context) error {
	t := strings.TrimSuffix(ctx.Param("type"), "/")
	driver, known := recoverDrivers[t]
	if !known {
		return recoverPage(ctx, http.StatusNotFound, "Unknown storage provider")
	}

	state := strings.TrimSuffix(ctx.Param("state"), "/")
	userID, ok := oauthstate.Default.Consume(t, state)
	if !ok {
		logger.Error("refused OAuth callback without a valid state", zap.String("driver", t), zap.String("remote_ip", ctx.RealIP()))
		auditCloudAdd(ctx, "", t, platform.AuditRefused)
		return recoverPage(ctx, http.StatusForbidden, "This sign-in link is invalid or has expired. Close this window and add the storage again from 6DAiNAS.")
	}

	code := ctx.QueryParam("code")
	if len(code) == 0 {
		notifyRecover("fail", "Code cannot be empty", "")
		return recoverPage(ctx, http.StatusOK, "Code cannot be empty")
	}

	username, fields, err := driver.connect(context.Background(), code)
	if err != nil {
		step := "Initialization failure"
		if se, ok := err.(recoverStepError); ok {
			step = se.step
		}
		logger.Error("cloud storage sign-in failed", zap.String("driver", t), zap.Error(err))
		notifyRecover("fail", step, "")
		auditCloudAdd(ctx, userID, t, platform.AuditFailed)
		return recoverPage(ctx, http.StatusOK, err.Error())
	}

	configs, err := service.MyService.Storage().GetConfig()
	if err != nil {
		logger.Error("failed to get rclone config", zap.Error(err), zap.String("driver", t))
		notifyRecover("fail", "Failed to get rclone config", "")
		return recoverPage(ctx, http.StatusOK, "Failed to get rclone config: "+err.Error())
	}
	for _, v := range configs.Remotes {
		cf, err := service.MyService.Storage().GetConfigByName(v)
		if err != nil {
			logger.Error("then get config by name error: ", zap.Error(err), zap.Any("name", v))
			continue
		}
		if cf["type"] == driver.rcloneType && cf["username"] == username {
			if err := service.MyService.Storage().CheckAndMountByName(v); err != nil {
				logger.Error("check and mount by name error: ", zap.Error(err), zap.Any("name", cf["username"]))
			}
			notifyRecover("warn", "The same configuration has been added", "")
			return recoverPage(ctx, http.StatusOK, "The same configuration has been added")
		}
	}

	name := remoteName(username, driver.suffix)
	fields["username"] = username
	fields["mount_point"] = "/mnt/" + name
	service.MyService.Storage().CreateConfig(fields, name, driver.rcloneType)
	service.MyService.Storage().MountStorage("/mnt/"+name, name+":")
	logger.Info("cloud storage added", zap.String("driver", t), zap.String("name", name), zap.String("requested_by_user_id", userID))
	notifyRecover("success", "Success", driver.notifyName)
	auditCloudAdd(ctx, userID, "/mnt/"+name, platform.AuditOK)

	return recoverPage(ctx, http.StatusOK, "Just close the page")
}
