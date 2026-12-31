package copilot

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	defaultEndpoint              = "http://127.0.0.1:11435"
	defaultModel                 = "qwen3:0.6b"
	defaultModelDigest           = "sha256:7df6b6e09427a769808717c0a93cadc4ae99ed4eb8bf5ca557c90846becea435"
	defaultProvisionStatusPath   = "/var/lib/6dainas-os/ai/status.json"
	defaultMaxMessages           = 12
	defaultMaxMessageBytes       = 2 * 1024
	defaultMaxConversationBytes  = 3 * 1024
	defaultMaxOutputTokens       = 256
	defaultContextTokens         = 4096
	defaultMaxConcurrentRequests = 1
	defaultRequestsPerUserMinute = 4
	defaultStatusTimeoutSeconds  = 2
	defaultChatTimeoutSeconds    = 180

	maxRequestBytes  = 32 * 1024
	maxResponseBytes = 512 * 1024
	maxListedModels  = 64
)

// MaxRequestBodyBytes is the hard HTTP envelope limit. The stricter message
// and aggregate limits are applied after decoding.
const MaxRequestBodyBytes int64 = maxRequestBytes

var modelNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)
var modelDigestPattern = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
var bareDigestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

// Config contains server-owned Copilot settings. None of these values can be
// overridden by an API client.
type Config struct {
	Enabled               bool   `ini:"Enabled"`
	Endpoint              string `ini:"Endpoint"`
	Model                 string `ini:"Model"`
	ModelDigest           string `ini:"ModelDigest"`
	ProvisionStatusPath   string `ini:"ProvisionStatusPath"`
	MaxMessages           int    `ini:"MaxMessages"`
	MaxMessageBytes       int    `ini:"MaxMessageBytes"`
	MaxConversationBytes  int    `ini:"MaxConversationBytes"`
	MaxOutputTokens       int    `ini:"MaxOutputTokens"`
	ContextTokens         int    `ini:"ContextTokens"`
	MaxConcurrentRequests int    `ini:"MaxConcurrentRequests"`
	RequestsPerUserMinute int    `ini:"RequestsPerUserMinute"`
	StatusTimeoutSeconds  int    `ini:"StatusTimeoutSeconds"`
	ChatTimeoutSeconds    int    `ini:"ChatTimeoutSeconds"`
}

// DefaultConfig returns conservative settings for a CPU-only, loopback Ollama
// instance managed by 6DAiNAS-OS.
func DefaultConfig() *Config {
	return &Config{
		Enabled:               true,
		Endpoint:              defaultEndpoint,
		Model:                 defaultModel,
		ModelDigest:           defaultModelDigest,
		ProvisionStatusPath:   defaultProvisionStatusPath,
		MaxMessages:           defaultMaxMessages,
		MaxMessageBytes:       defaultMaxMessageBytes,
		MaxConversationBytes:  defaultMaxConversationBytes,
		MaxOutputTokens:       defaultMaxOutputTokens,
		ContextTokens:         defaultContextTokens,
		MaxConcurrentRequests: defaultMaxConcurrentRequests,
		RequestsPerUserMinute: defaultRequestsPerUserMinute,
		StatusTimeoutSeconds:  defaultStatusTimeoutSeconds,
		ChatTimeoutSeconds:    defaultChatTimeoutSeconds,
	}
}

type normalizedConfig struct {
	Config
	baseURL       *url.URL
	fixedDialAddr string
	statusTimeout time.Duration
	chatTimeout   time.Duration
}

func normalizeConfig(input *Config) (normalizedConfig, error) {
	if input == nil {
		return normalizedConfig{}, errors.New("copilot config is nil")
	}

	cfg := *input
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	cfg.Model = strings.TrimSpace(cfg.Model)
	cfg.ModelDigest = strings.TrimSpace(cfg.ModelDigest)
	cfg.ProvisionStatusPath = strings.TrimSpace(cfg.ProvisionStatusPath)
	if !modelNamePattern.MatchString(cfg.Model) {
		return normalizedConfig{}, errors.New("copilot model name is invalid")
	}
	if !modelDigestPattern.MatchString(cfg.ModelDigest) {
		return normalizedConfig{}, errors.New("copilot model digest is invalid")
	}
	if len(cfg.ProvisionStatusPath) == 0 || len(cfg.ProvisionStatusPath) > 4096 || !filepath.IsAbs(cfg.ProvisionStatusPath) || filepath.Clean(cfg.ProvisionStatusPath) != cfg.ProvisionStatusPath {
		return normalizedConfig{}, errors.New("copilot provision status path is invalid")
	}

	baseURL, dialAddr, err := validateLoopbackEndpoint(cfg.Endpoint)
	if err != nil {
		return normalizedConfig{}, err
	}

	cfg.MaxMessages = boundedOrDefault(cfg.MaxMessages, defaultMaxMessages, defaultMaxMessages)
	cfg.MaxMessageBytes = boundedOrDefault(cfg.MaxMessageBytes, defaultMaxMessageBytes, defaultMaxMessageBytes)
	cfg.MaxConversationBytes = boundedOrDefault(cfg.MaxConversationBytes, defaultMaxConversationBytes, defaultMaxConversationBytes)
	if cfg.MaxConversationBytes < cfg.MaxMessageBytes {
		cfg.MaxConversationBytes = cfg.MaxMessageBytes
	}
	cfg.MaxOutputTokens = boundedOrDefault(cfg.MaxOutputTokens, defaultMaxOutputTokens, defaultMaxOutputTokens)
	// The fixed system prompt, chat template and output reservation require the
	// audited 4096-token context. This may not be weakened by configuration.
	cfg.ContextTokens = defaultContextTokens
	cfg.MaxConcurrentRequests = boundedOrDefault(cfg.MaxConcurrentRequests, defaultMaxConcurrentRequests, 4)
	cfg.RequestsPerUserMinute = boundedOrDefault(cfg.RequestsPerUserMinute, defaultRequestsPerUserMinute, 60)
	cfg.StatusTimeoutSeconds = boundedOrDefault(cfg.StatusTimeoutSeconds, defaultStatusTimeoutSeconds, 10)
	cfg.ChatTimeoutSeconds = boundedOrDefault(cfg.ChatTimeoutSeconds, defaultChatTimeoutSeconds, 300)

	return normalizedConfig{
		Config:        cfg,
		baseURL:       baseURL,
		fixedDialAddr: dialAddr,
		statusTimeout: time.Duration(cfg.StatusTimeoutSeconds) * time.Second,
		chatTimeout:   time.Duration(cfg.ChatTimeoutSeconds) * time.Second,
	}, nil
}

func boundedOrDefault(value, fallback, maximum int) int {
	if value <= 0 {
		return fallback
	}
	if value > maximum {
		return maximum
	}
	return value
}

func validateLoopbackEndpoint(raw string) (*url.URL, string, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, "", errors.New("copilot endpoint is invalid")
	}
	if parsed.Scheme != "http" || parsed.Opaque != "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.ForceQuery {
		return nil, "", errors.New("copilot endpoint must be a plain loopback HTTP URL")
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return nil, "", errors.New("copilot endpoint path is not allowed")
	}
	if parsed.RawPath != "" {
		return nil, "", errors.New("copilot endpoint escaped path is not allowed")
	}

	host := parsed.Hostname()
	port := parsed.Port()
	if host == "" || port == "" {
		return nil, "", errors.New("copilot endpoint requires a literal host and port")
	}
	address, err := netip.ParseAddr(host)
	if err != nil || !address.IsLoopback() {
		return nil, "", errors.New("copilot endpoint must use a literal loopback address")
	}
	portNumber, err := strconv.ParseUint(port, 10, 16)
	if err != nil || portNumber == 0 {
		return nil, "", errors.New("copilot endpoint port is invalid")
	}

	parsed.Path = ""
	parsed.RawPath = ""
	parsed.Host = net.JoinHostPort(address.String(), strconv.FormatUint(portNumber, 10))
	return parsed, parsed.Host, nil
}
