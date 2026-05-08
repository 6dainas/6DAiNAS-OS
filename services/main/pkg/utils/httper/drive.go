package httper

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/go-resty/resty/v2"
	"go.uber.org/zap"
)

// rcloneRCAddr is the rclone RC API TCP address.
// Rclone runs as a daemon via 6dainas-rclone.service with --rc-addr=127.0.0.1:5572.
// Previously used a unix socket at /var/run/rclone/rclone.sock which required
// a separate socket directory and had file-permission complications under
// ProtectSystem=strict. TCP is simpler and works across all configurations.
const rcloneRCAddr = "http://127.0.0.1:5572"

var ErrRcloneNotAvailable = errors.New("rclone is not running (RC API not reachable at " + rcloneRCAddr + ")")

// rcloneProbeEndpoints: tried in order by IsRcloneAvailable.
// Any HTTP response (including non-200) means the daemon is alive.
// /rc/noop returns 404 on rclone v1.60.x-DEV; /core/version is universally available.
var rcloneProbeEndpoints = []string{
	"/core/version", // available in all rclone RC builds
	"/rc/noop",      // available in select rclone builds
}

type MountList struct {
	MountPoints []MountPoints `json:"mountPoints"`
}
type MountPoints struct {
	MountPoint string `json:"MountPoint"`
	Fs         string `json:"Fs"`
	Icon       string `json:"Icon"`
	Name       string `json:"Name"`
}
type MountPoint struct {
	MountPoint string `json:"mount_point"`
	Fs         string `json:"fs"`
	Icon       string `json:"icon"`
	Name       string `json:"name"`
}
type MountResult struct {
	Error string `json:"error"`
	Input struct {
		Fs         string `json:"fs"`
		MountPoint string `json:"mountPoint"`
	} `json:"input"`
	Path   string `json:"path"`
	Status int    `json:"status"`
}

type RemotesResult struct {
	Remotes []string `json:"remotes"`
}

var UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/87.0.4280.88 Safari/537.36"
var DefaultTimeout = time.Second * 30

// IsRcloneAvailable returns true if the rclone RC daemon is reachable.
//
// Uses a version-aware probe chain: any HTTP response (including 404, 405, …)
// counts as "alive" — only a connection-level failure (ECONNREFUSED / timeout)
// returns false. This is required because rclone v1.60.x-DEV returns 404 for
// /rc/noop but the daemon IS running and accepts other RC commands normally.
func IsRcloneAvailable() bool {
	client := &http.Client{Timeout: 2 * time.Second}
	for _, ep := range rcloneProbeEndpoints {
		resp, err := client.Post(rcloneRCAddr+ep, "application/json", nil)
		if err == nil {
			resp.Body.Close()
			return true // any HTTP response = daemon alive
		}
	}
	return false
}

func NewRestyClient() *resty.Client {
	client := resty.New()
	client.SetBaseURL(rcloneRCAddr)
	client.SetRetryCount(3).SetRetryWaitTime(5*time.Second).SetTimeout(DefaultTimeout).SetHeader("User-Agent", UserAgent)
	return client
}

func GetMountList() (MountList, error) {
	if !IsRcloneAvailable() {
		return MountList{}, ErrRcloneNotAvailable
	}
	var result MountList
	res, err := NewRestyClient().R().Post("/mount/listmounts")
	if err != nil {
		return result, err
	}
	if res.StatusCode() != 200 {
		return result, fmt.Errorf("get mount list failed")
	}
	if err := json.Unmarshal(res.Body(), &result); err != nil {
		return result, fmt.Errorf("get mount list: malformed response: %w", err)
	}
	for i := 0; i < len(result.MountPoints); i++ {
		result.MountPoints[i].Fs = result.MountPoints[i].Fs[:len(result.MountPoints[i].Fs)-1]
	}
	return result, nil
}

func Mount(mountPoint string, fs string) error {
	if !IsRcloneAvailable() {
		return ErrRcloneNotAvailable
	}
	res, err := NewRestyClient().R().SetFormData(map[string]string{
		"mountPoint": mountPoint,
		"fs":         fs,
		"mountOpt":   `{"AllowOther": true}`,
		"vfsOpt":     `{"CacheMode": 3}`,
	}).Post("/mount/mount")
	if err != nil {
		return err
	}
	if res.StatusCode() != 200 {
		return fmt.Errorf("mount failed")
	}
	logger.Info("mount then", zap.Any("res", res.Body()))
	return nil
}
func Unmount(mountPoint string) error {
	if !IsRcloneAvailable() {
		return ErrRcloneNotAvailable
	}
	res, err := NewRestyClient().R().SetFormData(map[string]string{
		"mountPoint": mountPoint,
	}).Post("/mount/unmount")
	if err != nil {
		logger.Error("when unmount", zap.Error(err))
		return err
	}
	if res.StatusCode() != 200 {
		logger.Error("then unmount failed", zap.Any("res", res.Body()))
		return fmt.Errorf("unmount failed")
	}

	logger.Info("unmount then", zap.Any("res", res.Body()))
	return nil
}

func CreateConfig(data map[string]string, name, t string) error {
	if !IsRcloneAvailable() {
		return ErrRcloneNotAvailable
	}
	data["config_is_local"] = "false"
	dataStr, _ := json.Marshal(data)
	res, err := NewRestyClient().R().SetFormData(map[string]string{
		"name":       name,
		"parameters": string(dataStr),
		"type":       t,
	}).Post("/config/create")
	logger.Info("when create config then", zap.Any("res", res.Body()))
	if err != nil {
		return err
	}
	if res.StatusCode() != 200 {
		return fmt.Errorf("create config failed")
	}

	return nil
}

func GetConfigByName(name string) (map[string]string, error) {
	if !IsRcloneAvailable() {
		return nil, ErrRcloneNotAvailable
	}
	res, err := NewRestyClient().R().SetFormData(map[string]string{
		"name": name,
	}).Post("/config/get")
	if err != nil {
		return nil, err
	}
	if res.StatusCode() != 200 {
		return nil, fmt.Errorf("create config failed")
	}
	var result map[string]string
	if err := json.Unmarshal(res.Body(), &result); err != nil {
		return nil, fmt.Errorf("get config by name: malformed response: %w", err)
	}
	return result, nil
}
func GetAllConfigName() (RemotesResult, error) {
	if !IsRcloneAvailable() {
		return RemotesResult{}, ErrRcloneNotAvailable
	}
	var result RemotesResult
	res, err := NewRestyClient().R().SetFormData(map[string]string{}).Post("/config/listremotes")
	if err != nil {
		return result, err
	}
	if res.StatusCode() != 200 {
		return result, fmt.Errorf("get config failed")
	}

	if err := json.Unmarshal(res.Body(), &result); err != nil {
		return result, fmt.Errorf("get all config names: malformed response: %w", err)
	}
	return result, nil
}
func DeleteConfigByName(name string) error {
	if !IsRcloneAvailable() {
		return ErrRcloneNotAvailable
	}
	res, err := NewRestyClient().R().SetFormData(map[string]string{
		"name": name,
	}).Post("/config/delete")
	if err != nil {
		return err
	}
	if res.StatusCode() != 200 {
		return fmt.Errorf("delete config failed")
	}
	return nil
}
