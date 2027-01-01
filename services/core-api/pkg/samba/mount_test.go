package samba

import (
	"net"
	"strings"
	"testing"
)

// Share names come from the remote server and are remounted as root at
// every boot: none may leave /mnt/<host> (#22).
func TestShareMountPointRejectsUnsafeShareNames(t *testing.T) {
	unsafe := []string{
		"../../etc/cron.d", "../../../root/.ssh", "..", ".", "",
		"a/b", `..\..\etc`, "a\\b",
		"IPC$", "ADMIN$", "C$",
		"cron\x00.d", "line\nbreak", "tab\there", "del\x7f",
		strings.Repeat("a", 256),
	}
	for _, share := range unsafe {
		if p, err := ShareMountPoint("192.168.1.5", share); err == nil {
			t.Errorf("share %q accepted as %q", share, p)
		}
	}

	safe := map[string]string{
		"Media":    "/mnt/192.168.1.5/Media",
		"My Share": "/mnt/192.168.1.5/My Share",
		"données":  "/mnt/192.168.1.5/données",
		"a..b":     "/mnt/192.168.1.5/a..b",
		"...":      "/mnt/192.168.1.5/...",
	}
	for share, want := range safe {
		got, err := ShareMountPoint("192.168.1.5", share)
		if err != nil || got != want {
			t.Errorf("share %q: got %q, %v; want %q", share, got, err, want)
		}
	}
}

// The host becomes /mnt/<host>; at boot that directory is emptied, so a
// host of ".." used to mean "/" (#22).
func TestHostDirRejectsUnsafeHosts(t *testing.T) {
	for _, host := range []string{"..", ".", "", "../etc", "a/b", "host name", "x,y", "evil\n", "-rf", "a..b", strings.Repeat("a", 254)} {
		if p, err := HostDir(host); err == nil {
			t.Errorf("host %q accepted as %q", host, p)
		}
	}
	for host, want := range map[string]string{
		"192.168.1.5": "/mnt/192.168.1.5",
		"nas.local":   "/mnt/nas.local",
		"NAS-01":      "/mnt/NAS-01",
		"fe80::1":     "/mnt/fe80::1",
	} {
		if got, err := HostDir(host); err != nil || got != want {
			t.Errorf("host %q: got %q, %v; want %q", host, got, err, want)
		}
	}
}

func TestValidatePort(t *testing.T) {
	for _, p := range []string{"445", "139", "1", "65535"} {
		if err := ValidatePort(p); err != nil {
			t.Errorf("%q: %v", p, err)
		}
	}
	for _, p := range []string{"", "0", "65536", "-1", "445 ", "0445", "445,uid=0", "abc"} {
		if ValidatePort(p) == nil {
			t.Errorf("%q accepted", p)
		}
	}
}

// parseCIFSOptions splits mount data the way the Linux cifs client does:
// options are separated by commas, and ",," stands for a literal comma.
func parseCIFSOptions(data string) map[string]string {
	options := map[string]string{}
	var current strings.Builder
	flush := func() {
		if current.Len() == 0 {
			return
		}
		key, value, _ := strings.Cut(current.String(), "=")
		options[key] = value
		current.Reset()
	}
	for i := 0; i < len(data); i++ {
		if data[i] == ',' {
			if i+1 < len(data) && data[i+1] == ',' {
				current.WriteByte(',')
				i++
				continue
			}
			flush()
			continue
		}
		current.WriteByte(data[i])
	}
	flush()
	return options
}

// A comma in the password used to add mount options of the caller's
// choosing (#22).
func TestMountOptionsCannotInjectOptions(t *testing.T) {
	for _, password := range []string{
		"plain",
		"x,uid=0,gid=0,file_mode=0777",
		",leading",
		"trailing,",
		"a,,b",
		"p@ss=word;!",
	} {
		data, err := MountOptions("bob", password)
		if err != nil {
			t.Fatalf("%q: %v", password, err)
		}
		got := parseCIFSOptions(data)
		if len(got) != 2 || got["username"] != "bob" || got["password"] != password {
			t.Errorf("password %q: mount data %q parses as %v", password, data, got)
		}
	}

	for _, username := range []string{"", "bob,uid=0", "bob=x", "bob\n"} {
		if _, err := MountOptions(username, "pw"); err == nil {
			t.Errorf("username %q accepted", username)
		}
	}
	if _, err := MountOptions("bob", "pw\x00x"); err == nil {
		t.Error("password with NUL accepted")
	}
}

// Without ip= the kernel refuses a host name, and without port= it always
// uses 445 (#220).
func TestMountDataNamesAddressAndPort(t *testing.T) {
	data, err := MountData("bob", "a,port=1,b", net.ParseIP("192.168.1.5"), "4450")
	if err != nil {
		t.Fatal(err)
	}
	got := parseCIFSOptions(data)
	if len(got) != 4 || got["ip"] != "192.168.1.5" || got["port"] != "4450" || got["password"] != "a,port=1,b" {
		t.Errorf("mount data %q parses as %v", data, got)
	}
	if _, err := MountData("bob", "pw", nil, "445"); err == nil {
		t.Error("missing address accepted")
	}
	if _, err := MountData("bob", "pw", net.ParseIP("::1"), "445,uid=0"); err == nil {
		t.Error("unsafe port accepted")
	}
}
