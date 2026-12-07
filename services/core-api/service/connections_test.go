package service

import (
	"strings"
	"testing"

	model2 "github.com/IceWhaleTech/CasaOS/service/model"
	"go.uber.org/zap/zapcore"
)

// SMB connection errors are logged, and the logs are readable through
// /v1/sys/logs: the password must never be part of them (#22).
func TestConnectionLogFieldsOmitThePassword(t *testing.T) {
	const password = "hunter2-SMB-secret"
	connection := model2.ConnectionsDBModel{ID: 7, Username: "bob", Password: password, Host: "192.168.1.5", Port: "445"}

	enc := zapcore.NewMapObjectEncoder()
	for _, f := range ConnectionLogFields(connection) {
		f.AddTo(enc)
	}
	for key, value := range enc.Fields {
		if strings.Contains(strings.ToLower(key), "password") || strings.Contains(strings.ToLower(key), "pass") {
			t.Errorf("log field %q present", key)
		}
		if s, ok := value.(string); ok && strings.Contains(s, password) {
			t.Errorf("log field %q contains the password", key)
		}
	}
	if enc.Fields["host"] != "192.168.1.5" || enc.Fields["username"] != "bob" {
		t.Errorf("log fields = %v", enc.Fields)
	}
}

// MountSmaba only mounts at the path derived from a valid host and share.
func TestMountSmabaRefusesUnsafeTargets(t *testing.T) {
	s := &connectionsStruct{}
	cases := []struct{ host, share, mountPoint, password string }{
		{"192.168.1.5", "../../etc/cron.d", "/mnt/192.168.1.5/../../etc/cron.d", "pw"},
		{"..", "etc", "/mnt/../etc", "pw"},
		{"192.168.1.5", "Media", "/etc/cron.d", "pw"}, // mount point not derived from the share
		{"192.168.1.5", "Media", "/mnt/192.168.1.5/Media", "pw\x00"},
	}
	for _, c := range cases {
		if err := s.MountSmaba("bob", c.host, c.share, "445", c.mountPoint, c.password); err == nil {
			t.Errorf("mount of //%s/%s at %s was attempted", c.host, c.share, c.mountPoint)
		}
	}
}
