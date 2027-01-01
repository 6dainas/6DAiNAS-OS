package v1

import "testing"

// Typed text must reach the shell even when it looks like JSON.
func TestParseTerminalResize(t *testing.T) {
	if resize, ok := parseTerminalResize([]byte(`{"type":"resize","cols":120,"rows":40}`)); !ok || resize.Cols != 120 || resize.Rows != 40 {
		t.Errorf("a resize was not understood: %+v %v", resize, ok)
	}
	for _, typed := range []string{"l", "1", "null", "{}", `{"type":"resize"}`, `{"type":"resize","cols":0,"rows":4}`} {
		if _, ok := parseTerminalResize([]byte(typed)); ok {
			t.Errorf("%q was taken for a resize", typed)
		}
	}
}
