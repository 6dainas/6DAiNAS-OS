package cmd

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestMetricsCommands(t *testing.T) {
	for _, c := range []struct{ command, request, answer, want string }{
		{"status", "GET /v1/sys/metrics ", `{"data":{"enabled":false}}`, "Metrics are off.\n"},
		{"on", `PUT /v1/sys/metrics {"enabled":true}`, `{"data":{"enabled":true,"token":"abc"}}`, "Metrics are on.\nToken (shown only now): abc\n"},
		{"off", `PUT /v1/sys/metrics {"enabled":false}`, `{"data":{"enabled":false}}`, "Metrics are off.\n"},
		{"new-token", "POST /v1/sys/metrics/token ", `{"data":{"enabled":true,"token":"def"}}`, "Metrics are on.\nToken (shown only now): def\n"},
	} {
		got := ""
		out, err := run(t, func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			got = r.Method + " " + r.URL.Path + " " + string(body)
			_, _ = w.Write([]byte(c.answer))
		}, "metrics", c.command)
		if err != nil || got != c.request || out != c.want {
			t.Errorf("%s: sent %q, printed %q, err %v", c.command, got, out, err)
		}
	}

	_, err := run(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"Authentication is required."}`))
	}, "metrics", "on")
	if err == nil || !strings.Contains(err.Error(), "Authentication is required.") {
		t.Errorf("err = %v", err)
	}
}
