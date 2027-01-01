package sambashare

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// dataTempDir returns a temporary folder that ValidatePath accepts. It is
// created inside the package directory; if the checkout itself lives under
// a refused root (e.g. a CI workspace in /tmp), that root is allowed for the
// duration of the test only.
func dataTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp(".", ".sambashare-test-")
	if err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(abs) })

	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		t.Fatal(err)
	}
	saved := systemRoots
	kept := make([]string, 0, len(saved))
	for _, root := range saved {
		if resolved != root && !strings.HasPrefix(resolved, root+"/") && abs != root && !strings.HasPrefix(abs, root+"/") {
			kept = append(kept, root)
		}
	}
	systemRoots = kept
	t.Cleanup(func() { systemRoots = saved })
	return abs
}

func TestValidatePath(t *testing.T) {
	dataDir := dataTempDir(t)
	share := filepath.Join(dataDir, "Media")
	if err := os.Mkdir(share, 0o755); err != nil {
		t.Fatal(err)
	}
	linkToEtc := filepath.Join(dataDir, "sneaky")
	if err := os.Symlink("/etc", linkToEtc); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		path    string
		wantErr bool
	}{
		{"normal data folder", share, false},
		{"trailing slash is cleaned", share + "/", false},
		{"relative path", "Media", true},
		{"empty", "", true},
		{"dot-dot into a system directory", share + "/../../../../etc", true},
		{"symlink to a system directory", linkToEtc, true},
		{"newline injects smb.conf directives", share + "\nroot preexec = /bin/sh", true},
		{"percent triggers samba substitution", filepath.Join(dataDir, "a%U"), true},
		{"brackets break the section name", filepath.Join(dataDir, "[global]"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ValidatePath(tt.path)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidatePath(%q) error = %v, wantErr %v", tt.path, err, tt.wantErr)
			}
		})
	}
}

func TestValidatePathRejectsSystemDirectories(t *testing.T) {
	for _, p := range []string{"/", "/tmp", "/etc", "/etc/cron.d", "/root", "/usr/bin", "/var/lib/6dainas-os"} {
		if _, err := ValidatePath(p); err == nil {
			t.Errorf("ValidatePath(%q) should be refused", p)
		}
	}
}

func TestRenderConfigRequiresAuthentication(t *testing.T) {
	share := filepath.Join(dataTempDir(t), "Photos")
	if err := os.Mkdir(share, 0o755); err != nil {
		t.Fatal(err)
	}

	conf, skipped := RenderConfig([]Share{{Path: share}, {Path: "/etc"}}, false)

	if len(skipped) != 1 || skipped[0].Path != "/etc" {
		t.Fatalf("expected /etc to be skipped, got %v", skipped)
	}
	for _, want := range []string{"[Photos]", "path = " + share, "guest ok = no", "valid users = " + Username} {
		if !strings.Contains(conf, want) {
			t.Errorf("config missing %q:\n%s", want, conf)
		}
	}
	for _, forbidden := range []string{"guest ok = Yes", "guest ok = yes", "public = Yes", "0777", "/etc"} {
		if strings.Contains(conf, forbidden) {
			t.Errorf("config must not contain %q:\n%s", forbidden, conf)
		}
	}
}

type call struct {
	stdin string
	args  []string
}

func TestAccountEnsureCreatesUserAndStoresPrivateCredentials(t *testing.T) {
	credFile := filepath.Join(t.TempDir(), "conf", "samba-share.json")
	var calls []call
	userExists := false
	a := &Account{
		CredentialsFile: credFile,
		Run: func(stdin, name string, args ...string) error {
			calls = append(calls, call{stdin, append([]string{name}, args...)})
			if name == "useradd" {
				userExists = true
			}
			return nil
		},
		UserExists: func(string) bool { return userExists },
	}

	creds, err := a.Ensure()
	if err != nil {
		t.Fatal(err)
	}
	if creds.Username != Username || ValidatePassword(creds.Password) != nil {
		t.Fatalf("unexpected credentials %+v", creds)
	}
	if len(calls) != 3 || calls[0].args[0] != "useradd" || calls[1].args[0] != "smbpasswd" || calls[2].args[0] != "smbpasswd" {
		t.Fatalf("unexpected commands: %+v", calls)
	}
	if calls[1].stdin != creds.Password+"\n"+creds.Password+"\n" {
		t.Fatal("password must be passed to smbpasswd on stdin, never as an argument")
	}
	for _, c := range calls {
		for _, arg := range c.args {
			if strings.Contains(arg, creds.Password) {
				t.Fatal("password leaked into command arguments")
			}
		}
	}

	info, err := os.Stat(credFile)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("credentials file mode = %v, want 0600", info.Mode().Perm())
	}

	// A second call reuses the stored password instead of rotating it.
	calls = nil
	again, err := a.Ensure()
	if err != nil {
		t.Fatal(err)
	}
	if again != creds || len(calls) != 0 {
		t.Fatalf("Ensure should reuse stored credentials; got %+v with calls %+v", again, calls)
	}
}

func TestSetPasswordRejectsBadPasswords(t *testing.T) {
	a := &Account{
		CredentialsFile: filepath.Join(t.TempDir(), "c.json"),
		Run:             func(string, string, ...string) error { return nil },
		UserExists:      func(string) bool { return true },
	}
	for _, pw := range []string{"short", "has\nnewline-in-it", strings.Repeat("x", 65)} {
		if _, err := a.SetPassword(pw); err == nil {
			t.Errorf("SetPassword(%q) should fail", pw)
		}
	}
	if _, err := a.SetPassword("a good password 1"); err != nil {
		t.Errorf("valid password rejected: %v", err)
	}
}

func TestHardenGlobalConfig(t *testing.T) {
	updated, changed := HardenGlobalConfig("[global]\n   map to guest = bad user\n")
	if !changed || !strings.Contains(updated, "map to guest = never") {
		t.Fatalf("guest mapping not disabled: %q", updated)
	}
	if _, changed := HardenGlobalConfig(updated); changed {
		t.Fatal("hardening should be idempotent")
	}
}

// A configuration restore leaves the old NAS's password next to this one's.
func TestAccountEnsureAppliesRestoredPassword(t *testing.T) {
	file := filepath.Join(t.TempDir(), "credentials.json")
	var stdin []string
	account := &Account{
		CredentialsFile: file,
		Run: func(input, name string, args ...string) error {
			if input != "" {
				stdin = append(stdin, input)
			}
			return nil
		},
		UserExists: func(string) bool { return true },
	}
	if _, err := account.SetPassword("this-nas-password"); err != nil {
		t.Fatal(err)
	}
	restored := `{"username":"` + Username + `","password":"old-nas-password"}`
	if err := os.WriteFile(file+".restored", []byte(restored), 0o600); err != nil {
		t.Fatal(err)
	}
	stdin = nil
	for range 2 { // applied once, then kept
		creds, err := account.Ensure()
		if err != nil || creds.Password != "old-nas-password" {
			t.Fatalf("Ensure: %+v, %v", creds, err)
		}
	}
	if len(stdin) != 1 || stdin[0] != "old-nas-password\nold-nas-password\n" {
		t.Errorf("smbpasswd got %q", stdin)
	}
	if _, err := os.Stat(file + ".restored"); !os.IsNotExist(err) {
		t.Errorf("the restored file is still there: %v", err)
	}
}
