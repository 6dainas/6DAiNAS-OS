// Package downloadHelper fetches app-store archives.
//
// App stores are .zip archives served over HTTPS. Download accepts nothing
// else: no other URL schemes or archive formats (the go-getter based version
// also fetched git, hg, s3 and file URLs), bounded download and extraction
// sizes, and no archive entry may land outside the destination directory.
package downloadHelper

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Limits for one app-store archive. The project's own catalog is about
// 1.3 MB zipped (4 MB, 165 files unpacked); these leave room for large
// third-party stores.
const (
	MaxArchiveBytes   int64 = 64 << 20  // compressed size
	MaxExtractedBytes int64 = 256 << 20 // total uncompressed size
	MaxArchiveEntries       = 20000
	MaxRedirects            = 5
	DownloadTimeout         = 2 * time.Minute
)

// The limits in force; tests lower them.
var (
	maxArchiveBytes   = MaxArchiveBytes
	maxExtractedBytes = MaxExtractedBytes
	maxArchiveEntries = MaxArchiveEntries
)

var (
	// ErrInvalidURL is returned for anything but an https URL of a .zip file.
	ErrInvalidURL = errors.New("an app store must be an https:// URL of a .zip archive")
	// ErrTooLarge is returned when an archive exceeds the size limits.
	ErrTooLarge = errors.New("app store archive is too large")
	// ErrUnsafeArchive is returned for archives with entries that would be
	// written outside the destination, or that are links or devices.
	ErrUnsafeArchive = errors.New("app store archive contains an unsafe entry")
)

// ValidateURL returns the parsed URL when raw is an https URL with a host,
// no embedded credentials, and a path that ends in ".zip".
func ValidateURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	if u.Scheme != "https" || u.Host == "" || u.User != nil || u.Opaque != "" {
		return nil, ErrInvalidURL
	}
	if !strings.HasSuffix(strings.ToLower(u.Path), ".zip") {
		return nil, ErrInvalidURL
	}
	return u, nil
}

// CheckRedirect only follows a few redirects, and only to https URLs.
func CheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= MaxRedirects {
		return fmt.Errorf("stopped after %d redirects", MaxRedirects)
	}
	if req.URL.Scheme != "https" {
		return fmt.Errorf("%w: redirect to %s", ErrInvalidURL, req.URL.Redacted())
	}
	return nil
}

// Client is the HTTP client used for app-store requests.
var Client = &http.Client{Timeout: DownloadTimeout, CheckRedirect: CheckRedirect}

// Download fetches the .zip archive at src and extracts it into dst.
func Download(src string, dst string) error {
	return DownloadContext(context.Background(), src, dst)
}

// DownloadContext is Download with a context.
func DownloadContext(ctx context.Context, src string, dst string) error {
	u, err := ValidateURL(src)
	if err != nil {
		return err
	}

	archive, err := fetch(ctx, u)
	if err != nil {
		return err
	}
	defer os.Remove(archive)

	return Extract(archive, dst)
}

func fetch(ctx context.Context, u *url.URL) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	res, err := Client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("downloading %s: %s", u.Redacted(), res.Status)
	}
	if res.ContentLength > maxArchiveBytes {
		return "", fmt.Errorf("%w: %d bytes (limit %d)", ErrTooLarge, res.ContentLength, maxArchiveBytes)
	}

	tmp, err := os.CreateTemp("", "appstore-*.zip")
	if err != nil {
		return "", err
	}
	n, err := io.Copy(tmp, io.LimitReader(res.Body, maxArchiveBytes+1))
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil && n > maxArchiveBytes {
		err = fmt.Errorf("%w: more than %d bytes", ErrTooLarge, maxArchiveBytes)
	}
	if err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

// Extract unpacks the zip archive at archivePath into dst, which is created
// if needed. Only regular files and directories are extracted; an entry with
// an absolute path, a ".." element, or a link or device type fails the whole
// extraction, as do archives over MaxArchiveEntries entries or
// MaxExtractedBytes uncompressed. Sizes are counted while decompressing, not
// taken from the archive headers.
func Extract(archivePath string, dst string) error {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("opening app store archive: %w", err)
	}
	defer r.Close()

	if len(r.File) > maxArchiveEntries {
		return fmt.Errorf("%w: %d entries (limit %d)", ErrTooLarge, len(r.File), maxArchiveEntries)
	}

	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}

	budget := maxExtractedBytes
	for _, f := range r.File {
		name := f.Name
		// Zip names use "/"; a backslash, an absolute path or a ".." that
		// climbs out of dst is refused (filepath.IsLocal).
		if strings.Contains(name, `\`) || !filepath.IsLocal(strings.TrimSuffix(name, "/")) {
			return fmt.Errorf("%w: %q", ErrUnsafeArchive, name)
		}
		target := filepath.Join(dst, filepath.FromSlash(name))

		mode := f.Mode()
		switch {
		case mode.IsDir():
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		case !mode.IsRegular():
			return fmt.Errorf("%w: %q is not a regular file", ErrUnsafeArchive, name)
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		written, err := extractFile(f, target, budget)
		if err != nil {
			return err
		}
		budget -= written
	}
	return nil
}

func extractFile(f *zip.File, target string, budget int64) (int64, error) {
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer rc.Close()

	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, io.LimitReader(rc, budget+1))
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err == nil && n > budget {
		err = fmt.Errorf("%w: more than %d bytes uncompressed", ErrTooLarge, maxExtractedBytes)
	}
	return n, err
}
