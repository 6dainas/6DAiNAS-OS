package copilot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakeProvider struct {
	probeFunc func(context.Context) (providerSnapshot, *ServiceError)
	chatFunc  func(context.Context, []Message) (ChatResponse, *ServiceError)
}

func (provider *fakeProvider) probe(ctx context.Context) (providerSnapshot, *ServiceError) {
	if provider.probeFunc == nil {
		return providerSnapshot{}, nil
	}
	return provider.probeFunc(ctx)
}

func (provider *fakeProvider) verifyModel(ctx context.Context, expectedName, expectedDigest string) *ServiceError {
	if provider.probeFunc == nil {
		return nil
	}
	snapshot, err := provider.probeFunc(ctx)
	if err != nil {
		return err
	}
	for _, model := range snapshot.models {
		if model.Name == expectedName && model.Digest == expectedDigest {
			return nil
		}
	}
	return serviceError(CodeModelUnavailable)
}

func (provider *fakeProvider) chat(ctx context.Context, messages []Message) (ChatResponse, *ServiceError) {
	return provider.chatFunc(ctx, messages)
}

func (*fakeProvider) closeIdleConnections() {}

type fakeProvisionVerifier struct {
	result provisionResult
}

func (verifier fakeProvisionVerifier) check(normalizedConfig) provisionResult {
	return verifier.result
}

func verifiedProvision() provisionVerifier {
	return fakeProvisionVerifier{result: provisionResult{ready: true, state: "ready", message: "verified"}}
}

func TestDefaultConfigContract(t *testing.T) {
	cfg := DefaultConfig()
	if !cfg.Enabled || cfg.Endpoint != "http://127.0.0.1:11435" || cfg.Model != "qwen3:0.6b" || cfg.ModelDigest != defaultModelDigest || cfg.ProvisionStatusPath != defaultProvisionStatusPath {
		t.Fatalf("unexpected provider defaults: %+v", cfg)
	}
	got := []int{cfg.MaxMessages, cfg.MaxMessageBytes, cfg.MaxConversationBytes, cfg.MaxOutputTokens, cfg.ContextTokens, cfg.MaxConcurrentRequests, cfg.RequestsPerUserMinute, cfg.StatusTimeoutSeconds, cfg.ChatTimeoutSeconds}
	want := []int{12, 2048, 3072, 256, 4096, 1, 4, 2, 180}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected limits: got %v want %v", got, want)
	}
}

func TestLoopbackEndpointValidation(t *testing.T) {
	accepted := []string{"http://127.0.0.1:11435", "http://[::1]:11435", "http://127.1.2.3:1/"}
	for _, endpoint := range accepted {
		if _, _, err := validateLoopbackEndpoint(endpoint); err != nil {
			t.Errorf("expected %q to be accepted: %v", endpoint, err)
		}
	}
	rejected := []string{
		"https://127.0.0.1:11435", "http://localhost:11435", "http://10.0.0.2:11435",
		"http://127.0.0.1", "http://user@127.0.0.1:11435", "http://127.0.0.1:11435/api",
		"http://127.0.0.1:11435?next=x", "http://127.0.0.1:11435/#fragment", "http://127.0.0.1:0",
	}
	for _, endpoint := range rejected {
		if _, _, err := validateLoopbackEndpoint(endpoint); err == nil {
			t.Errorf("expected %q to be rejected", endpoint)
		}
	}
}

func TestModelDigestValidationIsStrict(t *testing.T) {
	for _, digest := range []string{"", "7df6b6e0", "sha256:ABCDEF", "sha512:" + strings.Repeat("a", 64), "sha256:" + strings.Repeat("a", 63), "sha256:" + strings.Repeat("g", 64)} {
		cfg := DefaultConfig()
		cfg.ModelDigest = digest
		if _, err := normalizeConfig(cfg); err == nil {
			t.Errorf("invalid digest %q was accepted", digest)
		}
	}
}

func TestChatUsesOnlyServerOwnedOllamaControls(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/api/tags" {
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(`{"models":[{"name":"qwen3:0.6b","digest":"` + defaultModelDigest + `"}]}`))
			return
		}
		if request.Method != http.MethodPost || request.URL.Path != "/api/chat" || request.URL.RawQuery != "" {
			t.Errorf("unexpected request target: %s %s", request.Method, request.URL.String())
		}
		if request.Header.Get("Authorization") != "" || request.Header.Get("Cookie") != "" {
			t.Error("credentials were forwarded to Ollama")
		}
		var payload map[string]any
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Errorf("decode payload: %v", err)
		}
		messages, messagesOK := payload["messages"].([]any)
		options, optionsOK := payload["options"].(map[string]any)
		if payload["model"] != "qwen3:0.6b" || payload["stream"] != false || payload["think"] != false || payload["keep_alive"] != "30s" || !messagesOK || len(messages) != 2 || !optionsOK {
			t.Errorf("unexpected fixed payload: %#v", payload)
		}
		if messagesOK && len(messages) == 2 {
			first, _ := messages[0].(map[string]any)
			second, _ := messages[1].(map[string]any)
			if first["role"] != "system" || first["content"] != systemPrompt || second["role"] != "user" || second["content"] != "hello" {
				t.Errorf("unexpected fixed message sequence: %#v", messages)
			}
		}
		if optionsOK && (options["num_ctx"] != float64(4096) || options["num_predict"] != float64(256) || options["num_gpu"] != float64(0) || options["temperature"] != 0.2) {
			t.Errorf("unexpected fixed options: %#v", options)
		}
		keys := make([]string, 0, len(payload))
		for key := range payload {
			keys = append(keys, key)
		}
		for _, allowed := range []string{"model", "messages", "stream", "think", "keep_alive", "options"} {
			delete(payload, allowed)
		}
		if len(payload) != 0 {
			t.Errorf("unexpected client-controlled fields: %v (original keys %v)", payload, keys)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"model":"ignored","message":{"role":"assistant","content":"hello back"},"done":true,"done_reason":"stop","prompt_eval_count":7,"eval_count":3}`))
	}))
	defer server.Close()

	cfg := DefaultConfig()
	cfg.Endpoint = server.URL
	normalized, err := normalizeConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	service := newService(normalized, newOllamaClient(normalized), verifiedProvision())
	response, serviceErr := service.Chat(context.Background(), 7, ChatRequest{Messages: []Message{{Role: "user", Content: "hello"}}})
	if serviceErr != nil {
		t.Fatal(serviceErr)
	}
	if response.Model != cfg.Model || response.Message.Content != "hello back" || response.DoneReason != "stop" || response.Usage.PromptTokens != 7 || response.Usage.CompletionTokens != 3 || response.ElapsedMS < 0 {
		t.Fatalf("unexpected response: %+v", response)
	}
}

func TestStatusParsesSafeModelInventory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/api/tags":
			_, _ = writer.Write([]byte(`{"models":[{"name":"qwen3:0.6b","digest":"` + defaultModelDigest + `","size":523456789,"details":{"parameter_size":"0.6B","quantization_level":"Q4_K_M"}}]}`))
		case "/api/version":
			_, _ = writer.Write([]byte(`{"version":"0.11.4"}`))
		default:
			writer.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	cfg := DefaultConfig()
	cfg.Endpoint = server.URL
	normalized, err := normalizeConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	service := newService(normalized, newOllamaClient(normalized), verifiedProvision())
	status := service.Status(context.Background())
	if status.State != "ready" || !status.Ready || status.Version != "0.11.4" || len(status.AvailableModels) != 1 {
		t.Fatalf("unexpected status: %+v", status)
	}
	model := status.AvailableModels[0]
	if model.Name != cfg.Model || model.Digest != cfg.ModelDigest || model.SizeBytes != 523456789 || model.ParameterSize != "0.6B" || model.QuantizationLevel != "Q4_K_M" {
		t.Fatalf("unexpected model: %+v", model)
	}
}

func TestStatusReportsConfiguredModelMissing(t *testing.T) {
	cfg, _ := normalizeConfig(DefaultConfig())
	backend := &fakeProvider{probeFunc: func(context.Context) (providerSnapshot, *ServiceError) {
		return providerSnapshot{
			models:  []AvailableModel{{Name: "llama3.2:1b", SizeBytes: 123}},
			version: "0.11.4",
		}, nil
	}}
	status := newService(cfg, backend, verifiedProvision()).Status(context.Background())
	if status.State != "model_missing" || status.Ready || status.ConfiguredModel != "qwen3:0.6b" || len(status.AvailableModels) != 1 {
		t.Fatalf("unexpected model-missing status: %+v", status)
	}
}

func TestStatusRefusesMatchingNameWithWrongDigest(t *testing.T) {
	cfg, _ := normalizeConfig(DefaultConfig())
	backend := &fakeProvider{probeFunc: func(context.Context) (providerSnapshot, *ServiceError) {
		return providerSnapshot{models: []AvailableModel{{Name: cfg.Model, Digest: "sha256:" + strings.Repeat("0", 64)}}}, nil
	}}
	status := newService(cfg, backend, verifiedProvision()).Status(context.Background())
	if status.State != "model_mismatch" || status.Ready || !strings.Contains(status.Message, "integrity") {
		t.Fatalf("digest mismatch was not fail-closed: %+v", status)
	}
}

func TestChatRefusesMatchingNameWithWrongDigest(t *testing.T) {
	var chatCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/api/tags":
			_, _ = writer.Write([]byte(`{"models":[{"name":"qwen3:0.6b","digest":"sha256:` + strings.Repeat("0", 64) + `"}]}`))
		case "/api/chat":
			chatCalls.Add(1)
			_, _ = writer.Write([]byte(`{"message":{"role":"assistant","content":"must not be served"},"done":true}`))
		default:
			writer.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	cfg := DefaultConfig()
	cfg.Endpoint = server.URL
	normalized, err := normalizeConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	service := newService(normalized, newOllamaClient(normalized), verifiedProvision())
	_, serviceErr := service.Chat(context.Background(), 7, ChatRequest{Messages: []Message{{Role: "user", Content: "hello"}}})
	if serviceErr == nil || serviceErr.Code != CodeModelUnavailable || chatCalls.Load() != 0 {
		t.Fatalf("digest mismatch reached generation: err=%v calls=%d", serviceErr, chatCalls.Load())
	}
}

func TestMalformedAndOversizedProviderResponsesAreRejected(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "malformed", body: `{"message":`},
		{name: "oversized", body: `{"message":{"role":"assistant","content":"` + strings.Repeat("x", maxResponseBytes) + `"},"done":true}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.Header().Set("Content-Type", "application/json")
				_, _ = writer.Write([]byte(test.body))
			}))
			defer server.Close()
			cfg := DefaultConfig()
			cfg.Endpoint = server.URL
			normalized, err := normalizeConfig(cfg)
			if err != nil {
				t.Fatal(err)
			}
			client := newOllamaClient(normalized)
			_, serviceErr := client.chat(context.Background(), []Message{{Role: "user", Content: "hello"}})
			if serviceErr == nil || serviceErr.Code != CodeProviderProtocol {
				t.Fatalf("expected provider protocol error, got %v", serviceErr)
			}
		})
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	var followed atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/captured" {
			followed.Store(true)
			return
		}
		http.Redirect(writer, request, "/captured", http.StatusFound)
	}))
	defer server.Close()
	cfg := DefaultConfig()
	cfg.Endpoint = server.URL
	normalized, err := normalizeConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	client := newOllamaClient(normalized)
	_, serviceErr := client.chat(context.Background(), []Message{{Role: "user", Content: "hello"}})
	if serviceErr == nil || serviceErr.Code != CodeProviderUnavailable || followed.Load() {
		t.Fatalf("redirect handling failed: err=%v followed=%v", serviceErr, followed.Load())
	}
}

func TestMessageBoundsAndStrictAlternation(t *testing.T) {
	cfg, _ := normalizeConfig(DefaultConfig())
	valid := []Message{{Role: "user", Content: "one"}, {Role: "assistant", Content: "two"}, {Role: "user", Content: "three"}}
	if err := validateMessages(valid, cfg); err != nil {
		t.Fatalf("valid conversation rejected: %v", err)
	}
	invalid := [][]Message{
		nil,
		{{Role: "assistant", Content: "wrong first role"}},
		{{Role: "user", Content: "one"}, {Role: "user", Content: "not alternating"}},
		{{Role: "user", Content: "one"}, {Role: "assistant", Content: "must end with user"}},
		{{Role: "system", Content: "not allowed"}},
		{{Role: "user", Content: strings.Repeat("x", cfg.MaxMessageBytes+1)}},
		{{Role: "user", Content: "   "}},
	}
	for index, messages := range invalid {
		if err := validateMessages(messages, cfg); err == nil {
			t.Errorf("invalid case %d was accepted", index)
		}
	}
}

func TestPerUserRateLimitAndGlobalConcurrency(t *testing.T) {
	cfg, _ := normalizeConfig(DefaultConfig())
	immediate := &fakeProvider{chatFunc: func(context.Context, []Message) (ChatResponse, *ServiceError) {
		return ChatResponse{Message: Message{Role: "assistant", Content: "ok"}, Done: true}, nil
	}}
	service := newService(cfg, immediate, verifiedProvision())
	request := ChatRequest{Messages: []Message{{Role: "user", Content: "hello"}}}
	for requestNumber := 0; requestNumber < 4; requestNumber++ {
		if _, err := service.Chat(context.Background(), 11, request); err != nil {
			t.Fatalf("request %d unexpectedly failed: %v", requestNumber, err)
		}
	}
	if _, err := service.Chat(context.Background(), 11, request); err == nil || err.Code != CodeRateLimited {
		t.Fatalf("expected per-user rate limit, got %v", err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	blocking := &fakeProvider{chatFunc: func(context.Context, []Message) (ChatResponse, *ServiceError) {
		close(entered)
		<-release
		return ChatResponse{}, nil
	}}
	service = newService(cfg, blocking, verifiedProvision())
	finished := make(chan struct{})
	go func() {
		_, _ = service.Chat(context.Background(), 21, request)
		close(finished)
	}()
	<-entered
	if _, err := service.Chat(context.Background(), 22, request); err == nil || err.Code != CodeCopilotBusy {
		t.Fatalf("expected global busy error, got %v", err)
	}
	close(release)
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("blocking request did not finish")
	}
}

func TestProviderTimeoutIsSafelyClassified(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		select {
		case <-request.Context().Done():
		case <-time.After(100 * time.Millisecond):
		}
	}))
	defer server.Close()
	cfg := DefaultConfig()
	cfg.Endpoint = server.URL
	normalized, _ := normalizeConfig(cfg)
	client := newOllamaClient(normalized)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := client.chat(ctx, []Message{{Role: "user", Content: "secret prompt"}})
	if err == nil || err.Code != CodeProviderTimeout {
		t.Fatalf("expected safe timeout classification, got %v", err)
	}
}

// Ollama's /api/tags reports digests as bare hex, without the sha256: prefix.
func TestStatusAcceptsBareHexDigestFromOllama(t *testing.T) {
	bare := strings.TrimPrefix(defaultModelDigest, "sha256:")
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/api/tags":
			_, _ = writer.Write([]byte(`{"models":[{"name":"qwen3:0.6b","digest":"` + bare + `","size":523456789}]}`))
		case "/api/version":
			_, _ = writer.Write([]byte(`{"version":"0.11.4"}`))
		default:
			writer.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	cfg := DefaultConfig()
	cfg.Endpoint = server.URL
	normalized, err := normalizeConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	client := newOllamaClient(normalized)
	service := newService(normalized, client, verifiedProvision())
	status := service.Status(context.Background())
	if status.State != "ready" || !status.Ready || len(status.AvailableModels) != 1 || status.AvailableModels[0].Digest != defaultModelDigest {
		t.Fatalf("unexpected status: %+v", status)
	}
	if verifyErr := client.verifyModel(context.Background(), cfg.Model, normalized.ModelDigest); verifyErr != nil {
		t.Fatalf("verifyModel refused the bare-hex digest: %+v", verifyErr)
	}
}

func TestSafeDigestRejectsMalformedValues(t *testing.T) {
	for _, value := range []string{"", "sha256:", "abc", strings.Repeat("g", 64), "sha512:" + strings.Repeat("a", 64)} {
		if got := safeDigest(value); got != "" {
			t.Fatalf("safeDigest(%q) = %q, want empty", value, got)
		}
	}
}
