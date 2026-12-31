package copilot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const systemPrompt = "You are 6D AI Copilot, the private assistant for 6DAiNAS-OS. Give concise, accurate guidance about NAS administration and data safety. Never claim an action was performed, never invent system state, and ask for confirmation before suggesting destructive commands."

type providerSnapshot struct {
	models  []AvailableModel
	version string
}

type provider interface {
	probe(context.Context) (providerSnapshot, *ServiceError)
	verifyModel(context.Context, string, string) *ServiceError
	chat(context.Context, []Message) (ChatResponse, *ServiceError)
	closeIdleConnections()
}

type ollamaClient struct {
	cfg       normalizedConfig
	http      *http.Client
	transport *http.Transport
}

func newOllamaClient(cfg normalizedConfig) *ollamaClient {
	dialer := &net.Dialer{Timeout: 2 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, cfg.fixedDialAddr)
		},
		DisableCompression:    true,
		ForceAttemptHTTP2:     false,
		MaxIdleConns:          2,
		MaxIdleConnsPerHost:   2,
		MaxConnsPerHost:       2,
		IdleConnTimeout:       30 * time.Second,
		ResponseHeaderTimeout: cfg.chatTimeout,
	}
	return &ollamaClient{
		cfg: cfg,
		http: &http.Client{
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		transport: transport,
	}
}

func (client *ollamaClient) closeIdleConnections() {
	client.transport.CloseIdleConnections()
}

func (client *ollamaClient) probe(ctx context.Context) (providerSnapshot, *ServiceError) {
	type tagsResult struct {
		models []AvailableModel
		err    *ServiceError
	}
	type versionResult struct {
		version string
	}

	tagsChannel := make(chan tagsResult, 1)
	versionChannel := make(chan versionResult, 1)
	go func() {
		models, err := client.listModels(ctx)
		tagsChannel <- tagsResult{models: models, err: err}
	}()
	go func() {
		version, _ := client.version(ctx)
		versionChannel <- versionResult{version: version}
	}()

	var tags tagsResult
	var version versionResult
	for received := 0; received < 2; received++ {
		select {
		case tags = <-tagsChannel:
		case version = <-versionChannel:
		case <-ctx.Done():
			return providerSnapshot{}, classifyProviderError(ctx.Err())
		}
	}
	if tags.err != nil {
		return providerSnapshot{}, tags.err
	}
	return providerSnapshot{models: tags.models, version: version.version}, nil
}

func (client *ollamaClient) listModels(ctx context.Context) ([]AvailableModel, *ServiceError) {
	var response struct {
		Models []struct {
			Name    string `json:"name"`
			Model   string `json:"model"`
			Digest  string `json:"digest"`
			Size    int64  `json:"size"`
			Details struct {
				ParameterSize     string `json:"parameter_size"`
				QuantizationLevel string `json:"quantization_level"`
			} `json:"details"`
		} `json:"models"`
	}
	if err := client.getJSON(ctx, "/api/tags", &response); err != nil {
		return nil, err
	}

	seen := make(map[string]struct{}, len(response.Models))
	models := make([]AvailableModel, 0, len(response.Models))
	for _, candidate := range response.Models {
		name := strings.TrimSpace(candidate.Name)
		if name == "" {
			name = strings.TrimSpace(candidate.Model)
		}
		if !modelNamePattern.MatchString(name) {
			continue
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		models = append(models, AvailableModel{
			Name:              name,
			Digest:            safeDigest(candidate.Digest),
			SizeBytes:         nonNegative64(candidate.Size),
			ParameterSize:     safeMetadata(candidate.Details.ParameterSize),
			QuantizationLevel: safeMetadata(candidate.Details.QuantizationLevel),
		})
		if len(models) == maxListedModels {
			break
		}
	}
	sort.Slice(models, func(left, right int) bool { return models[left].Name < models[right].Name })
	return models, nil
}

func (client *ollamaClient) verifyModel(ctx context.Context, expectedName, expectedDigest string) *ServiceError {
	models, err := client.listModels(ctx)
	if err != nil {
		return err
	}
	for _, model := range models {
		if model.Name == expectedName && model.Digest == expectedDigest {
			return nil
		}
	}
	return serviceError(CodeModelUnavailable)
}

func (client *ollamaClient) version(ctx context.Context) (string, *ServiceError) {
	var response struct {
		Version string `json:"version"`
	}
	if err := client.getJSON(ctx, "/api/version", &response); err != nil {
		return "", err
	}
	version := strings.TrimSpace(response.Version)
	if len(version) == 0 || len(version) > 64 {
		return "", serviceError(CodeProviderProtocol)
	}
	for _, character := range version {
		if (character < '0' || character > '9') && (character < 'A' || character > 'Z') && (character < 'a' || character > 'z') && !strings.ContainsRune(".+_-", character) {
			return "", serviceError(CodeProviderProtocol)
		}
	}
	return version, nil
}

func (client *ollamaClient) getJSON(ctx context.Context, path string, target any) *ServiceError {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, client.endpoint(path), nil)
	if err != nil {
		return serviceError(CodeProviderProtocol)
	}
	request.Header.Set("Accept", "application/json")
	response, err := client.http.Do(request)
	if err != nil {
		return classifyProviderError(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return serviceError(CodeProviderUnavailable)
	}
	return decodeProviderJSON(response, target)
}

func (client *ollamaClient) chat(ctx context.Context, messages []Message) (ChatResponse, *ServiceError) {
	type chatOptions struct {
		ContextTokens int     `json:"num_ctx"`
		OutputTokens  int     `json:"num_predict"`
		GPULayers     int     `json:"num_gpu"`
		Temperature   float64 `json:"temperature"`
	}
	type chatPayload struct {
		Model     string      `json:"model"`
		Messages  []Message   `json:"messages"`
		Stream    bool        `json:"stream"`
		Think     bool        `json:"think"`
		KeepAlive string      `json:"keep_alive"`
		Options   chatOptions `json:"options"`
	}

	upstreamMessages := make([]Message, 0, len(messages)+1)
	upstreamMessages = append(upstreamMessages, Message{Role: "system", Content: systemPrompt})
	upstreamMessages = append(upstreamMessages, messages...)
	payload := chatPayload{
		Model:     client.cfg.Model,
		Messages:  upstreamMessages,
		Stream:    false,
		Think:     false,
		KeepAlive: "30s",
		Options: chatOptions{
			ContextTokens: client.cfg.ContextTokens,
			OutputTokens:  client.cfg.MaxOutputTokens,
			GPULayers:     0,
			Temperature:   0.2,
		},
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return ChatResponse{}, serviceError(CodeProviderProtocol)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.endpoint("/api/chat"), bytes.NewReader(encoded))
	if err != nil {
		return ChatResponse{}, serviceError(CodeProviderProtocol)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	response, err := client.http.Do(request)
	if err != nil {
		return ChatResponse{}, classifyProviderError(err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return ChatResponse{}, serviceError(CodeModelUnavailable)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return ChatResponse{}, serviceError(CodeProviderUnavailable)
	}

	var upstream struct {
		Model           string  `json:"model"`
		Message         Message `json:"message"`
		Done            bool    `json:"done"`
		DoneReason      string  `json:"done_reason"`
		PromptEvalCount int     `json:"prompt_eval_count"`
		EvalCount       int     `json:"eval_count"`
	}
	if err := decodeProviderJSON(response, &upstream); err != nil {
		return ChatResponse{}, err
	}
	if upstream.Message.Role != "assistant" || strings.TrimSpace(upstream.Message.Content) == "" || !utf8.ValidString(upstream.Message.Content) || len(upstream.Message.Content) > client.cfg.MaxConversationBytes || !upstream.Done {
		return ChatResponse{}, serviceError(CodeProviderProtocol)
	}

	return ChatResponse{
		Model:      client.cfg.Model,
		Message:    upstream.Message,
		Done:       true,
		DoneReason: safeMetadata(upstream.DoneReason),
		Usage: Usage{
			PromptTokens:     nonNegative(upstream.PromptEvalCount),
			CompletionTokens: nonNegative(upstream.EvalCount),
		},
	}, nil
}

func (client *ollamaClient) endpoint(path string) string {
	endpoint := *client.cfg.baseURL
	endpoint.Path = path
	endpoint.RawPath = ""
	endpoint.RawQuery = ""
	endpoint.Fragment = ""
	return endpoint.String()
}

func decodeProviderJSON(response *http.Response, target any) *ServiceError {
	mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return serviceError(CodeProviderProtocol)
	}

	limited := &io.LimitedReader{R: response.Body, N: maxResponseBytes + 1}
	decoder := json.NewDecoder(limited)
	if err := decoder.Decode(target); err != nil {
		return serviceError(CodeProviderProtocol)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return serviceError(CodeProviderProtocol)
	}
	if limited.N <= 0 {
		return serviceError(CodeProviderProtocol)
	}
	return nil
}

func classifyProviderError(err error) *ServiceError {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return serviceError(CodeProviderTimeout)
	}
	return serviceError(CodeProviderUnavailable)
}

func nonNegative(value int) int {
	if value < 0 {
		return 0
	}
	return value
}

func nonNegative64(value int64) int64 {
	if value < 0 {
		return 0
	}
	return value
}

func safeMetadata(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 64 || !utf8.ValidString(value) {
		return ""
	}
	for _, character := range value {
		if character < 0x20 || character == 0x7f {
			return ""
		}
	}
	return value
}

func safeDigest(value string) string {
	value = strings.TrimSpace(value)
	// Ollama's /api/tags reports the digest as bare hex. Give it the sha256:
	// prefix the configured digest carries, so the two compare equal.
	if bareDigestPattern.MatchString(value) {
		value = "sha256:" + value
	}
	if !modelDigestPattern.MatchString(value) {
		return ""
	}
	return value
}
