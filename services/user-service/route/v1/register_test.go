package v1

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/external"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-UserService/codegen/message_bus"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/config"
	"github.com/IceWhaleTech/CasaOS-UserService/service"
	model2 "github.com/IceWhaleTech/CasaOS-UserService/service/model"
	"github.com/glebarez/sqlite"
	"github.com/labstack/echo/v4"
	"gorm.io/gorm"
)

type testRepo struct{ user service.UserService }

func (r testRepo) Gateway() external.ManagementService          { return nil }
func (r testRepo) User() service.UserService                    { return r.user }
func (r testRepo) MessageBus() *message_bus.ClientWithResponses { return nil }
func (r testRepo) Event() service.EventService                  { return nil }

// setupRegistration points the handlers at a fresh SQLite database with no users.
func setupRegistration(t *testing.T) *gorm.DB {
	t.Helper()
	logger.LogInitConsoleOnly()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(dir+"/user.db"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(model2.UserDBModel{}); err != nil {
		t.Fatal(err)
	}
	prevService, prevPath := service.MyService, config.AppInfo.UserDataPath
	service.MyService = testRepo{user: service.NewUserService(db)}
	config.AppInfo.UserDataPath = dir
	service.RegisterKeys.Clear()
	t.Cleanup(func() {
		service.MyService, config.AppInfo.UserDataPath = prevService, prevPath
		service.RegisterKeys.Clear()
	})
	return db
}

func getSetupKey(t *testing.T) (key string, initialized bool) {
	t.Helper()
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/v1/users/status", nil), rec)
	if err := GetUserStatus(c); err != nil {
		t.Fatal(err)
	}
	var res struct {
		Data struct {
			Key         string `json:"key"`
			Initialized bool   `json:"initialized"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	return res.Data.Key, res.Data.Initialized
}

func register(t *testing.T, username, key string) int {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": username, "password": "correct horse battery", "key": key})
	req := httptest.NewRequest(http.MethodPost, "/v1/users/register", bytes.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	if err := PostUserRegister(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec.Code
}

func TestRegistrationOnlyCreatesTheFirstAccount(t *testing.T) {
	db := setupRegistration(t)

	ownerKey, initialized := getSetupKey(t)
	attackerKey, _ := getSetupKey(t) // fetched before setup, as an attacker could
	if initialized || ownerKey == "" || attackerKey == "" {
		t.Fatal("a fresh install should hand out setup keys")
	}

	if code := register(t, "owner", ownerKey); code != http.StatusOK {
		t.Fatalf("first registration: status %d, want 200", code)
	}

	// The key fetched before setup must not create a second admin.
	if code := register(t, "attacker", attackerKey); code == http.StatusOK {
		t.Fatal("a pre-setup key created a second account after setup")
	}
	// Replaying the owner's own key must fail too.
	if code := register(t, "attacker2", ownerKey); code == http.StatusOK {
		t.Fatal("a used setup key was accepted again")
	}

	if key, initialized := getSetupKey(t); !initialized || key != "" {
		t.Fatalf("after setup, status must report initialized with no key (got key %q, initialized %v)", key, initialized)
	}

	var count int64
	db.Model(&model2.UserDBModel{}).Count(&count)
	if count != 1 {
		t.Fatalf("users in database = %d, want 1", count)
	}
}

func TestRegistrationRejectsUnknownKey(t *testing.T) {
	setupRegistration(t)
	if code := register(t, "someone", "made-up-key"); code == http.StatusOK {
		t.Fatal("registration accepted a key that was never issued")
	}
}

func TestConcurrentRegistrationCreatesOneAccount(t *testing.T) {
	db := setupRegistration(t)

	keys := make([]string, 8)
	for i := range keys {
		keys[i], _ = getSetupKey(t)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	for i, key := range keys {
		wg.Add(1)
		go func(i int, key string) {
			defer wg.Done()
			if register(t, "user"+string(rune('a'+i)), key) == http.StatusOK {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}(i, key)
	}
	wg.Wait()

	var count int64
	db.Model(&model2.UserDBModel{}).Count(&count)
	if successes != 1 || count != 1 {
		t.Fatalf("concurrent registration: %d succeeded, %d users stored; want exactly 1", successes, count)
	}
}
