package route

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/IceWhaleTech/CasaOS-MessageBus/codegen"
	"github.com/IceWhaleTech/CasaOS-MessageBus/repository"
	"github.com/IceWhaleTech/CasaOS-MessageBus/service"
	"github.com/labstack/echo/v4"
	"gotest.tools/assert"
)

func TestActionRoutes(t *testing.T) {
	repo, err := repository.NewDatabaseRepositoryInMemory()
	assert.NilError(t, err)
	defer repo.Close()
	services := service.NewServices(&repo)
	api := NewAPIRoute(&services)

	call := func(body string, h func(echo.Context) error) (int, string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		assert.NilError(t, h(echo.New().NewContext(req, rec)))
		return rec.Code, rec.Body.String()
	}
	get := func(name string) func(echo.Context) error {
		return func(c echo.Context) error { return api.GetActionType(c, "Foo", codegen.EventName(name)) }
	}

	code, _ := call(`[{"sourceID":"Foo","name":"Restart","propertyTypeList":[{"name":"delay"}]}]`, api.RegisterActionTypes)
	assert.Equal(t, code, http.StatusOK)
	code, _ = call(`{"not":"a list"}`, api.RegisterActionTypes)
	assert.Equal(t, code, http.StatusBadRequest)

	code, body := call("", api.GetActionTypes)
	assert.Equal(t, code, http.StatusOK)
	assert.Assert(t, strings.Contains(body, "Restart") && strings.Contains(body, "delay"), body)
	code, body = call("", func(c echo.Context) error { return api.GetActionTypesBySourceID(c, "Foo") })
	assert.Equal(t, code, http.StatusOK)
	assert.Assert(t, strings.Contains(body, "Restart"), body)

	code, _ = call("", get("Restart"))
	assert.Equal(t, code, http.StatusOK)
	code, _ = call("", get("Missing"))
	assert.Equal(t, code, http.StatusNotFound)
	code, _ = call("{}", func(c echo.Context) error { return api.TriggerAction(c, "Foo", "Missing") })
	assert.Equal(t, code, http.StatusNotFound)
}
