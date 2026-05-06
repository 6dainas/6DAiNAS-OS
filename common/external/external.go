package external

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/model"
)

const (
	ManagementURLFilename    = "management.url"
	StaticURLFilename        = "static.url"
	MessageBusAddressFilename = "message-bus.address"
	UserServiceAddressFilename = "user-service.address"
)

// ManagementService is the interface for interacting with the gateway management API.
type ManagementService interface {
	CreateRoute(route *model.Route) error
	// GetPort returns the gateway's current listening port as a JSON string.
	// Return order is (error, portJSON) to match legacy callers.
	GetPort() (error, string)
	ChangePort(req *model.ChangePortRequest) error
}

// NotifyService is the interface for sending notifications via message bus.
type NotifyService interface {
	SendNotify(eventName string, properties map[string]string) error
}

// EventType mirrors the message bus EventType for use in service definitions.
type EventType struct {
	SourceID         string         `json:"sourceID"`
	Name             string         `json:"name"`
	PropertyTypeList []PropertyType `json:"propertyTypeList"`
}

// PropertyType mirrors message bus PropertyType.
type PropertyType struct {
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	Example     *string `json:"example,omitempty"`
}

// GPUInfo holds basic GPU information.
type GPUInfo struct {
	Index       int    `json:"index"`
	UUID        string `json:"uuid"`
	Name        string `json:"name"`
	MemoryTotal uint64 `json:"memoryTotal"`
	MemoryFree  uint64 `json:"memoryFree"`
	MemoryUsed  uint64 `json:"memoryUsed"`
}

// --- ManagementService implementation ---

type managementService struct {
	baseURL    string
	httpClient *http.Client
}

func (m *managementService) ChangePort(req *model.ChangePortRequest) error {
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}

	resp, err := m.httpClient.Post(m.baseURL+"/v1/gateway/port", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("management API returned %d", resp.StatusCode)
	}
	return nil
}

func (m *managementService) GetPort() (error, string) {
	resp, err := m.httpClient.Get(m.baseURL + "/v1/gateway/port")
	if err != nil {
		return err, ""
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err, ""
	}
	return nil, string(body)
}

func (m *managementService) CreateRoute(route *model.Route) error {
	body, err := json.Marshal(route)
	if err != nil {
		return err
	}

	resp, err := m.httpClient.Post(m.baseURL+"/v1/gateway/routes", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("management API returned %d", resp.StatusCode)
	}
	return nil
}

// NewManagementService reads management.url from runtimePath, probes the gateway
// /ping endpoint to confirm it is alive, and removes the file if it is stale.
// Callers that need to survive a gateway restart should use NewManagementServiceWithRetry.
func NewManagementService(runtimePath string) (ManagementService, error) {
	urlFilePath := filepath.Join(runtimePath, ManagementURLFilename)
	data, err := os.ReadFile(urlFilePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", urlFilePath, err)
	}

	baseURL := string(data)
	if baseURL == "" {
		return nil, fmt.Errorf("management URL is empty in %s", urlFilePath)
	}

	if err := pingManagement(baseURL); err != nil {
		// URL is unreachable — file is stale. Remove it so the gateway can write
		// a fresh one when it restarts, and signal callers to retry.
		_ = os.Remove(urlFilePath)
		return nil, fmt.Errorf("management gateway at %s is unreachable (stale file removed): %w", baseURL, err)
	}

	return &managementService{
		baseURL:    baseURL,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}, nil
}

// pingManagement does a fast liveness check against the gateway /ping endpoint.
func pingManagement(baseURL string) error {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(baseURL + "/ping")
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 500 {
		return fmt.Errorf("gateway /ping returned status %d", resp.StatusCode)
	}
	return nil
}

// NewManagementServiceWithRetry retries NewManagementService until the gateway
// is reachable or maxWait elapses.  It tolerates both missing and stale URL files,
// which allows callers to survive a gateway crash-and-restart cycle.
func NewManagementServiceWithRetry(runtimePath string, maxWait time.Duration) (ManagementService, error) {
	deadline := time.Now().Add(maxWait)
	const interval = 2 * time.Second

	for {
		svc, err := NewManagementService(runtimePath)
		if err == nil {
			return svc, nil
		}

		if time.Now().After(deadline) {
			return nil, fmt.Errorf("management service not available after %s: %w", maxWait, err)
		}

		time.Sleep(interval)
	}
}

// --- NotifyService implementation ---

type notifyService struct {
	messageBusAddress string
}

func (n *notifyService) SendNotify(eventName string, properties map[string]string) error {
	return nil
}

// NewNotifyService creates a NotifyService that reads the message bus address on demand.
func NewNotifyService(runtimePath string) NotifyService {
	address, _ := GetMessageBusAddress(runtimePath)
	return &notifyService{messageBusAddress: address}
}

// --- Utility functions ---

// GetMessageBusAddress reads the message-bus address from the runtime path.
func GetMessageBusAddress(runtimePath string) (string, error) {
	addrFilePath := filepath.Join(runtimePath, MessageBusAddressFilename)
	data, err := os.ReadFile(addrFilePath)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", addrFilePath, err)
	}
	return string(data), nil
}

// GetPublicKey reads the ECDSA public key from runtimePath.
func GetPublicKey(runtimePath string) (*ecdsa.PublicKey, error) {
	keyFilePath := filepath.Join(runtimePath, "publicKey")
	data, err := os.ReadFile(keyFilePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read public key: %w", err)
	}

	key, err := parseECPublicKeyPEM(data)
	if err != nil {
		return nil, err
	}
	return key, nil
}

// PublishEventInSocket publishes a message-bus event over HTTP.
func PublishEventInSocket(ctx context.Context, sourceID, eventName string, properties map[string]string) (*http.Response, error) {
	return nil, nil
}

// PrintEventTypesAsMarkdown prints event types as markdown documentation.
func PrintEventTypesAsMarkdown(serviceName, version string, eventTypes []EventType) {
	fmt.Printf("# %s %s Event Types\n\n", serviceName, version)
	for _, et := range eventTypes {
		fmt.Printf("## %s:%s\n\n", et.SourceID, et.Name)
		for _, pt := range et.PropertyTypeList {
			desc := ""
			if pt.Description != nil {
				desc = *pt.Description
			}
			fmt.Printf("- **%s**: %s\n", pt.Name, desc)
		}
		fmt.Println()
	}
}

// NvidiaGPUInfoList returns Nvidia GPU information using nvidia-smi (stub).
func NvidiaGPUInfoList() ([]GPUInfo, error) {
	return []GPUInfo{}, nil
}

// GPUInfoList returns all available GPU information.
func GPUInfoList() ([]GPUInfo, error) {
	return NvidiaGPUInfoList()
}
