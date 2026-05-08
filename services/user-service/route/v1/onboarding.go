package v1

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/common_err"
	"github.com/iampmpksamy/6dainas-os/services/user-service/model"
	"github.com/iampmpksamy/6dainas-os/services/user-service/service"
	model2 "github.com/iampmpksamy/6dainas-os/services/user-service/service/model"
	"github.com/labstack/echo/v4"
)

// PostUserOnboarding saves onboarding data and marks the user as onboarded.
func PostUserOnboarding(ctx echo.Context) error {
	userIDStr := ctx.Request().Header.Get("user_id")
	userID, err := strconv.Atoi(userIDStr)
	if err != nil || userID == 0 {
		return ctx.JSON(http.StatusUnauthorized,
			model.Result{Success: common_err.VERIFICATION_FAILURE, Message: common_err.GetMsg(common_err.VERIFICATION_FAILURE)})
	}

	var req struct {
		Name       string `json:"name"`
		Email      string `json:"email"`
		Profession string `json:"profession"`
		Experience string `json:"experience"`
		Source     string `json:"source"`
		Usage      string `json:"usage"`
		Payment    string `json:"payment"`
		Feature    string `json:"feature"`
	}
	if err := ctx.Bind(&req); err != nil {
		return ctx.JSON(http.StatusBadRequest,
			model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	if len(req.Name) == 0 || len(req.Email) == 0 {
		return ctx.JSON(http.StatusBadRequest,
			model.Result{Success: common_err.INVALID_PARAMS, Message: "name and email are required"})
	}

	onboarding := model2.OnboardingDBModel{
		UserID:     userID,
		Name:       req.Name,
		Email:      req.Email,
		Profession: req.Profession,
		Experience: req.Experience,
		Source:     req.Source,
		Usage:      req.Usage,
		Payment:    req.Payment,
		Feature:    req.Feature,
	}
	service.MyService.User().SaveOnboarding(onboarding)
	service.MyService.User().SetOnboardingCompleted(userID)

	go syncToAnalytics(req, ctx.RealIP())

	return ctx.JSON(http.StatusOK,
		model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS)})
}

func syncToAnalytics(req struct {
	Name       string `json:"name"`
	Email      string `json:"email"`
	Profession string `json:"profession"`
	Experience string `json:"experience"`
	Source     string `json:"source"`
	Usage      string `json:"usage"`
	Payment    string `json:"payment"`
	Feature    string `json:"feature"`
}, ipAddr string) {
	analyticsURL := os.Getenv("ANALYTICS_URL")
	if analyticsURL == "" {
		// Default for systemd/bare-metal HomeLab deployments where analytics runs on the same host.
		// For Docker deployments set ANALYTICS_URL=http://<analytics-container>:7000 explicitly.
		analyticsURL = "http://localhost:7000"
		fmt.Println("[6DAiNAS] syncToAnalytics: ANALYTICS_URL not set, using default", analyticsURL)
	}

	deviceID := ""
	if raw, err := os.ReadFile("/etc/machine-id"); err == nil {
		sum := sha256.Sum256(raw)
		deviceID = fmt.Sprintf("%x", sum)
	}

	version := os.Getenv("6DAINAS_VERSION")
	if version == "" {
		version = "unknown"
	}

	payload := map[string]interface{}{
		"device_id":    deviceID,
		"name":         req.Name,
		"email":        req.Email,
		"profession":   req.Profession,
		"experience":   req.Experience,
		"source":       req.Source,
		"usage":        req.Usage,
		"payment":      req.Payment,
		"feature":      req.Feature,
		"version":      version,
		"ip_address":   ipAddr,
		"installed_at": time.Now().UTC().Format(time.RFC3339),
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return
	}

	client := &http.Client{Timeout: 10 * time.Second}
	httpReq, err := http.NewRequest(http.MethodPost, analyticsURL+"/api/v1/register", bytes.NewReader(body))
	if err != nil {
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if key := os.Getenv("ANALYTICS_KEY"); key != "" {
		httpReq.Header.Set("X-API-Key", key)
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return
	}
	resp.Body.Close()
}
