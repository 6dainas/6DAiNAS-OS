// Package appstore — Federated AppStore manifest schema (v1.6.0 Sprint.26)
//
// Defines the signed manifest format for apps.6dainas.cloud.
// Each app entry carries version constraints, platform compatibility,
// trust metadata, ARM compatibility flags, and optional AI recommendation
// tags so clients can filter without downloading the full catalogue.
//
// Manifest file: apps.6dainas.cloud/catalogue/v1/manifest.json
// Signing:       Ed25519 detached signature at manifest.json.sig
//
// Validation usage:
//
//	m, err := appstore.ParseManifest(data)
//	if err := m.Verify(pubKey, sig); err != nil { ... }
package appstore

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ManifestVersion is the catalogue schema version.
const ManifestVersion = "1"

// AppCategory classifies apps for UI browsing and AI recommendations.
type AppCategory string

const (
	CategoryMedia     AppCategory = "media"
	CategoryStorage   AppCategory = "storage"
	CategoryNetwork   AppCategory = "network"
	CategorySecurity  AppCategory = "security"
	CategoryDev       AppCategory = "development"
	CategoryAI        AppCategory = "ai"
	CategorySystem    AppCategory = "system"
	CategoryOther     AppCategory = "other"
)

// Platform indicates which CPU architectures an image supports.
type Platform struct {
	OS   string `json:"os"`   // always "linux"
	Arch string `json:"arch"` // "amd64" | "arm64" | "arm/v7"
}

// HealthMetadata describes runtime overhead for pre-install capacity checks.
type HealthMetadata struct {
	MinMemoryMB int `json:"min_memory_mb"`
	MinDiskMB   int `json:"min_disk_mb"`
	CPUWeight   int `json:"cpu_weight"` // 1-10 relative load estimate
}

// RuntimeCompatibility lists 6DAiNAS-OS version constraints.
type RuntimeCompatibility struct {
	MinRuntimeVersion string `json:"min_runtime_version"` // semver, e.g. "1.5.0"
	MaxRuntimeVersion string `json:"max_runtime_version,omitempty"`
}

// AppEntry is a single catalogue entry.
type AppEntry struct {
	// Identity
	ID          string      `json:"id"`           // unique slug e.g. "jellyfin"
	Name        string      `json:"name"`         // display name
	Description string      `json:"description"`
	Category    AppCategory `json:"category"`
	Tags        []string    `json:"tags,omitempty"` // AI recommendation tags
	Icon        string      `json:"icon"`           // URL relative to CDN base

	// Versioning
	Version        string `json:"version"`          // latest available version
	PreviousVersion string `json:"previous_version,omitempty"`

	// Distribution
	DockerImage  string     `json:"docker_image"`
	Platforms    []Platform `json:"platforms"`
	Compose      string     `json:"compose_url,omitempty"` // URL to docker-compose.yml

	// Screenshots
	Screenshots []string `json:"screenshots,omitempty"`

	// Trust
	Publisher    string `json:"publisher"`
	TrustLevel   string `json:"trust_level"`  // "verified" | "community" | "experimental"
	SignatureHash string `json:"signature_hash,omitempty"` // SHA256 of compose file

	// Compatibility
	Runtime   RuntimeCompatibility `json:"runtime_compatibility"`
	Resources HealthMetadata       `json:"resources"`

	// OTA update validation
	UpdateSHA256   string `json:"update_sha256,omitempty"`
	UpdateGPGSig   string `json:"update_gpg_sig,omitempty"`
}

// IsARMCompatible returns true when the entry declares at least one ARM platform.
func (a *AppEntry) IsARMCompatible() bool {
	for _, p := range a.Platforms {
		if strings.HasPrefix(p.Arch, "arm") {
			return true
		}
	}
	return false
}

// Catalogue is the top-level signed manifest.
type Catalogue struct {
	Version     string     `json:"manifest_version"`
	GeneratedAt int64      `json:"generated_at"` // unix-ms
	BaseURL     string     `json:"base_url"`      // CDN base for relative URLs
	Apps        []AppEntry `json:"apps"`
}

// ParseManifest deserialises and validates a raw manifest JSON payload.
func ParseManifest(data []byte) (*Catalogue, error) {
	var c Catalogue
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("appstore: parse manifest: %w", err)
	}
	if c.Version == "" {
		return nil, errors.New("appstore: manifest_version is required")
	}
	if len(c.Apps) == 0 {
		return nil, errors.New("appstore: manifest contains no apps")
	}
	age := time.Since(time.UnixMilli(c.GeneratedAt))
	if age > 48*time.Hour {
		return nil, fmt.Errorf("appstore: manifest is too old (%s)", age.Round(time.Minute))
	}
	return &c, nil
}

// Verify checks an Ed25519 detached signature over the raw manifest bytes.
// pubKey must be the Ed25519 public key distributed with the installer.
func (c *Catalogue) Verify(pubKey ed25519.PublicKey, sig []byte) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("appstore: re-marshal for verify: %w", err)
	}
	if !ed25519.Verify(pubKey, raw, sig) {
		return errors.New("appstore: manifest signature verification failed")
	}
	return nil
}

// Filter returns apps matching the given category (empty = all).
func (c *Catalogue) Filter(category AppCategory, armOnly bool) []AppEntry {
	var out []AppEntry
	for _, app := range c.Apps {
		if category != "" && app.Category != category {
			continue
		}
		if armOnly && !app.IsARMCompatible() {
			continue
		}
		out = append(out, app)
	}
	return out
}
