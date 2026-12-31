package drivers

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/drivers/base"
	"github.com/IceWhaleTech/CasaOS/drivers/dropbox"
	"github.com/IceWhaleTech/CasaOS/drivers/google_drive"
	"github.com/IceWhaleTech/CasaOS/drivers/onedrive"
)

type tokenEndpoint struct{}

func (tokenEndpoint) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"access_token":"SECRET-ACCESS","refresh_token":"SECRET-REFRESH"}`)),
		Request:    req,
	}, nil
}

// The provider's token response used to be written to the log, which holds
// lasting access to the cloud account (#21).
func TestSignInDoesNotLogTokens(t *testing.T) {
	dir := t.TempDir()
	logger.LogInit(dir, "test", "log")
	old := base.RestyClient.GetClient().Transport
	base.RestyClient.SetTransport(tokenEndpoint{})
	t.Cleanup(func() { base.RestyClient.SetTransport(old) })

	g, d, o := google_drive.GetConfig(), dropbox.GetConfig(), onedrive.GetConfig()
	for name, init := range map[string]func(context.Context) error{"google": g.Init, "dropbox": d.Init, "onedrive": o.Init} {
		if err := init(context.Background()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if g.AccessToken != "SECRET-ACCESS" || d.AccessToken != "SECRET-ACCESS" || o.AccessToken != "SECRET-ACCESS" {
		t.Fatal("sign-in did not use the stubbed token endpoint")
	}
	out, err := os.ReadFile(filepath.Join(dir, "test.log"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "SECRET-") {
		t.Fatalf("token in the log: %s", out)
	}
	if !strings.Contains(string(out), "exchanged OAuth code") {
		t.Fatalf("log not captured: %s", out)
	}
}
