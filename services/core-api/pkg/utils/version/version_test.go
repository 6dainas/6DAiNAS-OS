package version

import "testing"

func TestIsNewer(t *testing.T) {
	cases := []struct {
		candidate, current string
		want               bool
	}{
		{"0.6.0-beta.9", "0.6.0-beta.3", true},
		{"v0.6.0-beta.9", "0.6.0-beta.3", true},
		{"0.6.0-beta.10", "0.6.0-beta.9", true},
		{"0.6.0", "0.6.0-beta.9", true},
		{"0.6.1", "0.6.0", true},
		{"0.6.0-beta.3", "0.6.0-beta.3", false},
		{"0.6.0-beta.3", "0.6.0-beta.9", false},
		{"0.6.0-beta.9", "0.6.0", false},
		{"0.4.15", "0.6.0-beta.3", false},
		{"", "0.6.0-beta.3", false},
		{"garbage", "0.6.0-beta.3", false},
	}
	for _, c := range cases {
		if got := IsNewer(c.candidate, c.current); got != c.want {
			t.Errorf("IsNewer(%q, %q) = %v, want %v", c.candidate, c.current, got, c.want)
		}
	}
}
