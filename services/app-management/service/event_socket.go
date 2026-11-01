package service

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-AppManagement/pkg/config"
)

// messageBusSocket is the message bus's unix socket. It used to be the
// fixed /tmp/message-bus.sock that CasaOS-Common's PublishEventInSocket
// hard-codes; the bus now listens in the runtime directory (#24).
func messageBusSocket() string {
	return filepath.Join(config.CommonInfo.RuntimePath, platform.MessageBusSocketName)
}

// publishEventInSocket publishes an event to the message bus over its unix
// socket, like CasaOS-Common's external.PublishEventInSocket but at
// socketPath.
func publishEventInSocket(ctx context.Context, socketPath, sourceID, name string, properties map[string]string) (*http.Response, error) {
	client := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", socketPath)
			},
		},
	}

	body, err := json.Marshal(properties)
	if err != nil {
		return nil, err
	}

	u := "http://unix/v2/message_bus/event/" + url.PathEscape(sourceID) + "/" + url.PathEscape(name)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return client.Do(req)
}
