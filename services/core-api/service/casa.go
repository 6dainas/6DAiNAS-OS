package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/common"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/version"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"
)

type CasaService interface {
	GetCasaosVersion() model.Version
}

type casaService struct{}

// ReleasesAPIURL lists the 6DAiNAS-OS releases, newest first. The update
// check used to ask config ServerApi + "/v1/sys/version", a CasaOS cloud
// endpoint that install.6dainas.cloud does not serve, so every NAS reported
// "at the latest version". The repository is public, so the GitHub API needs
// no token. A var so tests can point it at a local server.
var ReleasesAPIURL = "https://api.github.com/repos/6dainas/6DAiNAS-OS/releases?per_page=30"

const (
	casaVersionCacheKey = "casa_version"
	maxReleasesBytes    = 4 << 20
	versionFoundTTL     = 20 * time.Minute
	versionFailedTTL    = time.Minute
)

var releasesClient = &http.Client{Timeout: 20 * time.Second}

type githubRelease struct {
	TagName     string    `json:"tag_name"`
	Body        string    `json:"body"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
}

// versionLookup lets simultaneous callers share one request to GitHub.
var versionLookup singleflight.Group

// GetCasaosVersion returns the newest published 6DAiNAS-OS release, or an
// empty Version when it cannot be fetched. A found version is cached for 20
// minutes so the UI does not spend GitHub's anonymous rate limit. A failure is
// remembered for a minute: without internet every page that asks would
// otherwise wait for the full timeout again.
func (o *casaService) GetCasaosVersion() model.Version {
	if v, ok := cachedVersion(); ok {
		return v
	}
	result, _, _ := versionLookup.Do(casaVersionCacheKey, func() (interface{}, error) {
		// Another caller may have just finished the lookup.
		if v, ok := cachedVersion(); ok {
			return v, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		v, err := fetchLatestRelease(ctx, ReleasesAPIURL, includePrereleases(common.VERSION))
		if err != nil {
			logger.Error("failed to check for a newer 6DAiNAS-OS release", zap.Error(err))
			v = model.Version{}
		}
		keep := versionFoundTTL
		if v.Version == "" {
			keep = versionFailedTTL
		}
		Cache.Set(casaVersionCacheKey, v, keep)
		return v, nil
	})
	return result.(model.Version)
}

func cachedVersion() (model.Version, bool) {
	result, ok := Cache.Get(casaVersionCacheKey)
	if !ok {
		return model.Version{}, false
	}
	v, ok := result.(model.Version)
	return v, ok
}

// includePrereleases: a NAS on a prerelease (beta, rc) is offered newer
// prereleases; a NAS on a stable version is offered stable releases only.
func includePrereleases(current string) bool {
	return strings.Contains(current, "-")
}

// fetchLatestRelease returns the highest-versioned non-draft release. It
// compares versions rather than trusting list order, and treats a semver
// prerelease tag as a prerelease even if the GitHub flag is not set (the
// betas are published as normal releases).
func fetchLatestRelease(ctx context.Context, url string, withPrereleases bool) (model.Version, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return model.Version{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "6DAiNAS-OS/"+common.VERSION)

	res, err := releasesClient.Do(req)
	if err != nil {
		return model.Version{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return model.Version{}, fmt.Errorf("release list: %s", res.Status)
	}

	var releases []githubRelease
	if err := json.NewDecoder(io.LimitReader(res.Body, maxReleasesBytes)).Decode(&releases); err != nil {
		return model.Version{}, fmt.Errorf("decode release list: %w", err)
	}

	var best *githubRelease
	for i := range releases {
		r := &releases[i]
		tag := version.Canonical(r.TagName)
		if r.Draft || tag == "" {
			continue
		}
		if !withPrereleases && (r.Prerelease || strings.Contains(tag, "-")) {
			continue
		}
		if best == nil || version.IsNewer(tag, best.TagName) {
			best = r
		}
	}
	if best == nil {
		return model.Version{}, nil
	}
	return model.Version{
		Version:   strings.TrimPrefix(strings.TrimSpace(best.TagName), "v"),
		ChangeLog: best.Body,
		CreatedAt: best.PublishedAt,
		UpdatedAt: best.PublishedAt,
	}, nil
}

func NewCasaService() CasaService {
	return &casaService{}
}
