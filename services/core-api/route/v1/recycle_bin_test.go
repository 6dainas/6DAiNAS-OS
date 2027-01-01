package v1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IceWhaleTech/CasaOS/pkg/config"
	"github.com/IceWhaleTech/CasaOS/pkg/recyclebin"
	"github.com/IceWhaleTech/CasaOS/pkg/sambashare"
	"github.com/IceWhaleTech/CasaOS/pkg/sqlite"
	"github.com/IceWhaleTech/CasaOS/service"
	model2 "github.com/IceWhaleTech/CasaOS/service/model"
	"github.com/labstack/echo/v4"
)

func callRecycleBin(t *testing.T, handler echo.HandlerFunc, method, body string, data any) int {
	t.Helper()
	request := httptest.NewRequest(method, "/v1/samba/recycle-bin", strings.NewReader(body))
	request.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	recorder := httptest.NewRecorder()
	if err := handler(echo.New().NewContext(request, recorder)); err != nil {
		t.Fatal(err)
	}
	if data != nil {
		if err := json.Unmarshal(recorder.Body.Bytes(), &struct {
			Data any `json:"data"`
		}{data}); err != nil {
			t.Fatalf("%v: %s", err, recorder.Body)
		}
	}
	return recorder.Code
}

func TestRecycleBinAPI(t *testing.T) {
	dir, err := os.MkdirTemp(".", ".recycle-api-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	share, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sambashare.ValidatePath(share); err != nil {
		t.Skip("the checkout is in a folder that can't be shared")
	}
	deleted := filepath.Join(share, recyclebin.DirName, "Trips", "plan.txt")
	if err := os.MkdirAll(filepath.Dir(deleted), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(deleted, []byte("plan"), 0o644); err != nil {
		t.Fatal(err)
	}

	savedPath, savedService := config.AppInfo.DBPath, service.MyService
	t.Cleanup(func() { config.AppInfo.DBPath, service.MyService = savedPath, savedService })
	config.AppInfo.DBPath = t.TempDir()
	db, err := sqlite.GetDb(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model2.SharesDBModel{Path: share, Name: filepath.Base(share)}).Error; err != nil {
		t.Fatal(err)
	}
	service.MyService = service.NewService(db, "")

	listing := recycleBinListing{}
	if code := callRecycleBin(t, GetRecycleBin, http.MethodGet, "", &listing); code != http.StatusOK || listing.Total != 1 || listing.Incomplete {
		t.Fatalf("status %d, listing %+v", code, listing)
	}
	item, err := json.Marshal(listing.Items[0].Ref)
	if err != nil {
		t.Fatal(err)
	}

	for name, body := range map[string]string{
		"no phrase":      `{"all":true}`,
		"nothing named":  `{"confirmation":"DELETE PERMANENTLY"}`,
		"all and a file": `{"all":true,"items":[` + string(item) + `],"confirmation":"DELETE PERMANENTLY"}`,
	} {
		if code := callRecycleBin(t, PostRecycleBinDelete, http.MethodPost, body, nil); code != http.StatusBadRequest {
			t.Errorf("delete with %s: status %d", name, code)
		}
	}
	for body, want := range map[string]int{`{}`: 400, `{"retention_days":-1}`: 400, `{"retention_days":366}`: 400, `{"retention_days":14}`: 200} {
		if code := callRecycleBin(t, PutRecycleBinSettings, http.MethodPut, body, nil); code != want {
			t.Errorf("settings %s: status %d, want %d", body, code, want)
		}
	}

	results := []recyclebin.Result{}
	if code := callRecycleBin(t, PostRecycleBinRestore, http.MethodPost, `{"items":[`+string(item)+`]}`, &results); code != http.StatusOK || len(results) != 1 {
		t.Fatalf("status %d, results %+v", code, results)
	}
	if want := filepath.Join(share, "Trips", "plan.txt"); results[0].Restored != want {
		t.Fatalf("restored to %q (%s), want %q", results[0].Restored, results[0].Error, want)
	}
	if callRecycleBin(t, GetRecycleBin, http.MethodGet, "", &listing); listing.Total != 0 || listing.RetentionDays != 14 {
		t.Fatalf("unexpected listing after the restore %+v", listing)
	}
}
