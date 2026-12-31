package service

import (
	"os"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
)

func TestSearch(t *testing.T) {
	if os.Getenv("SIXDAINAS_INTEGRATION_TESTS") != "1" {
		t.Skip("set SIXDAINAS_INTEGRATION_TESTS=1 to query the real search engines")
	}
	logger.LogInitConsoleOnly()

	if d, e := NewOtherService().Search("test"); e != nil || d == nil {
		t.Error("then test search error", e)
	}
}
