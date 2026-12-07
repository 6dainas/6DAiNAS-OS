package httper

import "testing"

func TestZeroTierClientHasTimeout(t *testing.T) {
	if ztClient.Timeout <= 0 {
		t.Fatal("ZeroTier HTTP client must have a timeout")
	}
}
