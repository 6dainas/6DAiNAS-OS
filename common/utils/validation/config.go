// Package validation provides a chainable config validator for 6DAiNAS-OS
// services. It is intentionally small and dependency-free so that every service
// can use it without pulling in external packages.
//
// Usage:
//
//	err := validation.New().
//	    RequireNonEmpty("GatewayPort", cfg.Port).
//	    RequirePort("GatewayPort", portInt).
//	    RequireDir("RuntimePath", cfg.RuntimePath).
//	    Validate()
package validation

import (
	"fmt"
	"os"
	"strings"
)

// Validator accumulates field-level errors and reports them all at once via
// Validate(). This lets callers surface every misconfigured field in a single
// startup error instead of one at a time.
type Validator struct {
	errs []string
}

// New returns an empty Validator.
func New() *Validator {
	return &Validator{}
}

func (v *Validator) fail(field, msg string) *Validator {
	v.errs = append(v.errs, fmt.Sprintf("  %s: %s", field, msg))
	return v
}

// RequireNonEmpty fails if value is empty or whitespace-only.
func (v *Validator) RequireNonEmpty(field, value string) *Validator {
	if strings.TrimSpace(value) == "" {
		return v.fail(field, "must not be empty")
	}
	return v
}

// RequirePort fails if port is outside [1, 65535].
func (v *Validator) RequirePort(field string, port int) *Validator {
	if port < 1 || port > 65535 {
		return v.fail(field, fmt.Sprintf("must be 1–65535, got %d", port))
	}
	return v
}

// RequireRange fails if value is outside [min, max] (inclusive).
func (v *Validator) RequireRange(field string, value, min, max int) *Validator {
	if value < min || value > max {
		return v.fail(field, fmt.Sprintf("must be %d–%d, got %d", min, max, value))
	}
	return v
}

// RequireDir fails if path does not exist or is not a directory.
func (v *Validator) RequireDir(field, path string) *Validator {
	info, err := os.Stat(path)
	if err != nil {
		return v.fail(field, fmt.Sprintf("directory %q does not exist: %v", path, err))
	}
	if !info.IsDir() {
		return v.fail(field, fmt.Sprintf("%q exists but is not a directory", path))
	}
	return v
}

// RequireFile fails if path does not exist or is not a regular file.
func (v *Validator) RequireFile(field, path string) *Validator {
	info, err := os.Stat(path)
	if err != nil {
		return v.fail(field, fmt.Sprintf("file %q does not exist: %v", path, err))
	}
	if !info.Mode().IsRegular() {
		return v.fail(field, fmt.Sprintf("%q is not a regular file", path))
	}
	return v
}

// RequireOneOf fails if value is not in the allowed set.
func (v *Validator) RequireOneOf(field, value string, allowed ...string) *Validator {
	for _, a := range allowed {
		if value == a {
			return v
		}
	}
	return v.fail(field, fmt.Sprintf("must be one of [%s], got %q",
		strings.Join(allowed, ", "), value))
}

// RequireMinLen fails if value is shorter than minLen.
func (v *Validator) RequireMinLen(field, value string, minLen int) *Validator {
	if len(value) < minLen {
		return v.fail(field, fmt.Sprintf("must be at least %d characters, got %d", minLen, len(value)))
	}
	return v
}

// OK returns true if no validation errors have been recorded yet.
// Useful for early-exit guards without calling Validate().
func (v *Validator) OK() bool {
	return len(v.errs) == 0
}

// Validate returns nil if all checks passed, or an error listing every failure.
// The returned error message is suitable for printing directly at startup.
func (v *Validator) Validate() error {
	if len(v.errs) == 0 {
		return nil
	}
	return fmt.Errorf("config validation failed:\n%s", strings.Join(v.errs, "\n"))
}
