package v1

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/IceWhaleTech/CasaOS-UserService/pkg/config"
	model2 "github.com/IceWhaleTech/CasaOS-UserService/service/model"
	"github.com/labstack/echo/v4"
)

func putAvatar(t *testing.T, userID int, dataURL string) int {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"file": dataURL})
	req := httptest.NewRequest(http.MethodPut, "/v1/users/avatar", bytes.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set("user_id", strconv.Itoa(userID))
	rec := httptest.NewRecorder()
	if err := PutUserAvatar(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec.Code
}

func pngDataURL(t *testing.T, width, height int) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// A malformed avatar used to reach log.Fatal and stop the user service.
func TestPutUserAvatarRejectsBadImagesWithoutStopping(t *testing.T) {
	db := setupRegistration(t)
	user := model2.UserDBModel{Username: "admin", Password: "x", Role: "admin"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(config.AppInfo.UserDataPath+"/"+strconv.Itoa(user.Id), 0o700); err != nil {
		t.Fatal(err)
	}

	for name, dataURL := range map[string]string{
		"not base64":   "data:image/png;base64,%%%",
		"not an image": "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("hello")),
		"too wide":     pngDataURL(t, 4096, 1),
		"too large":    "data:image/png;base64," + strings.Repeat("A", maxAvatarDataURLBytes+1),
	} {
		if code := putAvatar(t, user.Id, dataURL); code < 400 || code >= 500 {
			t.Errorf("%s: status %d, want a 4xx", name, code)
		}
	}

	if code := putAvatar(t, user.Id, pngDataURL(t, 64, 64)); code != http.StatusOK {
		t.Fatalf("valid avatar: status %d", code)
	}
}
