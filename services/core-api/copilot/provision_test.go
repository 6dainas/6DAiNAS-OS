package copilot

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestProvisionStatusSecureReadyAndSanitizedMapping(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	path := filepath.Join(t.TempDir(), "status.json")
	cfg := DefaultConfig()
	cfg.ProvisionStatusPath = path
	normalized, err := normalizeConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	writeProvisionStatus(t, path, provisionStatusFile{
		State: "ready", Ready: true, Runtime: "online", ModelState: "installed",
		Detail: "do-not-expose-detail", Model: cfg.Model, ModelDigest: cfg.ModelDigest,
		Endpoint: cfg.Endpoint, RetryCommand: "do-not-expose-command", UpdatedAt: now.Format(time.RFC3339),
	}, 0o600, now)
	verifier := &fileProvisionVerifier{ownerUID: uint32(os.Geteuid()), now: func() time.Time { return now }}
	result := verifier.check(normalized)
	if !result.ready || result.state != "ready" || strings.Contains(result.message, "do-not-expose") || result.retryAvailable {
		t.Fatalf("unexpected secure provision result: %+v", result)
	}

	mappings := []struct {
		source string
		state  string
		retry  bool
	}{
		{source: "provisioning", state: "provisioning"},
		{source: "disabled", state: "admin_disabled"},
		{source: "unsupported_arch", state: "unsupported"},
		{source: "insufficient_resources", state: "insufficient_resources", retry: true},
		{source: "model_missing", state: "model_missing", retry: true},
		{source: "model_invalid", state: "model_mismatch", retry: true},
		{source: "runtime_offline", state: "provider_unavailable", retry: true},
	}
	for _, mapping := range mappings {
		t.Run(mapping.source, func(t *testing.T) {
			writeProvisionStatus(t, path, provisionStatusFile{
				State: mapping.source, Ready: false, Runtime: "offline", ModelState: "missing",
				Detail: "private detail", Model: cfg.Model, ModelDigest: cfg.ModelDigest,
				Endpoint: cfg.Endpoint, RetryCommand: "private retry command", UpdatedAt: now.Format(time.RFC3339),
			}, 0o600, now)
			result := verifier.check(normalized)
			if result.ready || result.state != mapping.state || result.retryAvailable != mapping.retry || strings.Contains(result.message, "private") {
				t.Fatalf("unexpected mapping: %+v", result)
			}
		})
	}
}

func TestProvisionStatusRejectsUnsafeFiles(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	directory := t.TempDir()
	securePath := filepath.Join(directory, "secure.json")
	status := provisionStatusFile{
		State: "ready", Ready: true, Runtime: "online", ModelState: "installed",
		Model: defaultModel, ModelDigest: defaultModelDigest, Endpoint: defaultEndpoint,
		UpdatedAt: now.Format(time.RFC3339),
	}
	writeProvisionStatus(t, securePath, status, 0o600, now)
	verifier := &fileProvisionVerifier{ownerUID: uint32(os.Geteuid()), now: func() time.Time { return now }}

	tests := []struct {
		name    string
		prepare func(string)
	}{
		{name: "wrong_owner", prepare: func(string) { verifier.ownerUID = uint32(os.Geteuid()) + 1 }},
		{name: "symlink", prepare: func(path string) {
			verifier.ownerUID = uint32(os.Geteuid())
			if err := os.Symlink(securePath, path); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "world_writable", prepare: func(path string) {
			verifier.ownerUID = uint32(os.Geteuid())
			writeProvisionStatus(t, path, status, 0o666, now)
		}},
		{name: "stale_ready", prepare: func(path string) {
			verifier.ownerUID = uint32(os.Geteuid())
			stale := status
			stale.UpdatedAt = now.Add(-24 * time.Hour).Format(time.RFC3339)
			writeProvisionStatus(t, path, stale, 0o600, now)
		}},
		{name: "forged_ready_flag", prepare: func(path string) {
			verifier.ownerUID = uint32(os.Geteuid())
			forged := status
			forged.Ready = false
			writeProvisionStatus(t, path, forged, 0o600, now)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(directory, test.name+".json")
			if test.name == "wrong_owner" {
				path = securePath
			}
			test.prepare(path)
			cfg := DefaultConfig()
			cfg.ProvisionStatusPath = path
			normalized, err := normalizeConfig(cfg)
			if err != nil {
				t.Fatal(err)
			}
			result := verifier.check(normalized)
			if result.ready || result.state != "provider_unavailable" || !result.retryAvailable {
				t.Fatalf("unsafe status was trusted: %+v", result)
			}
		})
	}
}

func TestProvisionStatusReadyMustMatchConfiguredModelAndEndpoint(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	path := filepath.Join(t.TempDir(), "status.json")
	cfg := DefaultConfig()
	cfg.ProvisionStatusPath = path
	normalized, _ := normalizeConfig(cfg)
	status := provisionStatusFile{
		State: "ready", Ready: true, Runtime: "online", ModelState: "installed",
		Model: cfg.Model, ModelDigest: "sha256:" + strings.Repeat("0", 64), Endpoint: cfg.Endpoint,
		UpdatedAt: now.Format(time.RFC3339),
	}
	writeProvisionStatus(t, path, status, 0o600, now)
	verifier := &fileProvisionVerifier{ownerUID: uint32(os.Geteuid()), now: func() time.Time { return now }}
	result := verifier.check(normalized)
	if result.ready || result.state != "model_mismatch" || !result.retryAvailable {
		t.Fatalf("mismatched ready status was trusted: %+v", result)
	}
}

func TestChatDoesNotProbeOrGenerateWhenProvisionGateFails(t *testing.T) {
	cfg, _ := normalizeConfig(DefaultConfig())
	var calls atomic.Int32
	backend := &fakeProvider{
		probeFunc: func(context.Context) (providerSnapshot, *ServiceError) {
			calls.Add(1)
			return providerSnapshot{}, nil
		},
		chatFunc: func(context.Context, []Message) (ChatResponse, *ServiceError) {
			calls.Add(1)
			return ChatResponse{}, nil
		},
	}
	service := newService(cfg, backend, fakeProvisionVerifier{result: provisionResult{state: "model_mismatch"}})
	_, err := service.Chat(context.Background(), 42, ChatRequest{Messages: []Message{{Role: "user", Content: "hello"}}})
	if err == nil || err.Code != CodeModelUnavailable || calls.Load() != 0 {
		t.Fatalf("failed provision gate reached provider: err=%v calls=%d", err, calls.Load())
	}
}

func writeProvisionStatus(t *testing.T, path string, status provisionStatusFile, mode os.FileMode, modTime time.Time) {
	t.Helper()
	encoded, err := json.Marshal(status)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatal(err)
	}
}
