package cmd

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// run executes the command line args against a fake NAS.
func run(t *testing.T, nas http.HandlerFunc, args ...string) (string, error) {
	t.Helper()
	srv := httptest.NewServer(nas)
	defer srv.Close()
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	rootCmd.SetArgs(append([]string{"--" + FlagRootURL, strings.TrimPrefix(srv.URL, "http://")}, args...))
	err := rootCmd.Execute()
	return out.String(), err
}

// Every command must be reachable: two commands of the same name under one
// parent, or a group that does not exist, are only noticed when used.
func TestCommandTree(t *testing.T) {
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		seen := map[string]bool{}
		for _, sub := range c.Commands() {
			if seen[sub.Name()] {
				t.Errorf("%q has two commands called %q", c.CommandPath(), sub.Name())
			}
			seen[sub.Name()] = true
			walk(sub)
		}
	}
	walk(rootCmd)
	out, err := run(t, http.NotFound, "--help")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"app-management", "local-storage", "message-bus"} {
		if !strings.Contains(out, want) {
			t.Errorf("help does not list %q:\n%s", want, out)
		}
	}
}

func TestListEventTypes(t *testing.T) {
	out, err := run(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/message_bus/event_type" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"sourceID":"app-management","name":"app:install-end","propertyTypeList":[{"name":"app:name"}]}]`))
	}, "message-bus", "list", "event-types")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "app:install-end") || !strings.Contains(out, "{app:name}") {
		t.Errorf("output:\n%s", out)
	}
}

// The reason the NAS gives must reach the user, and the exit code be non-zero.
func TestStartReportsTheError(t *testing.T) {
	_, err := run(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"no such app"}`))
	}, "app-management", "start", "missing")
	if err == nil || !strings.Contains(err.Error(), "no such app") {
		t.Errorf("err = %v", err)
	}
}

func TestTrim(t *testing.T) {
	if got := trim("abcdef", 3); got != "abc..." {
		t.Errorf("got %q", got)
	}
	if got := trim("abc", 3); got != "abc" {
		t.Errorf("got %q", got)
	}
}
