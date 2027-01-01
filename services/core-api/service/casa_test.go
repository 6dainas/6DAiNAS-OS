package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/patrickmn/go-cache"
)

const releasesJSON = `[
 {"tag_name":"v0.6.0-beta.10","draft":true,"body":"draft"},
 {"tag_name":"v0.6.0-beta.9","body":"## beta.9","published_at":"2026-12-11T13:43:16Z"},
 {"tag_name":"v0.6.0-beta.8","body":"## beta.8","published_at":"2026-12-07T22:12:43Z"},
 {"tag_name":"v0.5.2","body":"## 0.5.2","published_at":"2026-10-01T00:00:00Z"},
 {"tag_name":"not-a-version"}
]`

func releasesServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("GitHub requires a User-Agent")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchLatestReleaseBetaSeesNewestBeta(t *testing.T) {
	srv := releasesServer(t, http.StatusOK, releasesJSON)
	v, err := fetchLatestRelease(context.Background(), srv.URL, true)
	if err != nil {
		t.Fatal(err)
	}
	if v.Version != "0.6.0-beta.9" || v.ChangeLog != "## beta.9" {
		t.Fatalf("got %+v, want 0.6.0-beta.9 with its notes", v)
	}
}

func TestFetchLatestReleaseStableSkipsBetas(t *testing.T) {
	srv := releasesServer(t, http.StatusOK, releasesJSON)
	v, err := fetchLatestRelease(context.Background(), srv.URL, false)
	if err != nil {
		t.Fatal(err)
	}
	if v.Version != "0.5.2" {
		t.Fatalf("got %q, want 0.5.2", v.Version)
	}
}

func TestFetchLatestReleaseHTTPError(t *testing.T) {
	srv := releasesServer(t, http.StatusForbidden, `{"message":"rate limited"}`)
	if v, err := fetchLatestRelease(context.Background(), srv.URL, true); err == nil {
		t.Fatalf("want an error, got %+v", v)
	}
}

func TestIncludePrereleases(t *testing.T) {
	if !includePrereleases("0.6.0-beta.3") || includePrereleases("0.6.0") {
		t.Fatal("prereleases only for a NAS already on a prerelease")
	}
}

// Without internet, pages must not each wait for their own failing request.
func TestGetCasaosVersionRemembersFailure(t *testing.T) {
	logger.LogInitConsoleOnly()
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		time.Sleep(50 * time.Millisecond)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	oldURL, oldCache := ReleasesAPIURL, Cache
	ReleasesAPIURL, Cache = srv.URL, cache.New(time.Minute, time.Minute)
	defer func() { ReleasesAPIURL, Cache = oldURL, oldCache }()

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			(&casaService{}).GetCasaosVersion()
		}()
	}
	wg.Wait()
	if v := (&casaService{}).GetCasaosVersion(); v.Version != "" {
		t.Fatalf("got %+v, want an empty version", v)
	}
	if n := requests.Load(); n != 1 {
		t.Fatalf("made %d requests, want 1", n)
	}
	if _, expires, ok := Cache.GetWithExpiration(casaVersionCacheKey); !ok || time.Until(expires) > versionFailedTTL {
		t.Fatalf("a failure must be forgotten within %v, expires %v", versionFailedTTL, expires)
	}
}
