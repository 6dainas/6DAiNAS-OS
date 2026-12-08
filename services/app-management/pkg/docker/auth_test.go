package docker

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAuthHTTPClientHasTimeout(t *testing.T) {
	if authHTTPClient().Timeout <= 0 {
		t.Fatal("registry auth client must have a timeout")
	}
}

func TestGetBearerHeaderTimesOutOnHangingRegistry(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)

	old := authRequestTimeout
	authRequestTimeout = 200 * time.Millisecond
	defer func() { authRequestTimeout = old }()

	challenge := `bearer realm="` + server.URL + `/token",service="registry.example.com"`

	done := make(chan error, 1)
	go func() {
		_, err := GetBearerHeader(challenge, "registry.example.com/foo/bar:latest", "")
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected a timeout error from a registry that never answers")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("GetBearerHeader hung on a registry that never answers")
	}
}
