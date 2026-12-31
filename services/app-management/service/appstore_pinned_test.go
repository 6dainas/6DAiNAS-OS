package service

import "testing"

func TestFollowsPinnedTag(t *testing.T) {
	const digest = "@sha256:97b0b329c7a8fbe8507e10f3b4ca2b3ff42533489271639dcfca8353bce62365"
	for _, tc := range []struct {
		local, store string
		want         bool
	}{
		{"mintplexlabs/anythingllm", "mintplexlabs/anythingllm:latest" + digest, true},
		{"pymedusa/medusa:master", "pymedusa/medusa:master" + digest, true},
		{"pymedusa/medusa:master" + digest, "pymedusa/medusa:master" + digest, false},
		{"pymedusa/medusa:v1.0", "pymedusa/medusa:master" + digest, false},
		{"other/medusa:master", "pymedusa/medusa:master" + digest, false},
		{"nginx:1.0", "nginx:1.1", false},
	} {
		if got := followsPinnedTag(tc.local, tc.store); got != tc.want {
			t.Errorf("followsPinnedTag(%q, %q) = %v, want %v", tc.local, tc.store, got, tc.want)
		}
	}
}
