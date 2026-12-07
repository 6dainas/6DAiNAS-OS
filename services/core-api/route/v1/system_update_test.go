package v1

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/IceWhaleTech/CasaOS/pkg/utils/common_err"
	"github.com/IceWhaleTech/CasaOS/service"
	"github.com/labstack/echo/v4"
)

func TestSystemUpdateErrorResponses(t *testing.T) {
	tests := []struct {
		name            string
		err             error
		expectedStatus  int
		expectedMessage string
	}{
		{
			name:            "already running",
			err:             fmt.Errorf("schedule rejected: %w", service.ErrSystemUpdateAlreadyRunning),
			expectedStatus:  http.StatusConflict,
			expectedMessage: "A 6DAiNAS-OS update is already running.",
		},
		{
			name:            "scheduler failure",
			err:             errors.New("systemd unavailable"),
			expectedStatus:  common_err.SERVICE_ERROR,
			expectedMessage: "Unable to schedule the system update.",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			e := echo.New()
			recorder := httptest.NewRecorder()
			ctx := e.NewContext(httptest.NewRequest(http.MethodPost, "/v1/sys/update", nil), recorder)

			if err := systemUpdateError(ctx, test.err); err != nil {
				t.Fatal(err)
			}
			if recorder.Code != test.expectedStatus {
				t.Fatalf("status = %d, want %d", recorder.Code, test.expectedStatus)
			}

			var response struct {
				Success int    `json:"success"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if response.Success != test.expectedStatus {
				t.Fatalf("success = %d, want %d", response.Success, test.expectedStatus)
			}
			if response.Message != test.expectedMessage {
				t.Fatalf("message = %q, want %q", response.Message, test.expectedMessage)
			}
		})
	}
}
