// Package sambashare builds the Samba configuration for folders shared from
// the 6DAiNAS-OS file manager and manages the account used to reach them.
//
// Shares are never open to guests: every share is limited to one dedicated
// Samba account whose password is generated per install and shown to the
// signed-in admin in the UI.
package sambashare

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Username is the Samba account that every share is restricted to.
const Username = "6dainas-share"

const (
	minPasswordLength = 8
	maxPasswordLength = 64
	generatedLength   = 20
	passwordAlphabet  = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

// systemRoots are directories that must never be shared, whether named
// directly or reached through a symlink.
var systemRoots = []string{
	"/bin", "/boot", "/dev", "/etc", "/lib", "/lib32", "/lib64", "/libx32",
	"/proc", "/root", "/run", "/sbin", "/snap", "/sys", "/tmp",
	"/usr", "/var",
}

var (
	ErrInvalidPath  = errors.New("share path is not allowed")
	ErrInvalidChars = errors.New("share path contains characters that are not allowed")
	ErrBadPassword  = fmt.Errorf("password must be %d-%d printable characters", minPasswordLength, maxPasswordLength)
)

// Credentials is the account a client uses to connect to the shares.
type Credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// Share is one shared folder.
type Share struct {
	Path string
}

// ValidatePath checks that p can be shared and returns its cleaned form.
// It rejects relative paths, system directories (also when reached through
// symlinks), and characters that could break or inject smb.conf lines.
func ValidatePath(p string) (string, error) {
	if p == "" || !filepath.IsAbs(p) {
		return "", ErrInvalidPath
	}
	if err := checkChars(p); err != nil {
		return "", err
	}

	cleaned := filepath.Clean(p)
	if cleaned == "/" || isSystemPath(cleaned) {
		return "", ErrInvalidPath
	}

	resolved, err := filepath.EvalSymlinks(cleaned)
	if err != nil {
		return "", err
	}
	if resolved == "/" || isSystemPath(resolved) {
		return "", ErrInvalidPath
	}

	return cleaned, nil
}

func checkChars(p string) error {
	for _, r := range p {
		// Control characters can end the smb.conf line and start a new
		// directive; `%` triggers Samba variable substitution.
		if r < 0x20 || r == 0x7f || r == '%' {
			return ErrInvalidChars
		}
	}
	base := filepath.Base(p)
	if strings.ContainsAny(base, "[]") {
		return ErrInvalidChars
	}
	return nil
}

func isSystemPath(p string) bool {
	for _, root := range systemRoots {
		if p == root || strings.HasPrefix(p, root+"/") {
			return true
		}
	}
	return false
}

// RenderConfig returns the contents of smb.casa.conf for the given shares.
// Shares whose path no longer passes validation are skipped and returned so
// the caller can log them. With recycle, deleted files go to RecycleDir; pass
// it only if RecycleAvailable.
func RenderConfig(shares []Share, recycle bool) (string, []Share) {
	var b strings.Builder
	var skipped []Share

	for _, share := range shares {
		path, err := ValidatePath(share.Path)
		if err != nil {
			skipped = append(skipped, share)
			continue
		}
		name := filepath.Base(path)

		fmt.Fprintf(&b, "\n[%s]\n", name)
		fmt.Fprintf(&b, "comment = 6DAiNAS share %s\n", name)
		fmt.Fprintf(&b, "path = %s\n", path)
		b.WriteString("browseable = yes\n")
		b.WriteString("read only = no\n")
		b.WriteString("guest ok = no\n")
		fmt.Fprintf(&b, "valid users = %s\n", Username)
		b.WriteString("create mask = 0664\n")
		b.WriteString("directory mask = 0775\n")
		// Files are written as root so they stay editable from the web file
		// manager, which also runs as root. Only the authenticated share
		// account can reach this, and system paths are refused above.
		b.WriteString("force user = root\n")
		b.WriteString(hideRecycleDir())
		if recycle {
			b.WriteString(recycleConfig())
		}
	}

	return b.String(), skipped
}

// Runner runs an external command, feeding stdin when non-empty.
type Runner func(stdin string, name string, args ...string) error

// ExecRunner runs commands with os/exec, never through a shell.
func ExecRunner(stdin string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Account manages the share account and its stored credentials.
type Account struct {
	CredentialsFile string
	Run             Runner
	UserExists      func(name string) bool
}

// NewAccount returns an Account that stores credentials at credentialsFile.
func NewAccount(credentialsFile string) *Account {
	return &Account{
		CredentialsFile: credentialsFile,
		Run:             ExecRunner,
		UserExists: func(name string) bool {
			return exec.Command("id", "-u", name).Run() == nil
		},
	}
}

// Ensure makes sure the system user and Samba password exist, generating a
// password on first use, and returns the credentials.
func (a *Account) Ensure() (Credentials, error) {
	if creds, err := a.applyRestored(); err == nil {
		return creds, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return Credentials{}, err
	}
	if creds, err := a.load(); err == nil {
		if err := a.ensureUser(); err != nil {
			return Credentials{}, err
		}
		return creds, nil
	}

	password, err := GeneratePassword()
	if err != nil {
		return Credentials{}, err
	}
	return a.SetPassword(password)
}

// applyRestored sets the password that a configuration restore brought back
// (#199). Samba keeps passwords in a database of its own, which is not in the
// backup, so putting the file back is not enough. Without a restored file the
// error is os.ErrNotExist.
func (a *Account) applyRestored() (Credentials, error) {
	file := a.CredentialsFile + ".restored"
	restored, err := (&Account{CredentialsFile: file}).load()
	if errors.Is(err, os.ErrNotExist) {
		return Credentials{}, err
	}
	// A damaged file falls back to a generated password.
	creds, err := a.SetPassword(restored.Password)
	if err != nil {
		return Credentials{}, err
	}
	return creds, os.Remove(file)
}

// SetPassword sets a new password for the share account. An empty password
// generates a random one.
func (a *Account) SetPassword(password string) (Credentials, error) {
	if password == "" {
		generated, err := GeneratePassword()
		if err != nil {
			return Credentials{}, err
		}
		password = generated
	}
	if err := ValidatePassword(password); err != nil {
		return Credentials{}, err
	}
	if err := a.ensureUser(); err != nil {
		return Credentials{}, err
	}
	// smbpasswd -s reads the new password twice from stdin.
	if err := a.Run(password+"\n"+password+"\n", "smbpasswd", "-a", "-s", Username); err != nil {
		return Credentials{}, err
	}
	if err := a.Run("", "smbpasswd", "-e", Username); err != nil {
		return Credentials{}, err
	}

	creds := Credentials{Username: Username, Password: password}
	if err := a.save(creds); err != nil {
		return Credentials{}, err
	}
	return creds, nil
}

func (a *Account) ensureUser() error {
	if a.UserExists(Username) {
		return nil
	}
	return a.Run("", "useradd", "--system", "--no-create-home", "--shell", "/usr/sbin/nologin", Username)
}

func (a *Account) load() (Credentials, error) {
	data, err := os.ReadFile(a.CredentialsFile)
	if err != nil {
		return Credentials{}, err
	}
	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		return Credentials{}, err
	}
	if creds.Username != Username || ValidatePassword(creds.Password) != nil {
		return Credentials{}, errors.New("stored samba credentials are invalid")
	}
	return creds, nil
}

func (a *Account) save(creds Credentials) error {
	data, err := json.Marshal(creds)
	if err != nil {
		return err
	}
	dir := filepath.Dir(a.CredentialsFile)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".samba-credentials-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), a.CredentialsFile)
}

// ValidatePassword checks a user-chosen share password.
func ValidatePassword(p string) error {
	if len(p) < minPasswordLength || len(p) > maxPasswordLength {
		return ErrBadPassword
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return ErrBadPassword
		}
	}
	return nil
}

// GeneratePassword returns a random password without look-alike characters.
func GeneratePassword() (string, error) {
	var b strings.Builder
	max := big.NewInt(int64(len(passwordAlphabet)))
	for i := 0; i < generatedLength; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b.WriteByte(passwordAlphabet[n.Int64()])
	}
	return b.String(), nil
}

// HardenGlobalConfig turns off guest fallback in an existing smb.conf that
// 6DAiNAS-OS wrote earlier, returning the updated text and whether it changed.
func HardenGlobalConfig(smbConf string) (string, bool) {
	updated := strings.ReplaceAll(smbConf, "map to guest = bad user", "map to guest = never")
	return updated, updated != smbConf
}
