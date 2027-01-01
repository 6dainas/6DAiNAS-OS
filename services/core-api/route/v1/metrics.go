package v1

import (
	"net/http"
	"strings"
	"sync"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/labstack/echo/v4"
	"go.uber.org/zap"

	"github.com/IceWhaleTech/CasaOS/common"
	"github.com/IceWhaleTech/CasaOS/metrics"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/common_err"
	"github.com/IceWhaleTech/CasaOS/service"
)

var metricsStore = sync.OnceValue(func() *metrics.Store { return metrics.NewStore(metrics.DefaultPath()) })

// metricsSettings answers all three routes below. Token is filled only when
// a token was just made, the one time it can be seen.
type metricsSettings struct {
	Enabled  bool   `json:"enabled"`
	HasToken bool   `json:"has_token"`
	Token    string `json:"token,omitempty"`
}

// MetricsHandler serves /metrics to Prometheus (#198).
func MetricsHandler() http.Handler {
	return metrics.Handler(metricsStore(), metrics.NewCollector(common.VERSION, runningServices, func() int {
		return service.MyService.System().GetCPUTemperature()
	}))
}

// runningServices reports for each core service, by its short name, whether
// it runs.
func runningServices() map[string]bool {
	byState, err := service.NewHealthService().Services()
	if err != nil {
		logger.Error("can't tell which services run", zap.Error(err))
		return nil
	}
	services := map[string]bool{}
	for running, units := range byState {
		for _, unit := range *units {
			name := strings.TrimSuffix(unit, ".service")
			if name == "6dainas" {
				name = "core-api"
			}
			services[strings.TrimPrefix(name, "6dainas-")] = running
		}
	}
	return services
}

// GetMetricsSettings tells whether metrics are on.
func GetMetricsSettings(ctx echo.Context) error {
	return answerMetricsSettings(ctx, "", nil)
}

// PutMetricsSettings turns metrics on or off: {"enabled": true}.
func PutMetricsSettings(ctx echo.Context) error {
	var request struct {
		Enabled *bool `json:"enabled"`
	}
	if err := ctx.Bind(&request); err != nil || request.Enabled == nil {
		return ctx.JSON(http.StatusBadRequest, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	token, err := metricsStore().SetEnabled(*request.Enabled)
	return answerMetricsSettings(ctx, token, err)
}

// PostMetricsToken replaces the metrics token.
func PostMetricsToken(ctx echo.Context) error {
	token, err := metricsStore().ReplaceToken()
	return answerMetricsSettings(ctx, token, err)
}

func answerMetricsSettings(ctx echo.Context, token string, err error) error {
	var settings metrics.Settings
	if err == nil {
		settings, err = metricsStore().Load()
	}
	if err != nil {
		logger.Error("failed to read or save the metrics settings", zap.Error(err))
		return ctx.JSON(http.StatusInternalServerError, model.Result{Success: common_err.SERVICE_ERROR, Message: "The metrics settings could not be read or saved."})
	}
	ctx.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return ctx.JSON(http.StatusOK, model.Result{
		Success: common_err.SUCCESS,
		Message: common_err.GetMsg(common_err.SUCCESS),
		Data:    metricsSettings{Enabled: settings.Enabled, HasToken: settings.TokenHash != "", Token: token},
	})
}
