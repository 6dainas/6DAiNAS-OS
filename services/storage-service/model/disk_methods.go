package model

import (
	"path/filepath"
	"strings"
	"unicode"

	file "github.com/IceWhaleTech/CasaOS-Common/utils/commonfile"
)

const defaultMountPath = "/media"

// SafeName turns a user-chosen storage name, volume label or disk model into
// a single, harmless path component: letters, digits, `-`, `_` and `.` are
// kept, everything else becomes `_`, and leading dots are removed so the
// result can never be ".", ".." or a hidden directory.
func SafeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	return strings.TrimLeft(b.String(), ".")
}

func (m *LSBLKModel) GetMountPoint(name string) string {
	name = SafeName(name)
	if name == "" {
		name = "Storage_" + SafeName(m.Name)
	}

	if label := SafeName(m.Label); label != "" {
		name += "_" + label
	}

	if diskModel := SafeName(m.Model); diskModel != "" {
		name += "_" + diskModel
	}
	mountPoint := filepath.Join(defaultMountPath, name)
	if file.CheckNotExist(mountPoint) {
		return mountPoint
	}
	return mountPoint + "_" + SafeName(m.Name)
}
