package service

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/IceWhaleTech/CasaOS/common"
)

// The in-app update (#12) no longer runs `curl <url> | bash`. It downloads
// the update.sh published with the target release, checks it against that
// release's checksums.txt and, once a release signing key is built in
// (common.ReleaseSigningPublicKey), the Ed25519 signature of checksums.txt.
// Only a script that passes is written to disk and run. update.sh then
// verifies every package against the same signed checksums.txt.

// ReleaseBaseURL serves release files as <base><tag>/<file>.
const ReleaseBaseURL = "https://install.6dainas.cloud/releases/"

const (
	maxChecksumsBytes = 1 << 20
	maxSignatureBytes = 4 << 10
	maxScriptBytes    = 4 << 20
)

var (
	releaseTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$`)
	sha256Hex  = regexp.MustCompile(`^[0-9a-f]{64}$`)

	// ErrReleaseNotSigned means a signing key is configured but the release
	// has no checksums.txt.sig.
	ErrReleaseNotSigned = errors.New("the release has no signature")
	// ErrReleaseSignature means checksums.txt does not match its signature.
	ErrReleaseSignature = errors.New("the release signature does not match")
	// ErrReleaseChecksum means a file does not match checksums.txt.
	ErrReleaseChecksum = errors.New("the file does not match the release checksums")
	// ErrReleaseVersion means the checksums belong to another release.
	ErrReleaseVersion = errors.New("the release checksums are for another version")
)

// releaseClient refuses to follow redirects to plain http.
var releaseClient = &http.Client{
	Timeout: 2 * time.Minute,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || req.URL.Scheme != "https" {
			return fmt.Errorf("refusing redirect to %s", req.URL.Redacted())
		}
		return nil
	},
}

// ReleaseTag turns a version such as "0.6.1" or "v0.6.1" into a release tag,
// or fails for anything that is not a plain version.
func ReleaseTag(version string) (string, error) {
	tag := strings.TrimSpace(version)
	if !strings.HasPrefix(tag, "v") {
		tag = "v" + tag
	}
	if !releaseTag.MatchString(tag) {
		return "", fmt.Errorf("invalid release version %q", version)
	}
	return tag, nil
}

// ParseReleaseSigningKey decodes a base64 DER (SubjectPublicKeyInfo) Ed25519
// key. An empty string means no key is configured (nil, nil).
func ParseReleaseSigningKey(encoded string) (ed25519.PublicKey, error) {
	encoded = strings.TrimSpace(encoded)
	if encoded == "" {
		return nil, nil
	}
	der, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("release signing key: %w", err)
	}
	key, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, fmt.Errorf("release signing key: %w", err)
	}
	edKey, ok := key.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("release signing key is not an Ed25519 key")
	}
	return edKey, nil
}

// VerifyReleaseChecksums checks checksums against its base64 signature.
func VerifyReleaseChecksums(key ed25519.PublicKey, checksums, signature []byte) error {
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return ErrReleaseSignature
	}
	if !ed25519.Verify(key, checksums, sig) {
		return ErrReleaseSignature
	}
	return nil
}

// checksumFor returns the sha256 listed for name, matching the installers'
// checksum_line_for: "<64 hex>  [*][dir/]name".
func checksumFor(checksums []byte, name string) (string, bool) {
	scanner := bufio.NewScanner(bytes.NewReader(checksums))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 {
			continue
		}
		file := path.Base(strings.TrimPrefix(fields[1], "*"))
		if file == name && sha256Hex.MatchString(fields[0]) {
			return fields[0], true
		}
	}
	return "", false
}

// checksumsAreFor reports whether checksums lists a package of release tag.
// update.sh has no version in its name, so without this check the validly
// signed files of an older release, served under a newer tag, would pass and
// downgrade the system.
func checksumsAreFor(checksums []byte, tag string) bool {
	scanner := bufio.NewScanner(bytes.NewReader(checksums))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && strings.HasSuffix(fields[1], "-"+tag+".tar.gz") {
			return true
		}
	}
	return false
}

func fetchReleaseFile(ctx context.Context, url string, limit int64) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	res, err := releaseClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, res.StatusCode, fmt.Errorf("GET %s: %s", url, res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, res.StatusCode, err
	}
	if int64(len(body)) > limit {
		return nil, res.StatusCode, fmt.Errorf("GET %s: larger than %d bytes", url, limit)
	}
	return body, res.StatusCode, nil
}

// FetchVerifiedUpdateScript downloads update.sh for version from baseURL,
// verifies it as described above and writes it to a new private file whose
// path it returns. keyB64 is the base64 DER signing key ("" = not set).
func FetchVerifiedUpdateScript(ctx context.Context, baseURL, version, keyB64 string) (string, error) {
	tag, err := ReleaseTag(version)
	if err != nil {
		return "", err
	}
	key, err := ParseReleaseSigningKey(keyB64)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(baseURL, "https://") {
		return "", fmt.Errorf("release URL must be https: %s", baseURL)
	}
	release := strings.TrimSuffix(baseURL, "/") + "/" + tag + "/"

	checksums, _, err := fetchReleaseFile(ctx, release+"checksums.txt", maxChecksumsBytes)
	if err != nil {
		return "", err
	}
	if key != nil {
		signature, status, err := fetchReleaseFile(ctx, release+"checksums.txt.sig", maxSignatureBytes)
		if status == http.StatusNotFound {
			return "", ErrReleaseNotSigned
		}
		if err != nil {
			return "", err
		}
		if err := VerifyReleaseChecksums(key, checksums, signature); err != nil {
			return "", err
		}
	}

	if !checksumsAreFor(checksums, tag) {
		return "", fmt.Errorf("%w: no %s package is listed", ErrReleaseVersion, tag)
	}

	script, _, err := fetchReleaseFile(ctx, release+"update.sh", maxScriptBytes)
	if err != nil {
		return "", err
	}
	want, ok := checksumFor(checksums, "update.sh")
	if !ok {
		return "", fmt.Errorf("%w: update.sh is not listed", ErrReleaseChecksum)
	}
	sum := sha256.Sum256(script)
	if hex.EncodeToString(sum[:]) != want {
		return "", fmt.Errorf("%w: update.sh", ErrReleaseChecksum)
	}

	f, err := os.CreateTemp("", "6dainas-update-*.sh")
	if err != nil {
		return "", err
	}
	if _, err := f.Write(script); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), os.Chmod(f.Name(), 0o700)
}

// releaseSigningKey is the key compiled into this binary.
func releaseSigningKey() string { return common.ReleaseSigningPublicKey }
