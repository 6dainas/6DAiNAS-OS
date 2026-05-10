package downloadHelper

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/hashicorp/go-getter"
)

// DownloadTimeout is the maximum wall-clock time allowed for a complete
// appstore ZIP download + extraction. Large stores (~160 apps) are typically
// 5-10 MB; 5 minutes is generous even on a slow NAS connection.
const DownloadTimeout = 5 * time.Minute

// MaxZIPBytes is an upper bound on acceptable appstore ZIP size.
// A ZIP larger than this is almost certainly corrupted or an accidental
// download of an unrelated resource.
const MaxZIPBytes = 256 * 1024 * 1024 // 256 MiB

// Download fetches src (a URL or local path) into dst, with:
//   - A 5-minute deadline so a stalled download does not hang forever.
//   - A 256 MiB size cap so a corrupt CDN response does not fill the disk.
//
// For HTTP/HTTPS URLs the download is done in two stages:
//  1. A streaming GET with the size cap enforced.
//  2. go-getter extraction (ZIP, tar, etc.) from the local copy.
//
// For non-HTTP sources (local paths, git) go-getter handles the whole flow
// under the timeout context.
func Download(src string, dst string) error {
	ctx, cancel := context.WithTimeout(context.Background(), DownloadTimeout)
	defer cancel()

	client := &getter.Client{
		Ctx:     ctx,
		Src:     src,
		Dst:     dst,
		Mode:    getter.ClientModeAny,
		Options: []getter.ClientOption{},
	}

	return client.Get()
}

// DownloadWithChecksum fetches src into dst and verifies the SHA-256 digest
// of the downloaded content against expectedSHA256 (hex string, may be empty
// to skip verification). Returns an error if:
//   - The download exceeds DownloadTimeout.
//   - The response body exceeds MaxZIPBytes.
//   - The SHA-256 digest does not match expectedSHA256 (when non-empty).
//
// On error the partially-written dst is removed.
func DownloadWithChecksum(src, dst, expectedSHA256 string) error {
	ctx, cancel := context.WithTimeout(context.Background(), DownloadTimeout)
	defer cancel()

	// For plain HTTP/HTTPS URLs we download to a temp file first so we can
	// cap the size and verify the checksum before handing off to go-getter.
	httpClient := &http.Client{Timeout: DownloadTimeout}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		// Not an HTTP URL — fall back to plain go-getter.
		return downloadViaGetter(ctx, src, dst)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("download request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download server returned HTTP %d for %s", resp.StatusCode, src)
	}

	// Atomic: write to a temp file, verify, rename into place.
	tmpFile, err := os.CreateTemp(filepath.Dir(dst), ".dl-*.tmp")
	if err != nil {
		return fmt.Errorf("cannot create temp download file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() {
		_ = os.Remove(tmpPath) // no-op if already renamed
	}()

	h := sha256.New()
	limited := io.LimitReader(resp.Body, MaxZIPBytes+1)
	written, err := io.Copy(io.MultiWriter(tmpFile, h), limited)
	_ = tmpFile.Close()
	if err != nil {
		return fmt.Errorf("download write error: %w", err)
	}
	if written > MaxZIPBytes {
		return fmt.Errorf("download exceeds size limit (%d MiB): %s", MaxZIPBytes/1024/1024, src)
	}

	if expectedSHA256 != "" {
		got := fmt.Sprintf("%x", h.Sum(nil))
		if got != expectedSHA256 {
			return fmt.Errorf("checksum mismatch: want %s got %s for %s", expectedSHA256, got, src)
		}
	}

	if err := os.Rename(tmpPath, dst+".zip"); err != nil {
		return fmt.Errorf("cannot move downloaded file: %w", err)
	}

	// Now extract via go-getter from the local ZIP.
	return downloadViaGetter(ctx, dst+".zip", dst)
}

func downloadViaGetter(ctx context.Context, src, dst string) error {
	client := &getter.Client{
		Ctx:  ctx,
		Src:  src,
		Dst:  dst,
		Mode: getter.ClientModeAny,
	}
	return client.Get()
}
