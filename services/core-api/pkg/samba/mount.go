package samba

// Mounting shares from a remote SMB server (#22).
//
// The share names come from the remote server, which may be hostile, and
// the shares are remounted as root at every boot. A share named
// "../../etc/cron.d" used to be mounted over /etc/cron.d. Every name and
// path below is checked before it is used, and credentials are passed to
// the kernel in a form that can't inject extra mount options.

import (
	"errors"
	"net"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// MountRoot is the directory remote hosts are mounted under, one directory
// per host and one mount point per share: /mnt/<host>/<share>.
const MountRoot = "/mnt"

var (
	ErrInvalidHost      = errors.New("invalid SMB host")
	ErrInvalidPort      = errors.New("invalid SMB port")
	ErrInvalidShareName = errors.New("invalid SMB share name")
	ErrInvalidUsername  = errors.New("SMB username contains characters that are not allowed")
	ErrInvalidPassword  = errors.New("SMB password contains characters that are not allowed")
)

var hostnameRE = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)

// ValidateHost accepts an IP address or a DNS host name. It rejects
// anything that could change the meaning of /mnt/<host>, such as "..".
func ValidateHost(host string) error {
	if len(host) == 0 || len(host) > 253 {
		return ErrInvalidHost
	}
	if ip := net.ParseIP(host); ip != nil {
		return nil
	}
	if !hostnameRE.MatchString(host) {
		return ErrInvalidHost
	}
	return nil
}

// ValidatePort accepts a TCP port number.
func ValidatePort(port string) error {
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
		return ErrInvalidPort
	}
	return nil
}

// ValidateShareName accepts a share name that is safe to use as a single
// directory name: no path separators, no "." or "..", no control
// characters, and no "$" administrative shares (IPC$, ADMIN$, C$).
func ValidateShareName(name string) error {
	if name == "" || name == "." || name == ".." || len(name) > 255 {
		return ErrInvalidShareName
	}
	if strings.ContainsAny(name, `/\`) || strings.HasSuffix(name, "$") {
		return ErrInvalidShareName
	}
	for _, r := range name {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return ErrInvalidShareName
		}
	}
	return nil
}

// HostDir returns /mnt/<host> for a valid host.
func HostDir(host string) (string, error) {
	if err := ValidateHost(host); err != nil {
		return "", err
	}
	return confined(MountRoot, host)
}

// ShareMountPoint returns /mnt/<host>/<share> for a valid host and share.
func ShareMountPoint(host, share string) (string, error) {
	dir, err := HostDir(host)
	if err != nil {
		return "", err
	}
	if err := ValidateShareName(share); err != nil {
		return "", err
	}
	return confined(dir, share)
}

// confined joins base and name and checks that the result is a direct
// child of base.
func confined(base, name string) (string, error) {
	p := filepath.Join(base, name)
	rel, err := filepath.Rel(base, p)
	if err != nil || rel != name || rel == "." || rel == ".." || strings.Contains(rel, string(filepath.Separator)) {
		return "", ErrInvalidShareName
	}
	return p, nil
}

// MountOptions returns the cifs mount data for username and password.
//
// The options go straight to the kernel (mount(2), not mount.cifs), so
// they are not visible on any command line. The kernel reads "a,,b" as a
// password of "a,b", so commas in the password are doubled; without that
// a password like "x,uid=0" would add mount options. Usernames can't
// contain separators at all.
func MountOptions(username, password string) (string, error) {
	if username == "" || strings.ContainsAny(username, ",=") || hasControl(username) {
		return "", ErrInvalidUsername
	}
	if strings.ContainsRune(password, 0) || strings.ContainsAny(password, "\n\r") {
		return "", ErrInvalidPassword
	}
	return "username=" + username + ",password=" + strings.ReplaceAll(password, ",", ",,"), nil
}

// MountData is the complete cifs mount data. The kernel can't look up a host
// name and uses port 445 unless it is told otherwise, so both are passed.
func MountData(username, password string, ip net.IP, port string) (string, error) {
	credentials, err := MountOptions(username, password)
	if err != nil {
		return "", err
	}
	if err := ValidatePort(port); err != nil {
		return "", err
	}
	if ip == nil {
		return "", ErrInvalidHost
	}
	return "ip=" + ip.String() + ",port=" + port + "," + credentials, nil
}

func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}
