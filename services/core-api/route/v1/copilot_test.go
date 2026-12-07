package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	commonjwt "github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/IceWhaleTech/CasaOS/copilot"
	"github.com/labstack/echo/v4"
)

type fakeCopilotBackend struct {
	userID int
}

func (*fakeCopilotBackend) Status(context.Context) copilot.Status {
	return copilot.Status{
		Enabled: true, Provider: copilot.ProviderOllama, State: "ready", Ready: true,
		ConfiguredModel: "qwen3:0.6b", AvailableModels: []copilot.AvailableModel{}, Version: "0.11.4",
		Limits: copilot.Limits{MaxMessages: 12, MaxMessageBytes: 2048, MaxConversationBytes: 3072, MaxOutputTokens: 256, ContextTokens: 4096, MaxConcurrentRequests: 1, RequestsPerUserMinute: 4},
	}
}

func (backend *fakeCopilotBackend) Chat(_ context.Context, userID int, _ copilot.ChatRequest) (copilot.ChatResponse, *copilot.ServiceError) {
	backend.userID = userID
	return copilot.ChatResponse{Model: "qwen3:0.6b", Message: copilot.Message{Role: "assistant", Content: "ok"}, Done: true, DoneReason: "stop"}, nil
}

func TestCopilotHandlerIgnoresSpoofedUserHeader(t *testing.T) {
	backend := &fakeCopilotBackend{}
	previous := getCopilotService()
	SetCopilotService(backend)
	t.Cleanup(func() { SetCopilotService(previous) })

	e := echo.New()
	request := httptest.NewRequest(http.MethodPost, "/v1/copilot/chat", strings.NewReader(`{"messages":[{"role":"user","content":"hello"}]}`))
	request.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	request.Header.Set("user_id", "999")
	recorder := httptest.NewRecorder()
	ctx := e.NewContext(request, recorder)
	if err := PostCopilotChat(ctx); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusUnauthorized || backend.userID != 0 {
		t.Fatalf("spoofed identity was accepted: status=%d user=%d", recorder.Code, backend.userID)
	}
}

func TestCopilotChatUsesTypedClaimsAndEnvelope(t *testing.T) {
	backend := &fakeCopilotBackend{}
	previous := getCopilotService()
	SetCopilotService(backend)
	t.Cleanup(func() { SetCopilotService(previous) })

	e := echo.New()
	request := httptest.NewRequest(http.MethodPost, "/v1/copilot/chat", strings.NewReader(`{"messages":[{"role":"user","content":"hello"}]}`))
	request.Header.Set(echo.HeaderContentType, "application/json; charset=utf-8")
	recorder := httptest.NewRecorder()
	ctx := e.NewContext(request, recorder)
	ctx.Set("user", &commonjwt.Claims{ID: 42})
	if err := PostCopilotChat(ctx); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusOK || backend.userID != 42 || recorder.Header().Get(echo.HeaderCacheControl) != "private, no-store" {
		t.Fatalf("unexpected response: status=%d user=%d headers=%v", recorder.Code, backend.userID, recorder.Header())
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil || payload["data"] == nil {
		t.Fatalf("missing success envelope: %s (%v)", recorder.Body.String(), err)
	}
}

func TestCopilotStatusNilBackendKeepsParserSafeEnvelope(t *testing.T) {
	previous := getCopilotService()
	SetCopilotService(nil)
	t.Cleanup(func() { SetCopilotService(previous) })

	e := echo.New()
	request := httptest.NewRequest(http.MethodGet, "/v1/copilot/status", nil)
	recorder := httptest.NewRecorder()
	ctx := e.NewContext(request, recorder)
	ctx.Set("user", &commonjwt.Claims{ID: 42})
	if err := GetCopilotStatus(ctx); err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Data copilot.Status `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusOK || payload.Data.State != "provider_unavailable" || payload.Data.Ready || payload.Data.Limits.MaxMessages != 12 || payload.Data.Message == "" {
		t.Fatalf("unexpected fail-safe status: code=%d payload=%+v", recorder.Code, payload.Data)
	}
}

func TestCopilotChatRejectsUnknownAndOversizedBodies(t *testing.T) {
	backend := &fakeCopilotBackend{}
	previous := getCopilotService()
	SetCopilotService(backend)
	t.Cleanup(func() { SetCopilotService(previous) })

	tests := []struct {
		name string
		body string
		want int
	}{
		{name: "unknown", body: `{"messages":[{"role":"user","content":"hello"}],"model":"attacker"}`, want: http.StatusBadRequest},
		{name: "trailing", body: `{"messages":[{"role":"user","content":"hello"}]} {}`, want: http.StatusBadRequest},
		{name: "oversized", body: `{"messages":[{"role":"user","content":"` + strings.Repeat("x", int(copilot.MaxRequestBodyBytes)) + `"}]}`, want: http.StatusRequestEntityTooLarge},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			e := echo.New()
			request := httptest.NewRequest(http.MethodPost, "/v1/copilot/chat", strings.NewReader(test.body))
			request.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			recorder := httptest.NewRecorder()
			ctx := e.NewContext(request, recorder)
			ctx.Set("user", &commonjwt.Claims{ID: 42})
			if err := PostCopilotChat(ctx); err != nil {
				t.Fatal(err)
			}
			if recorder.Code != test.want {
				t.Fatalf("got %d, want %d: %s", recorder.Code, test.want, recorder.Body.String())
			}
			var payload struct {
				Message string `json:"message"`
				Error   struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil || payload.Message == "" || payload.Error.Code == "" {
				t.Fatalf("unsafe error contract: %s (%v)", recorder.Body.String(), err)
			}
		})
	}
}
