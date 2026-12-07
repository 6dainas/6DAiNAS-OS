package copilot

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

type Service struct {
	cfg         normalizedConfig
	provider    provider
	provision   provisionVerifier
	limiter     *perUserLimiter
	concurrency chan struct{}
	unavailable bool
}

func New(config *Config) (*Service, error) {
	cfg, err := normalizeConfig(config)
	if err != nil {
		return nil, err
	}
	return newService(cfg, newOllamaClient(cfg), newFileProvisionVerifier()), nil
}

func newService(cfg normalizedConfig, backend provider, provision provisionVerifier) *Service {
	return &Service{
		cfg:         cfg,
		provider:    backend,
		provision:   provision,
		limiter:     newPerUserLimiter(cfg.RequestsPerUserMinute),
		concurrency: make(chan struct{}, cfg.MaxConcurrentRequests),
	}
}

// NewUnavailable creates a fail-closed service for startup configuration
// errors. The cause is intentionally not retained so it cannot reach an API.
func NewUnavailable(config *Config, _ error) *Service {
	fallback := DefaultConfig()
	if config != nil {
		*fallback = *config
		if fallback.Model == "" || !modelNamePattern.MatchString(strings.TrimSpace(fallback.Model)) {
			fallback.Model = defaultModel
		}
		if !modelDigestPattern.MatchString(strings.TrimSpace(fallback.ModelDigest)) {
			fallback.ModelDigest = defaultModelDigest
		}
		// The unavailable service never dials. Normalize against the known-safe
		// endpoint while retaining all non-endpoint operator settings.
		fallback.Endpoint = defaultEndpoint
		fallback.ProvisionStatusPath = defaultProvisionStatusPath
	}
	cfg, err := normalizeConfig(fallback)
	if err != nil {
		cfg, _ = normalizeConfig(DefaultConfig())
	}
	service := newService(cfg, nil, newFileProvisionVerifier())
	service.unavailable = true
	return service
}

// DefaultUnavailableStatus supplies a complete, parser-safe status if startup
// wiring has not installed a service yet.
func DefaultUnavailableStatus() Status {
	cfg, _ := normalizeConfig(DefaultConfig())
	service := newService(cfg, nil, nil)
	service.unavailable = true
	return service.Status(context.Background())
}

func (service *Service) Status(parent context.Context) Status {
	status := Status{
		Enabled:         service.cfg.Enabled,
		Provider:        ProviderOllama,
		State:           "provider_unavailable",
		Ready:           false,
		ConfiguredModel: service.cfg.Model,
		AvailableModels: []AvailableModel{},
		Version:         "",
		Limits:          limitsFromConfig(service.cfg),
		Message:         "The local AI provider is unavailable.",
	}
	if !service.cfg.Enabled {
		status.State = "disabled"
		status.Message = "6D AI Copilot is disabled."
		return status
	}
	if service.unavailable || service.provider == nil {
		return status
	}
	provision := service.provisionStatus()
	if !provision.ready {
		status.State = provision.state
		status.Message = provision.message
		status.RetryAvailable = provision.retryAvailable
		return status
	}

	ctx, cancel := context.WithTimeout(parent, service.cfg.statusTimeout)
	defer cancel()
	snapshot, err := service.provider.probe(ctx)
	if err != nil {
		status.RetryAvailable = true
		return status
	}
	status.AvailableModels = snapshot.models
	status.Version = snapshot.version
	nameFound := false
	for _, model := range snapshot.models {
		if model.Name == service.cfg.Model {
			nameFound = true
		}
		if model.Name == service.cfg.Model && model.Digest == service.cfg.ModelDigest {
			status.State = "ready"
			status.Ready = true
			status.Message = "6D AI Copilot is ready."
			return status
		}
	}
	status.RetryAvailable = true
	if nameFound {
		status.State = "model_mismatch"
		status.Message = "The configured Copilot model failed integrity verification."
	} else {
		status.State = "model_missing"
		status.Message = "The configured Copilot model is not installed."
	}
	return status
}

func (service *Service) Chat(parent context.Context, userID int, request ChatRequest) (ChatResponse, *ServiceError) {
	if !service.cfg.Enabled {
		return ChatResponse{}, serviceError(CodeCopilotDisabled)
	}
	if service.unavailable || service.provider == nil {
		return ChatResponse{}, serviceError(CodeProviderUnavailable)
	}
	if userID <= 0 {
		return ChatResponse{}, serviceError(CodeInvalidRequest)
	}
	if err := validateMessages(request.Messages, service.cfg); err != nil {
		return ChatResponse{}, err
	}
	provision := service.provisionStatus()
	if !provision.ready {
		switch provision.state {
		case "disabled", "admin_disabled":
			return ChatResponse{}, serviceError(CodeCopilotDisabled)
		case "model_missing", "model_mismatch":
			return ChatResponse{}, serviceError(CodeModelUnavailable)
		default:
			return ChatResponse{}, serviceError(CodeProviderUnavailable)
		}
	}
	if !service.limiter.allow(userID) {
		return ChatResponse{}, serviceError(CodeRateLimited)
	}
	select {
	case service.concurrency <- struct{}{}:
		defer func() { <-service.concurrency }()
	default:
		return ChatResponse{}, serviceError(CodeCopilotBusy)
	}

	ctx, cancel := context.WithTimeout(parent, service.cfg.chatTimeout)
	defer cancel()
	verificationContext, verificationCancel := context.WithTimeout(ctx, service.cfg.statusTimeout)
	verificationErr := service.provider.verifyModel(verificationContext, service.cfg.Model, service.cfg.ModelDigest)
	verificationCancel()
	if verificationErr != nil {
		return ChatResponse{}, verificationErr
	}
	started := time.Now()
	response, err := service.provider.chat(ctx, request.Messages)
	if err == nil {
		response.ElapsedMS = time.Since(started).Milliseconds()
	}
	return response, err
}

func (service *Service) provisionStatus() provisionResult {
	if service.provision == nil {
		return unavailableProvisionResult()
	}
	return service.provision.check(service.cfg)
}

func (service *Service) CloseIdleConnections() {
	if service != nil && service.provider != nil {
		service.provider.closeIdleConnections()
	}
}

func validateMessages(messages []Message, cfg normalizedConfig) *ServiceError {
	if len(messages) == 0 || len(messages) > cfg.MaxMessages {
		return serviceError(CodeInvalidRequest)
	}
	totalBytes := 0
	for index, message := range messages {
		expectedRole := "user"
		if index%2 == 1 {
			expectedRole = "assistant"
		}
		if message.Role != expectedRole {
			return serviceError(CodeInvalidRequest)
		}
		if message.Role != "user" && message.Role != "assistant" {
			return serviceError(CodeInvalidRequest)
		}
		messageBytes := len(message.Content)
		if messageBytes == 0 || messageBytes > cfg.MaxMessageBytes || !utf8.ValidString(message.Content) || strings.TrimSpace(message.Content) == "" {
			return serviceError(CodeInvalidRequest)
		}
		totalBytes += messageBytes
		if totalBytes > cfg.MaxConversationBytes {
			return serviceError(CodeInvalidRequest)
		}
	}
	if messages[len(messages)-1].Role != "user" {
		return serviceError(CodeInvalidRequest)
	}
	return nil
}
