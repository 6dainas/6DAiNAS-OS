package http

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Get performs an HTTP GET with the given timeout.
func Get(url string, timeout time.Duration) (*http.Response, error) {
	client := &http.Client{Timeout: timeout}
	return client.Get(url)
}

// HandlerMultiplexer routes requests to different http.Handlers based on the
// first path segment. The HandlerMap key should be the segment without slashes.
type HandlerMultiplexer struct {
	HandlerMap map[string]http.Handler
}

func (h *HandlerMultiplexer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// strip leading slash and find the first segment
	path := strings.TrimPrefix(r.URL.Path, "/")
	idx := strings.IndexByte(path, '/')
	var key string
	if idx == -1 {
		key = path
	} else {
		key = path[:idx]
	}

	if handler, ok := h.HandlerMap[key]; ok {
		handler.ServeHTTP(w, r)
		return
	}

	http.Error(w, fmt.Sprintf("no handler for path segment %q", key), http.StatusNotFound)
}
