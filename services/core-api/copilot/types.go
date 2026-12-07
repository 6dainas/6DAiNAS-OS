package copilot

import "fmt"

const ProviderOllama = "ollama"

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRequest struct {
	Messages []Message `json:"messages"`
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

type ChatResponse struct {
	Model      string  `json:"model"`
	Message    Message `json:"message"`
	Done       bool    `json:"done"`
	DoneReason string  `json:"done_reason"`
	Usage      Usage   `json:"usage"`
	ElapsedMS  int64   `json:"elapsed_ms"`
}

type AvailableModel struct {
	Name              string `json:"name"`
	Digest            string `json:"digest"`
	SizeBytes         int64  `json:"size_bytes"`
	ParameterSize     string `json:"parameter_size"`
	QuantizationLevel string `json:"quantization_level"`
}

type Limits struct {
	MaxMessages           int `json:"max_messages"`
	MaxMessageBytes       int `json:"max_message_bytes"`
	MaxConversationBytes  int `json:"max_conversation_bytes"`
	MaxOutputTokens       int `json:"max_output_tokens"`
	ContextTokens         int `json:"context_tokens"`
	MaxConcurrentRequests int `json:"max_concurrent_requests"`
	RequestsPerUserMinute int `json:"requests_per_user_minute"`
}

type Status struct {
	Enabled         bool             `json:"enabled"`
	Provider        string           `json:"provider"`
	State           string           `json:"state"`
	Ready           bool             `json:"ready"`
	ConfiguredModel string           `json:"configured_model"`
	AvailableModels []AvailableModel `json:"available_models"`
	Version         string           `json:"version"`
	Limits          Limits           `json:"limits"`
	Message         string           `json:"message"`
	RetryAvailable  bool             `json:"retry_available"`
}

type ErrorCode string

const (
	CodeInvalidRequest      ErrorCode = "invalid_request"
	CodeRateLimited         ErrorCode = "rate_limited"
	CodeCopilotBusy         ErrorCode = "copilot_busy"
	CodeCopilotDisabled     ErrorCode = "copilot_disabled"
	CodeProviderUnavailable ErrorCode = "provider_unavailable"
	CodeModelUnavailable    ErrorCode = "model_unavailable"
	CodeProviderTimeout     ErrorCode = "provider_timeout"
	CodeProviderProtocol    ErrorCode = "provider_protocol_error"
)

// ServiceError is safe to classify at the HTTP boundary. Detail deliberately
// contains no upstream response body or prompt content.
type ServiceError struct {
	Code ErrorCode
}

func (err *ServiceError) Error() string {
	return fmt.Sprintf("copilot request failed: %s", err.Code)
}

func serviceError(code ErrorCode) *ServiceError {
	return &ServiceError{Code: code}
}

func limitsFromConfig(cfg normalizedConfig) Limits {
	return Limits{
		MaxMessages:           cfg.MaxMessages,
		MaxMessageBytes:       cfg.MaxMessageBytes,
		MaxConversationBytes:  cfg.MaxConversationBytes,
		MaxOutputTokens:       cfg.MaxOutputTokens,
		ContextTokens:         cfg.ContextTokens,
		MaxConcurrentRequests: cfg.MaxConcurrentRequests,
		RequestsPerUserMinute: cfg.RequestsPerUserMinute,
	}
}
