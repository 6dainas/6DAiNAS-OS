package v2

import (
	"testing"

	"github.com/IceWhaleTech/CasaOS-AppManagement/service"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
)

// The first of the two reads of a new app's file must leave `$$` for the second.
func TestKeepEscapedDollars(t *testing.T) {
	logger.LogInitConsoleOnly()
	app, err := service.NewComposeAppFromYAML(keepEscapedDollars([]byte("name: a\nservices:\n  a:\n    image: x\n    environment: {P: 'a$$b', T: $TZ}\n")), false, true)
	if err != nil {
		t.Fatal(err)
	}
	env := app.Services["a"].Environment
	if *env["P"] != "a$$b" || *env["T"] != "$TZ" {
		t.Errorf("P=%q T=%q", *env["P"], *env["T"])
	}
}
