package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/ioutil"
	"net"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unsafe"

	http2 "github.com/iampmpksamy/6dainas-os/common/utils/http"
	"github.com/iampmpksamy/6dainas-os/common/utils/port"
	"github.com/iampmpksamy/6dainas-os/services/main/common"
	"github.com/iampmpksamy/6dainas-os/services/main/model"
	"github.com/iampmpksamy/6dainas-os/services/main/pkg/config"
	"github.com/iampmpksamy/6dainas-os/services/main/pkg/utils"
	"github.com/iampmpksamy/6dainas-os/services/main/pkg/utils/common_err"
	"github.com/iampmpksamy/6dainas-os/services/main/pkg/utils/httper"
	"github.com/iampmpksamy/6dainas-os/services/main/pkg/utils/version"
	"github.com/iampmpksamy/6dainas-os/services/main/service"
	model2 "github.com/iampmpksamy/6dainas-os/services/main/service/model"
	"github.com/iampmpksamy/6dainas-os/services/main/types"
	"github.com/labstack/echo/v4"
	"github.com/tidwall/gjson"
)

// @Summary check version
// @Produce  application/json
// @Accept application/json
// @Tags sys
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /sys/version/check [get]
func GetSystemCheckVersion(ctx echo.Context) error {
	need, version := version.IsNeedUpdate(service.MyService.SystemVersion().GetVersion())
	if need {
		installLog := model2.AppNotify{}
		installLog.State = 0
		installLog.Message = "New version " + version.Version + " is ready, ready to upgrade"
		installLog.Type = types.NOTIFY_TYPE_NEED_CONFIRM
		installLog.CreatedAt = strconv.FormatInt(time.Now().Unix(), 10)
		installLog.UpdatedAt = strconv.FormatInt(time.Now().Unix(), 10)
		installLog.Name = "6DAiNAS-OS System"
		service.MyService.Notify().AddLog(installLog)
	}
	data := make(map[string]interface{}, 3)
	data["need_update"] = need
	data["version"] = version
	data["current_version"] = common.VERSION
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: data})
}

// @Summary 系统信息
// @Produce  application/json
// @Accept application/json
// @Tags sys
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /sys/update [post]
func SystemUpdate(ctx echo.Context) error {
	need, version := version.IsNeedUpdate(service.MyService.SystemVersion().GetVersion())
	if need {
		service.MyService.System().UpdateSystemVersion(version.Version)
	}
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS)})
}

// @Summary  get logs
// @Produce  application/json
// @Accept application/json
// @Tags sys
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /sys/error/logs [get]
func GetCasaOSErrorLogs(ctx echo.Context) error {
	line, _ := strconv.Atoi(utils.DefaultQuery(ctx, "line", "100"))
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: service.MyService.System().GetCasaOSLogs(line)})
}

// 系统配置
func GetSystemConfigDebug(ctx echo.Context) error {
	array := service.MyService.System().GetSystemConfigDebug()
	disk := service.MyService.System().GetDiskInfo()
	sys := service.MyService.System().GetSysInfo()
	version := service.MyService.SystemVersion().GetVersion()
	var bugContent string = fmt.Sprintf(`
	 - OS: %s
	 - 6DAiNAS-OS Version: %s
	 - Disk Total: %v
	 - Disk Used: %v
	 - System Info: %s
	 - Remote Version: %s
	 - Browser: $Browser$
	 - Version: $Version$
`, sys.OS, common.VERSION, disk.Total>>20, disk.Used>>20, array, version.Version)

	//	array = append(array, fmt.Sprintf("disk,total:%v,used:%v,UsedPercent:%v", disk.Total>>20, disk.Used>>20, disk.UsedPercent))

	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: bugContent})
}

// @Summary get casaos server port
// @Produce  application/json
// @Accept application/json
// @Tags sys
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /sys/port [get]
func GetCasaOSPort(ctx echo.Context) error {
	return ctx.JSON(http.StatusOK,
		model.Result{
			Success: common_err.SUCCESS,
			Message: common_err.GetMsg(common_err.SUCCESS),
			Data:    config.ServerInfo.HttpPort,
		})
}

// @Summary edit casaos server port
// @Produce  application/json
// @Accept application/json
// @Tags sys
// @Security ApiKeyAuth
// @Param port json string true "port"
// @Success 200 {string} string "ok"
// @Router /sys/port [put]
func PutCasaOSPort(ctx echo.Context) error {
	json := make(map[string]string)
	ctx.Bind(&json)
	portStr := json["port"]
	portNumber, err := strconv.Atoi(portStr)
	if err != nil {
		return ctx.JSON(common_err.SERVICE_ERROR,
			model.Result{
				Success: common_err.SERVICE_ERROR,
				Message: err.Error(),
			})
	}

	isAvailable := port.IsPortAvailable(portNumber, "tcp")
	if !isAvailable {
		return ctx.JSON(common_err.SERVICE_ERROR,
			model.Result{
				Success: common_err.PORT_IS_OCCUPIED,
				Message: common_err.GetMsg(common_err.PORT_IS_OCCUPIED),
			})
	}
	service.MyService.System().UpSystemPort(strconv.Itoa(portNumber))
	return ctx.JSON(http.StatusOK,
		model.Result{
			Success: common_err.SUCCESS,
			Message: common_err.GetMsg(common_err.SUCCESS),
		})
}

// GetServerInfo returns safe server configuration fields (port, run mode, USB mount policy).
func GetServerInfo(ctx echo.Context) error {
	data := map[string]string{
		"http_port":      config.ServerInfo.HttpPort,
		"run_mode":       config.ServerInfo.RunMode,
		"usb_auto_mount": config.ServerInfo.USBAutoMount,
	}
	return ctx.JSON(http.StatusOK, model.Result{
		Success: common_err.SUCCESS,
		Message: common_err.GetMsg(common_err.SUCCESS),
		Data:    data,
	})
}

// PutServerInfo updates writable server configuration fields (http_port, usb_auto_mount).
func PutServerInfo(ctx echo.Context) error {
	body := make(map[string]string)
	if err := ctx.Bind(&body); err != nil {
		return ctx.JSON(http.StatusBadRequest, model.Result{
			Success: common_err.SERVICE_ERROR,
			Message: err.Error(),
		})
	}
	if portStr, ok := body["http_port"]; ok && portStr != "" {
		portNumber, err := strconv.Atoi(portStr)
		if err != nil || portNumber < 1 || portNumber > 65535 {
			return ctx.JSON(http.StatusBadRequest, model.Result{
				Success: common_err.SERVICE_ERROR,
				Message: "invalid port number",
			})
		}
		service.MyService.System().UpSystemPort(strconv.Itoa(portNumber))
	}
	if usbState, ok := body["usb_auto_mount"]; ok {
		service.MyService.System().UpUSBAutoMount(usbState)
	}
	return ctx.JSON(http.StatusOK, model.Result{
		Success: common_err.SUCCESS,
		Message: common_err.GetMsg(common_err.SUCCESS),
	})
}

// @Summary active killing casaos
// @Produce  application/json
// @Accept application/json
// @Tags sys
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /sys/restart [post]
func PostKillCasaOS(ctx echo.Context) error {
	os.Exit(0)
	return nil
}

// @Summary get system hardware info
// @Produce  application/json
// @Accept application/json
// @Tags sys
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /sys/hardware/info [get]
func GetSystemHardwareInfo(ctx echo.Context) error {
	data := make(map[string]string, 1)
	data["drive_model"] = service.MyService.System().GetDeviceTree()
	data["arch"] = runtime.GOARCH

	if cpu := service.MyService.System().GetCpuInfo(); len(cpu) > 0 {
		return ctx.JSON(http.StatusOK,
			model.Result{
				Success: common_err.SUCCESS,
				Message: common_err.GetMsg(common_err.SUCCESS),
				Data:    data,
			})
	}
	return nil
}

// @Summary system utilization
// @Produce  application/json
// @Accept application/json
// @Tags sys
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /sys/utilization [get]
//
// NOTE: response keys are intentionally aligned with the socket broadcast
// (6dainas:system:utilization) so that SET_HARDWARE_INFO and MERGE_HARDWARE_INFO
// in the Vuex store use the same key namespace.  Both the CPU widget (reads
// sys_cpu) and the Disk widget (reads sys_disk) are populated by this endpoint.
func GetSystemUtilization(ctx echo.Context) error {
	now := time.Now()
	data := make(map[string]interface{})

	// ── CPU ──────────────────────────────────────────────────────────────────
	cpuPct := service.MyService.System().GetCpuPercent()
	num := service.MyService.System().GetCpuCoreNum()
	cpuModel := "arm"
	if cpuList := service.MyService.System().GetCpuInfo(); len(cpuList) > 0 {
		lower := strings.ToLower(strings.TrimSpace(cpuList[0].ModelName))
		if strings.Contains(lower, "intel") {
			cpuModel = "intel"
		} else if strings.Contains(lower, "amd") {
			cpuModel = "amd"
		}
	}
	cpuData := map[string]interface{}{
		"percent":     cpuPct,
		"num":         num,
		"temperature": service.MyService.System().GetCPUTemperature(),
		"power":       service.MyService.System().GetCPUPower(),
		"model":       cpuModel,
	}
	data["sys_cpu"] = cpuData
	// Legacy key kept for backward compat with older widget versions.
	data["cpu"] = cpuData

	// ── Memory ───────────────────────────────────────────────────────────────
	memInfo := service.MyService.System().GetMemInfo()
	data["sys_mem"] = memInfo
	data["mem"] = memInfo

	// ── Network ──────────────────────────────────────────────────────────────
	netList := service.MyService.System().GetNetInfo()
	newNet := []model.IOCountersStat{}
	nets := service.MyService.System().GetNet(true)
	for _, n := range netList {
		for _, netCardName := range nets {
			if n.Name == netCardName {
				item := *(*model.IOCountersStat)(unsafe.Pointer(&n))
				item.State = strings.TrimSpace(service.MyService.System().GetNetState(n.Name))
				item.Time = now.Unix()
				newNet = append(newNet, item)
				break
			}
		}
	}
	data["sys_net"] = newNet
	data["net"] = newNet

	// ── Disk (sys_disk + sys_usb) ─────────────────────────────────────────
	// Populated here so the initial HTTP load shows real disk data without
	// waiting for the first socket broadcast (~2s after mount).
	if diskInfo := service.MyService.System().GetDiskInfo(); diskInfo != nil {
		health := "Healthy"
		if diskInfo.UsedPercent > 95 {
			health = "Warning"
		}
		data["sys_disk"] = map[string]interface{}{
			"size":   diskInfo.Total,
			"used":   diskInfo.Used,
			"avail":  diskInfo.Free,
			"health": health,
		}
	} else {
		data["sys_disk"] = map[string]interface{}{
			"size": uint64(1), "used": uint64(0), "avail": uint64(1), "health": "Unknown",
		}
	}
	data["sys_usb"] = []interface{}{} // USB hotplug delivered by local-storage events

	// ── SystemTempMap (additional broadcasted keys) ───────────────────────
	systemMap := service.MyService.Notify().GetSystemTempMap()
	systemMap.Range(func(key, value interface{}) bool {
		data[key.(string)] = value
		return true
	})

	// Timestamp so Vuex stale-guard can compare against socket payload _ts.
	data["_ts"] = now.UnixMilli()

	return ctx.JSON(http.StatusOK, model.Result{
		Success: common_err.SUCCESS,
		Message: common_err.GetMsg(common_err.SUCCESS),
		Data:    data,
	})
}

// @Summary get cpu info
// @Produce  application/json
// @Accept application/json
// @Tags sys
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /sys/cpu [get]
func GetSystemCupInfo(ctx echo.Context) error {
	cpu := service.MyService.System().GetCpuPercent()
	num := service.MyService.System().GetCpuCoreNum()
	data := make(map[string]interface{})
	data["percent"] = cpu
	data["num"] = num
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: data})
}

// @Summary get mem info
// @Produce  application/json
// @Accept application/json
// @Tags sys
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /sys/mem [get]
func GetSystemMemInfo(ctx echo.Context) error {
	mem := service.MyService.System().GetMemInfo()
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: mem})
}

// @Summary get disk info
// @Produce  application/json
// @Accept application/json
// @Tags sys
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /sys/disk [get]
func GetSystemDiskInfo(ctx echo.Context) error {
	disk := service.MyService.System().GetDiskInfo()
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: disk})
}

// @Summary get Net info
// @Produce  application/json
// @Accept application/json
// @Tags sys
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /sys/net [get]
func GetSystemNetInfo(ctx echo.Context) error {
	netList := service.MyService.System().GetNetInfo()
	newNet := []model.IOCountersStat{}
	for _, n := range netList {
		for _, netCardName := range service.MyService.System().GetNet(true) {
			if n.Name == netCardName {
				item := *(*model.IOCountersStat)(unsafe.Pointer(&n))
				item.State = strings.TrimSpace(service.MyService.System().GetNetState(n.Name))
				item.Time = time.Now().Unix()
				newNet = append(newNet, item)
				break
			}
		}
	}

	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: newNet})
}

func GetSystemProxy(ctx echo.Context) error {
	url := ctx.QueryParam("url")
	resp, err := http2.Get(url, 30*time.Second)
	if err != nil {
		return ctx.JSON(http.StatusInternalServerError, model.Result{Success: common_err.SERVICE_ERROR, Message: err.Error()})
	}
	defer resp.Body.Close()
	for k, v := range ctx.Request().Header {
		ctx.Request().Header.Add(k, v[0])
	}
	rda, _ := ioutil.ReadAll(resp.Body)
	//	json.NewEncoder(c.Writer).Encode(json.RawMessage(string(rda)))
	// 响应状态码
	ctx.Response().Writer.WriteHeader(resp.StatusCode)
	// 复制转发的响应Body到响应Body
	io.Copy(ctx.Response().Writer, ioutil.NopCloser(bytes.NewBuffer(rda)))
	return nil
}

func PutSystemState(ctx echo.Context) error {
	state := ctx.Param("state")
	if strings.ToLower(state) == "off" {
		service.MyService.System().SystemShutdown()
	} else if strings.ToLower(state) == "restart" {
		service.MyService.System().SystemReboot()
	}
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: "The operation will be completed shortly."})
}

// @Summary 获取一个可用端口
// @Produce  application/json
// @Accept application/json
// @Tags app
// @Param  type query string true "端口类型 udp/tcp"
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /app/getport [get]
func GetPort(ctx echo.Context) error {
	t := utils.DefaultQuery(ctx, "type", "tcp")
	var p int
	ok := true
	for ok {
		p, _ = port.GetAvailablePort(t)
		ok = !port.IsPortAvailable(p, t)
	}
	// @tiger 这里最好封装成 {'port': ...} 的形式，来体现出参的上下文
	return ctx.JSON(http.StatusOK, &model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: p})
}

// @Summary 检查端口是否可用
// @Produce  application/json
// @Accept application/json
// @Tags app
// @Param  port path int true "端口号"
// @Param  type query string true "端口类型 udp/tcp"
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /app/check/{port} [get]
func PortCheck(ctx echo.Context) error {
	p, _ := strconv.Atoi(ctx.Param("port"))
	t := utils.DefaultQuery(ctx, "type", "tcp")
	return ctx.JSON(http.StatusOK, &model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: port.IsPortAvailable(p, t)})
}

func GetSystemEntry(ctx echo.Context) error {
	entry := service.MyService.System().GetSystemEntry()
	str := json.RawMessage(entry)
	if !gjson.ValidBytes(str) {
		return ctx.JSON(http.StatusInternalServerError, model.Result{Success: common_err.SERVICE_ERROR, Message: entry, Data: json.RawMessage("[]")})
	}
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: str})
}

// GetSystemHealth returns a service-by-service liveness map.
// Callers (dashboard, ops scripts) can use this to display a health panel
// without parsing individual service responses.
func GetSystemHealth(ctx echo.Context) error {
	runtimePath := config.CommonInfo.RuntimePath

	checkAddr := func(filename string) bool {
		addrFile := runtimePath + "/" + filename + ".url"
		content, err := os.ReadFile(addrFile)
		if err != nil || len(content) == 0 {
			return false
		}
		addr := strings.TrimSpace(string(content))
		client := &http.Client{Timeout: 2 * time.Second}
		resp, err := client.Get(addr + "/ping")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}

	checkDocker := func() bool {
		transport := &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", "/var/run/docker.sock")
			},
		}
		client := &http.Client{Timeout: 2 * time.Second, Transport: transport}
		resp, err := client.Get("http://docker/_ping")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}

	health := map[string]bool{
		"gateway":       true, // if this handler runs, gateway is up
		"messagebus":    checkAddr("message-bus"),
		"user_service":  checkAddr("user-service"),
		"appmanagement": checkAddr("app-management"),
		"storage":       checkAddr("local-storage"),
		"rclone":        httper.IsRcloneAvailable(),
		"docker":        checkDocker(),
	}

	allOK := true
	for _, v := range health {
		if !v {
			allOK = false
			break
		}
	}

	status := http.StatusOK
	if !allOK {
		status = http.StatusPartialContent // 206: some services degraded
	}

	return ctx.JSON(status, model.Result{
		Success: common_err.SUCCESS,
		Message: "health",
		Data:    health,
	})
}
