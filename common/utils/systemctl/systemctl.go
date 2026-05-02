package systemctl

import (
	"fmt"
	"os/exec"
	"strings"
)

// IsServiceRunning returns true if the named systemd service is active.
func IsServiceRunning(serviceName string) (bool, error) {
	out, err := exec.Command("systemctl", "is-active", serviceName).Output()
	if err != nil {
		// systemctl exits non-zero when service is not active; treat as not running
		return false, nil
	}
	status := strings.TrimSpace(string(out))
	return status == "active", nil
}

// StartService starts a systemd service.
func StartService(serviceName string) error {
	if out, err := exec.Command("systemctl", "start", serviceName).CombinedOutput(); err != nil {
		return fmt.Errorf("failed to start %s: %w: %s", serviceName, err, string(out))
	}
	return nil
}

// StopService stops a systemd service.
func StopService(serviceName string) error {
	if out, err := exec.Command("systemctl", "stop", serviceName).CombinedOutput(); err != nil {
		return fmt.Errorf("failed to stop %s: %w: %s", serviceName, err, string(out))
	}
	return nil
}

// ReloadDaemon runs systemctl daemon-reload.
func ReloadDaemon() error {
	if out, err := exec.Command("systemctl", "daemon-reload").CombinedOutput(); err != nil {
		return fmt.Errorf("daemon-reload failed: %w: %s", err, string(out))
	}
	return nil
}

// IsServiceEnabled returns true if the named systemd service is enabled.
func IsServiceEnabled(serviceName string) (bool, error) {
	out, err := exec.Command("systemctl", "is-enabled", serviceName).Output()
	if err != nil {
		return false, nil
	}
	return strings.TrimSpace(string(out)) == "enabled", nil
}

// ServiceInfo holds the name and running state of a systemd service.
type ServiceInfo struct {
	Name    string
	Running bool
}

// ListServices returns info about loaded systemd services matching the given
// glob pattern (e.g. "6dainas*"). The Running field is true when ACTIVE=active.
func ListServices(pattern string) ([]ServiceInfo, error) {
	out, err := exec.Command(
		"systemctl", "list-units", "--type=service",
		"--no-pager", "--no-legend", "--plain",
		"--state=loaded", pattern,
	).Output()
	if err != nil {
		return nil, fmt.Errorf("systemctl list-units failed: %w", err)
	}

	var services []ServiceInfo
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 && fields[0] != "" {
			services = append(services, ServiceInfo{
				Name:    fields[0],
				Running: fields[2] == "active",
			})
		}
	}
	return services, nil
}
