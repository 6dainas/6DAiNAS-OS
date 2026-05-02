package time

import (
	"os/exec"
	"strings"
)

// GetSystemTimeZoneName returns the current system time zone name (e.g. "America/New_York").
func GetSystemTimeZoneName() string {
	out, err := exec.Command("timedatectl", "show", "--property=Timezone", "--value").Output()
	if err == nil {
		tz := strings.TrimSpace(string(out))
		if tz != "" {
			return tz
		}
	}

	// Fallback: read /etc/timezone
	data, err := exec.Command("cat", "/etc/timezone").Output()
	if err == nil {
		tz := strings.TrimSpace(string(data))
		if tz != "" {
			return tz
		}
	}

	return "UTC"
}
