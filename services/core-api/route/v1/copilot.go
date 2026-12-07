package v1

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"sync"

	commonjwt "github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/IceWhaleTech/CasaOS/copilot"
	"github.com/labstack/echo/v4"
)

type copilotBackend interface {
	Status(context.Context) copilot.Status
	Chat(context.Context, int, copilot.ChatRequest) (copilot.ChatResponse, *copilot.ServiceError)
}

var (
	copilotMu      sync.RWMutex
	copilotService copilotBackend
)

func SetCopilotService(service copilotBackend) {
	copilotMu.Lock()
	copilotService = service
	copilotMu.Unlock()
}

func GetCopilotStatus(ctx echo.Context) error {
	if _, ok := authenticatedCopilotUser(ctx); !ok {
		return copilotJSONError(ctx, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
	}
	setCopilotResponseHeaders(ctx)
	service := getCopilotService()
	if service == nil {
		return ctx.JSON(http.StatusOK, map[string]any{"data": copilot.DefaultUnavailableStatus()})
	}
	return ctx.JSON(http.StatusOK, map[string]any{"data": service.Status(ctx.Request().Context())})
}

func PostCopilotChat(ctx echo.Context) error {
	userID, ok := authenticatedCopilotUser(ctx)
	if !ok {
		return copilotJSONError(ctx, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
	}
	setCopilotResponseHeaders(ctx)

	mediaType, _, err := mime.ParseMediaType(ctx.Request().Header.Get(echo.HeaderContentType))
	if err != nil || mediaType != echo.MIMEApplicationJSON {
		return copilotJSONError(ctx, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be application/json.")
	}

	ctx.Request().Body = http.MaxBytesReader(ctx.Response(), ctx.Request().Body, copilot.MaxRequestBodyBytes)
	decoder := json.NewDecoder(ctx.Request().Body)
	decoder.DisallowUnknownFields()
	var request copilot.ChatRequest
	if err := decoder.Decode(&request); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			return copilotJSONError(ctx, http.StatusRequestEntityTooLarge, "request_too_large", "The request body is too large.")
		}
		return copilotJSONError(ctx, http.StatusBadRequest, string(copilot.CodeInvalidRequest), "The request body is invalid.")
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			return copilotJSONError(ctx, http.StatusRequestEntityTooLarge, "request_too_large", "The request body is too large.")
		}
		return copilotJSONError(ctx, http.StatusBadRequest, string(copilot.CodeInvalidRequest), "The request body must contain one JSON object.")
	}

	service := getCopilotService()
	if service == nil {
		return copilotJSONError(ctx, http.StatusServiceUnavailable, string(copilot.CodeProviderUnavailable), "6D AI Copilot is unavailable.")
	}
	response, serviceErr := service.Chat(ctx.Request().Context(), userID, request)
	if serviceErr != nil {
		return writeCopilotServiceError(ctx, serviceErr)
	}
	return ctx.JSON(http.StatusOK, map[string]any{"data": response})
}

func getCopilotService() copilotBackend {
	copilotMu.RLock()
	service := copilotService
	copilotMu.RUnlock()
	return service
}

func authenticatedCopilotUser(ctx echo.Context) (int, bool) {
	claims, ok := ctx.Get("user").(*commonjwt.Claims)
	if !ok || claims == nil || claims.ID <= 0 {
		return 0, false
	}
	return claims.ID, true
}

func setCopilotResponseHeaders(ctx echo.Context) {
	ctx.Response().Header().Set(echo.HeaderCacheControl, "private, no-store")
	ctx.Response().Header().Set(echo.HeaderXContentTypeOptions, "nosniff")
}

func writeCopilotServiceError(ctx echo.Context, err *copilot.ServiceError) error {
	switch err.Code {
	case copilot.CodeInvalidRequest:
		return copilotJSONError(ctx, http.StatusBadRequest, string(err.Code), "The conversation is invalid.")
	case copilot.CodeRateLimited:
		ctx.Response().Header().Set(echo.HeaderRetryAfter, "60")
		return copilotJSONError(ctx, http.StatusTooManyRequests, string(err.Code), "The per-user Copilot rate limit was reached.")
	case copilot.CodeCopilotBusy:
		ctx.Response().Header().Set(echo.HeaderRetryAfter, "1")
		return copilotJSONError(ctx, http.StatusTooManyRequests, string(err.Code), "6D AI Copilot is busy. Try again shortly.")
	case copilot.CodeCopilotDisabled:
		return copilotJSONError(ctx, http.StatusServiceUnavailable, string(err.Code), "6D AI Copilot is disabled.")
	case copilot.CodeModelUnavailable:
		return copilotJSONError(ctx, http.StatusServiceUnavailable, string(err.Code), "The configured Copilot model is unavailable.")
	case copilot.CodeProviderTimeout:
		return copilotJSONError(ctx, http.StatusGatewayTimeout, string(err.Code), "The local AI provider timed out.")
	case copilot.CodeProviderProtocol:
		return copilotJSONError(ctx, http.StatusBadGateway, string(err.Code), "The local AI provider returned an invalid response.")
	default:
		return copilotJSONError(ctx, http.StatusServiceUnavailable, string(copilot.CodeProviderUnavailable), "The local AI provider is unavailable.")
	}
}

func copilotJSONError(ctx echo.Context, status int, code, message string) error {
	setCopilotResponseHeaders(ctx)
	return ctx.JSON(status, map[string]any{
		"message": message,
		"error":   map[string]string{"code": code},
	})
}
