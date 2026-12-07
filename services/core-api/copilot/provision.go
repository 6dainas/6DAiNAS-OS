package copilot

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	maxProvisionStatusBytes = 16 * 1024
	statusTimeTolerance     = 5 * time.Minute
)

type provisionResult struct {
	ready          bool
	state          string
	message        string
	retryAvailable bool
}

type provisionVerifier interface {
	check(normalizedConfig) provisionResult
}

type fileProvisionVerifier struct {
	ownerUID uint32
	now      func() time.Time
}

type provisionStatusFile struct {
	State        string `json:"state"`
	Ready        bool   `json:"ready"`
	Runtime      string `json:"runtime"`
	ModelState   string `json:"modelState"`
	Detail       string `json:"detail"`
	Model        string `json:"model"`
	ModelDigest  string `json:"modelDigest"`
	Endpoint     string `json:"endpoint"`
	RetryCommand string `json:"retryCommand"`
	UpdatedAt    string `json:"updatedAt"`
}

func newFileProvisionVerifier() *fileProvisionVerifier {
	return &fileProvisionVerifier{ownerUID: 0, now: time.Now}
}

func (verifier *fileProvisionVerifier) check(cfg normalizedConfig) provisionResult {
	status, modTime, err := verifier.read(cfg.ProvisionStatusPath)
	if err != nil || !validProvisionStrings(status) {
		return unavailableProvisionResult()
	}
	updatedAt, err := time.Parse(time.RFC3339, status.UpdatedAt)
	if err != nil || updatedAt.After(verifier.now().Add(statusTimeTolerance)) || absoluteDuration(modTime.Sub(updatedAt)) > statusTimeTolerance {
		return unavailableProvisionResult()
	}
	if status.Ready != (status.State == "ready") {
		return unavailableProvisionResult()
	}

	switch status.State {
	case "ready":
		if status.Runtime != "online" || status.ModelState != "installed" {
			return unavailableProvisionResult()
		}
		if status.Model != cfg.Model || status.ModelDigest != cfg.ModelDigest || status.Endpoint != cfg.Endpoint {
			return provisionResult{state: "model_mismatch", message: "The provisioned Copilot model does not match this OS release.", retryAvailable: true}
		}
		return provisionResult{ready: true, state: "ready", message: "Local AI provisioning is verified."}
	case "provisioning", "validating":
		return provisionResult{state: "provisioning", message: "Local AI provisioning is in progress."}
	case "disabled", "admin_disabled":
		return provisionResult{state: "admin_disabled", message: "Local AI was disabled by administrator policy."}
	case "unsupported_arch", "unsupported":
		return provisionResult{state: "unsupported", message: "Local AI is unsupported on this system architecture."}
	case "insufficient_resources":
		return provisionResult{state: "insufficient_resources", message: "This system does not currently meet the local AI resource requirements.", retryAvailable: true}
	case "model_missing":
		return provisionResult{state: "model_missing", message: "The configured Copilot model is not installed.", retryAvailable: true}
	case "model_invalid", "model_mismatch":
		return provisionResult{state: "model_mismatch", message: "The provisioned Copilot model failed integrity verification.", retryAvailable: true}
	case "runtime_missing", "runtime_offline", "validation_failed", "name_conflict", "provider_unavailable":
		return unavailableProvisionResult()
	default:
		return unavailableProvisionResult()
	}
}

func (verifier *fileProvisionVerifier) read(path string) (provisionStatusFile, time.Time, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return provisionStatusFile{}, time.Time{}, err
	}
	file := os.NewFile(uintptr(fd), path)
	if file == nil {
		_ = unix.Close(fd)
		return provisionStatusFile{}, time.Time{}, errors.New("invalid provision status file descriptor")
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxProvisionStatusBytes || info.Mode().Perm()&0o022 != 0 {
		return provisionStatusFile{}, time.Time{}, errors.New("unsafe provision status file")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != verifier.ownerUID {
		return provisionStatusFile{}, time.Time{}, errors.New("untrusted provision status owner")
	}

	limited := &io.LimitedReader{R: file, N: maxProvisionStatusBytes + 1}
	decoder := json.NewDecoder(limited)
	decoder.DisallowUnknownFields()
	var status provisionStatusFile
	if err := decoder.Decode(&status); err != nil {
		return provisionStatusFile{}, time.Time{}, errors.New("invalid provision status")
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) || limited.N <= 0 {
		return provisionStatusFile{}, time.Time{}, errors.New("invalid provision status envelope")
	}
	return status, info.ModTime(), nil
}

func validProvisionStrings(status provisionStatusFile) bool {
	if len(status.State) == 0 || len(status.State) > 64 || len(status.Runtime) > 32 || len(status.ModelState) > 32 || len(status.Detail) > 256 || len(status.Model) > 128 || len(status.ModelDigest) > 71 || len(status.Endpoint) > 256 || len(status.RetryCommand) > 256 || len(status.UpdatedAt) > 64 {
		return false
	}
	for _, value := range []string{status.State, status.Runtime, status.ModelState, status.Detail, status.Model, status.ModelDigest, status.Endpoint, status.RetryCommand, status.UpdatedAt} {
		if strings.ContainsAny(value, "\x00\r\n") {
			return false
		}
	}
	return true
}

func unavailableProvisionResult() provisionResult {
	return provisionResult{state: "provider_unavailable", message: "Local AI provisioning is unavailable or could not be verified.", retryAvailable: true}
}

func absoluteDuration(value time.Duration) time.Duration {
	if value < 0 {
		return -value
	}
	return value
}
