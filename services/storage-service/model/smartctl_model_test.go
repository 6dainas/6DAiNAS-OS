package model

import (
	"encoding/json"
	"testing"
)

func TestSmartStatusReported(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		passed   bool
		reported bool
	}{
		{"passed", `{"model_name":"Disk","smart_status":{"passed":true}}`, true, true},
		{"failed", `{"model_name":"Disk","smart_status":{"passed":false}}`, false, true},
		// smartctl on a WSL or cloud virtual disk: a model name but no verdict.
		{"not reported", `{"model_name":"Msft Virtual Disk","smartctl":{"exit_status":2}}`, false, false},
		{"empty status", `{"model_name":"Disk","smart_status":{}}`, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var m SmartctlA
			if err := json.Unmarshal([]byte(c.input), &m); err != nil {
				t.Fatal(err)
			}
			if m.SmartStatus.Passed != c.passed || m.SmartStatus.Reported != c.reported {
				t.Fatalf("got passed=%v reported=%v, want passed=%v reported=%v", m.SmartStatus.Passed, m.SmartStatus.Reported, c.passed, c.reported)
			}
		})
	}
}
