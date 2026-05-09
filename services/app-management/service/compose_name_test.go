package service

// Internal tests for name-inference helpers (sanitizeComposeName, inferNameFromYAML,
// injectNameIntoYAML) and the auto-heal path inside NewComposeAppFromYAML.
// Lives in package service (not service_test) to access unexported functions.

import (
	"testing"
)

// ── sanitizeComposeName ────────────────────────────────────────────────────────

func TestSanitizeComposeName(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"AdGuard Home", "adguard-home"},
		{"My App 2025!", "my-app-2025"},
		{"  spaces  ", "spaces"},
		{"UPPERCASE", "uppercase"},
		{"a--b", "a-b"},
		{"---leading", "leading"},
		{"trailing---", "trailing"},
		{"valid-name_1", "valid-name_1"},  // hyphen + underscore both preserved
		{"valid_underscore", "valid_underscore"},
		{"", ""},
		{"123", "123"},
		{"a", "a"},
		// 64-char input should be capped at 63
		{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
	}

	for _, tc := range tests {
		got := sanitizeComposeName(tc.in)
		if got != tc.want {
			t.Errorf("sanitizeComposeName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// ── inferNameFromYAML ─────────────────────────────────────────────────────────

func TestInferNameFromYAML_XCasaosTitle(t *testing.T) {
	yamlInput := []byte(`
x-casaos:
  title:
    custom: "AdGuard Home"
services:
  adguard:
    image: adguard/adguardhome
`)
	got := inferNameFromYAML(yamlInput)
	if got != "adguard-home" {
		t.Errorf("expected 'adguard-home', got %q", got)
	}
}

func TestInferNameFromYAML_XCasaosEnUsTitle(t *testing.T) {
	yamlInput := []byte(`
x-casaos:
  title:
    en_us: "Jellyfin"
services:
  jellyfin:
    image: jellyfin/jellyfin
`)
	got := inferNameFromYAML(yamlInput)
	if got != "jellyfin" {
		t.Errorf("expected 'jellyfin', got %q", got)
	}
}

func TestInferNameFromYAML_ContainerName(t *testing.T) {
	yamlInput := []byte(`
services:
  svc:
    image: nginx:latest
    container_name: my-nginx
`)
	got := inferNameFromYAML(yamlInput)
	if got != "my-nginx" {
		t.Errorf("expected 'my-nginx', got %q", got)
	}
}

func TestInferNameFromYAML_ServiceKey(t *testing.T) {
	yamlInput := []byte(`
services:
  pihole:
    image: pihole/pihole
`)
	got := inferNameFromYAML(yamlInput)
	if got != "pihole" {
		t.Errorf("expected 'pihole', got %q", got)
	}
}

func TestInferNameFromYAML_Empty(t *testing.T) {
	got := inferNameFromYAML([]byte(`services: {}`))
	if got != "" {
		t.Errorf("expected empty string for bare services, got %q", got)
	}
}

func TestInferNameFromYAML_InvalidYAML(t *testing.T) {
	got := inferNameFromYAML([]byte(":::not valid yaml:::"))
	if got != "" {
		t.Errorf("expected empty string for invalid YAML, got %q", got)
	}
}

// ── injectNameIntoYAML ────────────────────────────────────────────────────────

func TestInjectNameIntoYAML(t *testing.T) {
	in := []byte(`
services:
  app:
    image: nginx
`)
	out := injectNameIntoYAML(in, "my-nginx")
	// Re-parse and confirm name is set
	got := getNameFrom(out)
	if got != "my-nginx" {
		t.Errorf("getNameFrom after injection = %q, want 'my-nginx'", got)
	}
}

func TestInjectNameIntoYAML_OverwritesExisting(t *testing.T) {
	in := []byte(`
name: old-name
services:
  app:
    image: nginx
`)
	out := injectNameIntoYAML(in, "new-name")
	if got := getNameFrom(out); got != "new-name" {
		t.Errorf("expected 'new-name', got %q", got)
	}
}

// ── NewComposeAppFromYAML auto-heal ───────────────────────────────────────────

func TestNewComposeAppFromYAML_AutoInfersNameFromTitle(t *testing.T) {
	yamlInput := []byte(`
x-casaos:
  title:
    custom: "AdGuard Home"
  icon: https://example.com/icon.png
  scheme: http
  port_map: "3000"
services:
  adguard:
    image: adguard/adguardhome
    container_name: adguard-home
`)
	app, err := NewComposeAppFromYAML(yamlInput, true, true)
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if app.Name != "adguard-home" {
		t.Errorf("app.Name = %q, want 'adguard-home'", app.Name)
	}
}

func TestNewComposeAppFromYAML_AutoInfersNameFromServiceKey(t *testing.T) {
	yamlInput := []byte(`
services:
  pihole:
    image: pihole/pihole
`)
	app, err := NewComposeAppFromYAML(yamlInput, true, true)
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if app.Name != "pihole" {
		t.Errorf("app.Name = %q, want 'pihole'", app.Name)
	}
}

func TestNewComposeAppFromYAML_RejectsCompletelyNameless(t *testing.T) {
	// No name, no title, no services — cannot infer anything.
	yamlInput := []byte(`
version: "3"
volumes:
  data: {}
`)
	_, err := NewComposeAppFromYAML(yamlInput, true, true)
	if err == nil {
		t.Error("expected ErrComposeAppNameMissing, got nil")
	}
}

func TestNewComposeAppFromYAML_ExplicitNameTakesPrecedence(t *testing.T) {
	yamlInput := []byte(`
name: explicit-name
x-casaos:
  title:
    custom: "Should Not Override"
services:
  app:
    image: nginx
`)
	app, err := NewComposeAppFromYAML(yamlInput, true, true)
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if app.Name != "explicit-name" {
		t.Errorf("app.Name = %q, want 'explicit-name'", app.Name)
	}
}
