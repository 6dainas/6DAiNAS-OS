package v1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

// useRemoteShare gives the test one saved connection, 10.0.0.5, with the share
// Media mounted and the folder of a share that is not.
func useRemoteShare(t *testing.T) (mnt string) {
	t.Helper()
	data := t.TempDir()
	t.Setenv("SIXDAINAS_FILE_MANAGER_ROOT", data)
	mnt, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"10.0.0.5/Media/Films", "10.0.0.5/Offline", "disk/private"} {
		if err := os.MkdirAll(filepath.Join(mnt, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	oldMounted, oldRoot := mountedRemoteShares, fileManagerRemoteRoot
	fileManagerRemoteRoot = mnt
	mountedRemoteShares = func(host string) ([]string, bool) {
		if host != "10.0.0.5" {
			return nil, false
		}
		return []string{"Media"}, true
	}
	t.Cleanup(func() { mountedRemoteShares, fileManagerRemoteRoot = oldMounted, oldRoot })
	return mnt
}

func TestRemoteSharesResolveOnlyInsideMountedShares(t *testing.T) {
	mnt := useRemoteShare(t)
	if err := os.Symlink("/etc", filepath.Join(mnt, "10.0.0.5", "Media", "escape")); err != nil {
		t.Fatal(err)
	}

	got, err := resolveFileManagerPath("/mnt/10.0.0.5/Media/Films", true)
	if err != nil || got != filepath.Join(mnt, "10.0.0.5/Media/Films") {
		t.Fatalf("got %q, %v", got, err)
	}
	if virtual, err := virtualFileManagerPath(got); err != nil || virtual != "/mnt/10.0.0.5/Media/Films" {
		t.Fatalf("virtual path %q, %v", virtual, err)
	}
	for _, path := range []string{
		"/mnt", "/mnt/", "/mnt/10.0.0.5", "/mnt/10.0.0.5/", // the computer, not a share
		"/mnt/10.0.0.5/Offline", "/mnt/10.0.0.5/Offline/x", // would write to the system disk
		"/mnt/disk/private", "/mnt/disk", // mounted by someone else
		"/mnt/10.0.0.5/Media/../../disk", "/mnt/../etc", "/mnt/10.0.0.5/Media/escape", "/mnt/10.0.0.5/Media/.hidden",
		"/mntx/10.0.0.5/Media",
	} {
		if p, err := resolveFileManagerPath(path, true); err == nil {
			t.Errorf("%q resolved to %q", path, p)
		}
	}
}

func remoteRequest(t *testing.T, handler echo.HandlerFunc, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, "/", strings.NewReader(body))
	request.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	response := httptest.NewRecorder()
	if err := handler(echo.New().NewContext(request, response)); err != nil {
		t.Fatal(err)
	}
	return response
}

// Deleting, moving or renaming a whole share would empty it on the other
// computer.
func TestWholeRemoteShareCannotBeDeletedMovedOrRenamed(t *testing.T) {
	mnt := useRemoteShare(t)
	for name, response := range map[string]*httptest.ResponseRecorder{
		"delete": remoteRequest(t, PostFileManagerPermanentDelete, http.MethodPost, `{"paths":["/mnt/10.0.0.5/Media"],"confirmation":"DELETE PERMANENTLY"}`),
		"move":   remoteRequest(t, PostFileManagerOperate, http.MethodPost, `{"type":"move","paths":["/mnt/10.0.0.5/Media"],"destination":"/DATA"}`),
		"rename": remoteRequest(t, PutFileManagerName, http.MethodPut, `{"path":"/mnt/10.0.0.5/Media","name":"Other"}`),
	} {
		if response.Code != http.StatusForbidden {
			t.Errorf("%s: status %d: %s", name, response.Code, response.Body)
		}
	}
	if _, err := os.Stat(filepath.Join(mnt, "10.0.0.5/Media/Films")); err != nil {
		t.Errorf("the share was changed: %v", err)
	}
}

func TestListOfAComputerShowsItsMountedShares(t *testing.T) {
	useRemoteShare(t)
	list := func(path string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, "/?path="+url.QueryEscape(path), nil)
		response := httptest.NewRecorder()
		if err := GetFileManagerList(echo.New().NewContext(request, response)); err != nil {
			t.Fatal(err)
		}
		return response
	}
	response := list("/mnt/10.0.0.5")
	var payload struct{ Data fileManagerList }
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || payload.Data.Total != 1 || payload.Data.Content[0].Path != "/mnt/10.0.0.5/Media" {
		t.Errorf("status %d: %s", response.Code, response.Body)
	}
	if response := list("/mnt/disk"); response.Code != http.StatusBadRequest {
		t.Errorf("a folder that is no connection was listed: %s", response.Body)
	}
}
