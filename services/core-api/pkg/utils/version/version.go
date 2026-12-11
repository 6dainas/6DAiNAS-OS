package version

import (
	"strings"

	"github.com/IceWhaleTech/CasaOS/common"
	"github.com/IceWhaleTech/CasaOS/model"
	"golang.org/x/mod/semver"
)

// IsNeedUpdate reports whether the remote version is newer than the running
// one (common.VERSION). Versions are compared as semver, so prereleases
// order correctly: 0.6.0-beta.3 < 0.6.0-beta.9 < 0.6.0-beta.10 < 0.6.0.
// An empty or unparsable remote version never asks for an update.
func IsNeedUpdate(version model.Version) (bool, model.Version) {
	return IsNewer(version.Version, common.VERSION), version
}

// IsNewer reports whether candidate is a newer semver than current. A leading
// "v" is optional on both.
func IsNewer(candidate, current string) bool {
	c, cur := Canonical(candidate), Canonical(current)
	if c == "" || cur == "" {
		return false
	}
	return semver.Compare(c, cur) > 0
}

// Canonical returns v with a "v" prefix if it is valid semver, else "".
func Canonical(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	if !semver.IsValid(v) {
		return ""
	}
	return v
}
