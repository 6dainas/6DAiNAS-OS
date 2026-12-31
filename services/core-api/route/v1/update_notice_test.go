package v1

import "testing"

func TestOneUpdateNoticePerVersion(t *testing.T) {
	for _, step := range []struct {
		version string
		want    bool
	}{{"9.0.1", true}, {"9.0.1", false}, {"9.0.2", true}, {"9.0.2", false}} {
		if got := firstUpdateNotice(step.version); got != step.want {
			t.Errorf("firstUpdateNotice(%s) = %v", step.version, got)
		}
	}
}
