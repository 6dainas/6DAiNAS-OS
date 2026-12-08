package pkg

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// unusedURL returns a URL nothing listens on, so requests fail with a
// connection error and a nil response.
func unusedURL(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	return "http://" + addr + "/ping"
}

func TestCheckURLConnectionErrorDoesNotPanic(t *testing.T) {
	if err := CheckURL(unusedURL(t), time.Second); err == nil {
		t.Fatal("expected an error for a URL nothing listens on")
	}
}

func TestCheckURLStatus(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer ok.Close()
	if err := CheckURL(ok.URL, time.Second); err != nil {
		t.Fatalf("200 OK should pass, got %v", err)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer bad.Close()
	if err := CheckURL(bad.URL, time.Second); !errors.Is(err, ErrCheckURLNotOK) {
		t.Fatalf("503 should fail with ErrCheckURLNotOK, got %v", err)
	}
}

func TestCheckURLWithRetryTerminates(t *testing.T) {
	attempts := 0
	done := make(chan error, 1)
	go func() {
		done <- CheckURLWithRetry(unusedURL(t), 2, time.Millisecond, time.Second, func(uint) { attempts++ })
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected an error after retries are exhausted")
		}
		if attempts != 3 {
			t.Fatalf("expected 3 attempts (1 + 2 retries), got %d", attempts)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("CheckURLWithRetry did not return: retry counter loops forever")
	}
}

func TestCheckURLWithRetryZeroRetries(t *testing.T) {
	attempts := 0
	if err := CheckURLWithRetry(unusedURL(t), 0, time.Millisecond, time.Second, func(uint) { attempts++ }); err == nil {
		t.Fatal("expected an error")
	}
	if attempts != 1 {
		t.Fatalf("expected 1 attempt, got %d", attempts)
	}
}
