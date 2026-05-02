package message_bus

import (
	"context"
	"io"
	"net/http"
	"strings"
)

type PropertyType struct {
	Name        string
	Value       string
	Description *string
	Example     *string
}

type EventType struct {
	Name             string
	SourceID         string
	PropertyTypeList []PropertyType
}

// Event represents a message-bus event received over WebSocket.
type Event struct {
	SourceID   string            `json:"sourceID"`
	Name       string            `json:"name"`
	Properties map[string]string `json:"properties"`
	Uuid       *string           `json:"uuid"`
}

type Client struct {
	Server string
}

type ClientWithResponses struct {
	Client *Client
}

type EventServiceResponse struct {
	Body         []byte
	HTTPResponse *http.Response
}

func (r *EventServiceResponse) StatusCode() int {
	if r != nil && r.HTTPResponse != nil {
		return r.HTTPResponse.StatusCode
	}
	return 0
}

func (r *EventServiceResponse) Status() string {
	if r != nil && r.HTTPResponse != nil {
		return r.HTTPResponse.Status
	}
	return ""
}

func NewClientWithResponses(url string, opts ...func(*Client) error) (*ClientWithResponses, error) {
	c := &Client{Server: url}
	for _, opt := range opts {
		if err := opt(c); err != nil {
			return nil, err
		}
	}
	return &ClientWithResponses{Client: c}, nil
}

func (c *ClientWithResponses) PublishEventWithResponse(_ context.Context, _, _ string, _ map[string]string) (*EventServiceResponse, error) {
	return &EventServiceResponse{
		Body:         []byte("{}"),
		HTTPResponse: &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader(""))},
	}, nil
}

func (c *ClientWithResponses) RegisterEventTypesWithResponse(_ context.Context, _ []EventType) (*EventServiceResponse, error) {
	return &EventServiceResponse{
		Body:         []byte("{}"),
		HTTPResponse: &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader(""))},
	}, nil
}
