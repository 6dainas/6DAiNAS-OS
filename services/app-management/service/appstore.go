package service

import (
	"crypto/md5" // nolint: gosec
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/iampmpksamy/6dainas-os/services/app-management/codegen"
	"github.com/iampmpksamy/6dainas-os/services/app-management/common"
	"github.com/iampmpksamy/6dainas-os/services/app-management/pkg/config"
	"github.com/iampmpksamy/6dainas-os/services/app-management/pkg/utils/downloadHelper"
	"github.com/iampmpksamy/6dainas-os/common/utils/file"
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/samber/lo"
	"go.uber.org/zap"
)

type AppStore interface {
	Catalog() (map[string]*ComposeApp, error)
	CategoryMap() (map[string]codegen.CategoryInfo, error)
	ComposeApp(id string) (*ComposeApp, error)
	Recommend() ([]string, error)
	UpdateCatalog() error
	WorkDir() (string, error)
}

type appStore struct {
	categoryMap map[string]codegen.CategoryInfo
	catalog     map[string]*ComposeApp
	recommend   []string
	url         string

	// changeDetector replaces the single lastAPPStoreSize int64.
	// It tracks both ETag and Content-Length so CDNs that serve a constant
	// Content-Length (e.g. pre-compressed assets with a static size) are
	// handled correctly via ETag-first change detection.
	changeDetector *updateChangeDetector
}

var (
	appStoreMap = make(map[string]*appStore)

	ErrNotAppStore             = fmt.Errorf("not an appstore")
	ErrDefaultAppStoreNotFound = fmt.Errorf("default appstore not found")
)

func (s *appStore) CategoryMap() (map[string]codegen.CategoryInfo, error) {
	if s.categoryMap != nil {
		return s.categoryMap, nil
	}

	workdir, err := s.WorkDir()
	if err != nil {
		return nil, err
	}

	storeRoot, err := StoreRoot(workdir)
	if err != nil {
		return nil, err
	}

	categoryMap := LoadCategoryMap(storeRoot)

	s.categoryMap = categoryMap

	return s.categoryMap, nil
}

// updateChangeDetector tracks the last-seen ETag and Content-Length for a
// single appstore URL. ETag is preferred when the CDN sends it; size is the
// fallback. Both must agree that nothing changed before we skip the download.
type updateChangeDetector struct {
	lastSize  int64
	lastETag  string
}

// hasChanged probes the remote URL with a HEAD request and returns true if
// the content appears to have changed since the last successful sync.
// Fails-open (returns true) on any error so a network glitch never permanently
// blocks a sync.
func (d *updateChangeDetector) hasChanged(rawURL string) (bool, int64, string) {
	headClient := &http.Client{Timeout: 10 * time.Second}
	res, err := headClient.Head(rawURL)
	if err != nil {
		logger.Warn("[APPSTORE] HEAD request failed — forcing re-sync", zap.String("url", rawURL), zap.Error(err))
		return true, -1, ""
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		logger.Warn("[APPSTORE] HEAD returned non-200 — forcing re-sync",
			zap.String("url", rawURL), zap.Int("status", res.StatusCode))
		return true, -1, ""
	}

	etag := res.Header.Get("ETag")
	size := res.ContentLength

	// ETag is the most reliable signal; use it when available.
	if etag != "" && d.lastETag != "" {
		if etag == d.lastETag {
			logger.Info("[APPSTORE] ETag unchanged — skipping download", zap.String("url", rawURL), zap.String("etag", etag))
			return false, size, etag
		}
		logger.Info("[APPSTORE] ETag changed — re-syncing", zap.String("url", rawURL), zap.String("new", etag), zap.String("old", d.lastETag))
		return true, size, etag
	}

	// Fall back to Content-Length when ETag is absent.
	// -1 means "unknown" — always re-sync in that case.
	if size < 0 || d.lastSize < 0 {
		logger.Info("[APPSTORE] Content-Length unknown — re-syncing", zap.String("url", rawURL))
		return true, size, etag
	}
	if size == d.lastSize {
		logger.Info("[APPSTORE] Content-Length unchanged — skipping download", zap.String("url", rawURL), zap.Int64("size", size))
		return false, size, etag
	}
	logger.Info("[APPSTORE] Content-Length changed — re-syncing", zap.String("url", rawURL), zap.Int64("new", size), zap.Int64("old", d.lastSize))
	return true, size, etag
}

func (s *appStore) UpdateCatalog() error {
	isSuccessful := false

	if _, err := url.Parse(s.url); err != nil {
		return err
	}

	// Check whether the appstore ZIP content has changed since the last sync.
	// Use ETag-first, Content-Length fallback to avoid downloading identical content.
	if s.changeDetector == nil {
		s.changeDetector = &updateChangeDetector{}
	}
	changed, newSize, newETag := s.changeDetector.hasChanged(s.url)
	if !changed {
		return nil
	}

	defer func() {
		if isSuccessful {
			s.changeDetector.lastSize = newSize
			s.changeDetector.lastETag = newETag
		}
	}()

	workdir, err := s.WorkDir()
	if err != nil {
		return err
	}
	tmpDir := workdir + ".tmp"

	// Clean any stale tmp directory left by a previous interrupted sync.
	if file.Exists(tmpDir) {
		logger.Warn("[APPSTORE] stale tmpDir found — removing before re-download",
			zap.String("tmpDir", tmpDir))
		if rmErr := file.RMDir(tmpDir); rmErr != nil {
			logger.Error("[APPSTORE] failed to remove stale tmpDir", zap.Error(rmErr))
		}
	}

	defer func() {
		// Always clean up the temp dir (even if extraction succeeded; the
		// rename below moves it to workdir, so this is a no-op on success).
		if file.Exists(tmpDir) {
			if err := file.RMDir(tmpDir); err != nil {
				logger.Error("failed to remove temp appstore workdir", zap.Error(err), zap.String("tmpDir", tmpDir))
			}
		}
	}()

	if err := downloadHelper.Download(s.url, tmpDir); err != nil {
		return fmt.Errorf("[APPSTORE] download failed: %w", err)
	}

	// Validate that the extraction produced a recognisable appstore layout.
	// StoreRoot looks for an Apps/ directory; if absent the ZIP was corrupt or
	// not an appstore package. Quarantine it rather than overwriting the live store.
	tmpStoreRoot, rootErr := StoreRoot(tmpDir)
	if rootErr != nil {
		// Quarantine: move the bad download aside for diagnostics.
		quarantineDir := workdir + ".quarantine"
		_ = file.RMDir(quarantineDir)
		if mvErr := os.Rename(tmpDir, quarantineDir); mvErr == nil {
			logger.Error("[APPSTORE] corrupt appstore quarantined",
				zap.String("url", s.url),
				zap.String("quarantine", quarantineDir),
				zap.Error(rootErr))
		} else {
			logger.Error("[APPSTORE] corrupt appstore (quarantine also failed)",
				zap.String("url", s.url),
				zap.Error(rootErr))
		}
		return fmt.Errorf("[APPSTORE] downloaded content is not a valid appstore (no Apps/ dir): %w", rootErr)
	}

	// Validate minimum app count to detect partial extractions.
	const minAppsRequired = 1
	trialCatalog, catalogErr := BuildCatalog(tmpStoreRoot)
	if catalogErr != nil || len(trialCatalog) < minAppsRequired {
		quarantineDir := workdir + ".quarantine"
		_ = file.RMDir(quarantineDir)
		_ = os.Rename(tmpDir, quarantineDir)
		return fmt.Errorf("[APPSTORE] extracted store has only %d apps (minimum %d): %w",
			len(trialCatalog), minAppsRequired, catalogErr)
	}

	// make a backup of existing workdir
	if file.Exists(workdir) {
		backupDir := workdir + ".backup"

		if err := file.RMDir(backupDir); err != nil {
			return err
		}

		if err := os.Rename(workdir, backupDir); err != nil {
			return err
		}

		defer func() {
			if isSuccessful {
				if err := file.RMDir(backupDir); err != nil {
					logger.Error("failed to remove backup appstore workdir", zap.Error(err), zap.String("backupDir", backupDir))
				}
				return
			}

			if err := file.RMDir(workdir); err != nil {
				logger.Error("failed to remove appstore workdir", zap.Error(err), zap.String("workdir", workdir))
			}

			if err := os.Rename(backupDir, workdir); err != nil {
				logger.Error("failed to restore backup appstore workdir", zap.Error(err), zap.String("backupDir", backupDir), zap.String("workdir", workdir))
			}
		}()
	}

	if err := os.Rename(tmpDir, workdir); err != nil {
		return err
	}

	storeRoot, err := StoreRoot(workdir)
	if err != nil {
		return err
	}

	placeholderFile := filepath.Join(storeRoot, ".6dainas-appstore")
	if err := file.CreateFileAndWriteContent(placeholderFile, s.url); err != nil {
		return err
	}

	s.catalog, err = BuildCatalog(storeRoot)
	if err != nil {
		return err
	}

	s.categoryMap = LoadCategoryMap(storeRoot)

	s.recommend = LoadRecommend(storeRoot)

	isSuccessful = true

	return nil
}

func (s *appStore) Recommend() ([]string, error) {
	if s.recommend != nil && len(s.recommend) > 0 {
		return s.recommend, nil
	}

	workdir, err := s.WorkDir()
	if err != nil {
		return nil, err
	}

	storeRoot, err := StoreRoot(workdir)
	if err != nil {
		return nil, err
	}

	return LoadRecommend(storeRoot), nil
}

func (s *appStore) Catalog() (map[string]*ComposeApp, error) {
	if s.catalog != nil && len(s.catalog) > 0 {
		return s.catalog, nil
	}

	workdir, err := s.WorkDir()
	if err != nil {
		return nil, err
	}

	storeRoot, err := StoreRoot(workdir)
	if err != nil {
		return nil, err
	}

	catalog, err := BuildCatalog(storeRoot)
	if err != nil {
		return nil, err
	}

	s.catalog = catalog

	return s.catalog, nil
}

func (s *appStore) ComposeApp(appStoreID string) (*ComposeApp, error) {
	catalog, err := s.Catalog()
	if err != nil {
		return nil, err
	}

	if composeApp, ok := catalog[appStoreID]; ok {
		return composeApp, nil
	}

	return nil, nil
}

func (s *appStore) WorkDir() (string, error) {
	if s.url == "default" {
		return filepath.Join(config.AppInfo.AppStorePath, s.url), nil
	}

	parsedURL, err := url.Parse(s.url)
	if err != nil {
		return "", err
	}

	appstoreKey := strings.ToLower(parsedURL.Path)

	hash := fmt.Sprintf("%x", md5.Sum([]byte(appstoreKey))) //nolint: gosec

	return filepath.Join(config.AppInfo.AppStorePath, parsedURL.Host, hash), nil
}

func AppStoreByURL(appstoreURL string) (AppStore, error) {
	_, err := url.Parse(appstoreURL)
	if err != nil {
		return nil, err
	}

	// a appstoreKey is a normalized appstore url where everything is in lowercase
	appstoreKey := strings.ToLower(appstoreURL)
	if appstore, ok := appStoreMap[appstoreKey]; ok {
		return appstore, nil
	}

	appStoreMap[appstoreKey] = &appStore{
		url:     appstoreURL,
		catalog: map[string]*ComposeApp{},
	}

	return appStoreMap[appstoreKey], nil
}

func NewDefaultAppStore() (AppStore, error) {
	storeRoot := filepath.Join(config.AppInfo.AppStorePath, "default")

	if !file.Exists(storeRoot) {
		return nil, ErrDefaultAppStoreNotFound
	}

	categoryMap := LoadCategoryMap(storeRoot)

	catalog, err := BuildCatalog(storeRoot)
	if err != nil {
		return nil, err
	}

	recommend := LoadRecommend(storeRoot)

	return &appStore{
		url:         "default",
		categoryMap: categoryMap,
		catalog:     catalog,
		recommend:   recommend,
	}, nil
}

func LoadCategoryMap(storeRoot string) map[string]codegen.CategoryInfo {
	categoryListFile := filepath.Join(storeRoot, common.CategoryListFileName)

	// unmarsal category list
	categoryList := []codegen.CategoryInfo{}

	if !file.Exists(categoryListFile) {
		return map[string]codegen.CategoryInfo{}
	}

	buf := file.ReadFullFile(categoryListFile)

	if err := json.Unmarshal(buf, &categoryList); err != nil {
		logger.Error("failed to unmarshal category list", zap.Error(err), zap.String("categoryListFile", categoryListFile))
		return map[string]codegen.CategoryInfo{}
	}

	categoryList = lo.Filter(categoryList, func(category codegen.CategoryInfo, i int) bool {
		return category.Name != nil && *category.Name != ""
	})

	categoryList = lo.Map(categoryList, func(category codegen.CategoryInfo, i int) codegen.CategoryInfo {
		if category.Font == nil || *category.Font == "" {
			category.Font = lo.ToPtr(common.DefaultCategoryFont)
		}

		if category.Description == nil {
			category.Description = lo.ToPtr("")
		}

		return category
	})

	return lo.SliceToMap(categoryList, func(category codegen.CategoryInfo) (string, codegen.CategoryInfo) {
		return *category.Name, category
	})
}

func LoadRecommend(storeRoot string) []string {
	recommendListFile := filepath.Join(storeRoot, common.RecommendListFileName)

	// unmarsal recommend list
	recommendList := []interface{}{}

	if !file.Exists(recommendListFile) {
		logger.Info("recommend list file not found", zap.String("recommendListFile", recommendListFile))
		return []string{}
	}

	buf := file.ReadFullFile(recommendListFile)
	if err := json.Unmarshal(buf, &recommendList); err != nil {
		logger.Error("failed to unmarshal recommend list", zap.Error(err), zap.String("recommendListFile", recommendListFile))
		return []string{}
	}

	result := lo.Map(recommendList, func(item interface{}, i int) string {
		recommendItem, ok := item.(map[string]interface{})
		if !ok {
			return ""
		}

		storeAppID, ok := recommendItem["appid"]
		if !ok {
			return ""
		}

		return storeAppID.(string)
	})

	return result
}

func BuildCatalog(storeRoot string) (map[string]*ComposeApp, error) {
	catalog := map[string]*ComposeApp{}

	// walk through each folder under storeRoot/Apps and build the catalog
	if err := filepath.WalkDir(filepath.Join(storeRoot, common.AppsDirectoryName), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !d.IsDir() {
			return nil
		}

		composeFile := filepath.Join(path, common.ComposeYAMLFileName)
		if !file.Exists(composeFile) {
			// retry with ".yaml" extension
			composeFile = strings.TrimSuffix(composeFile, ".yml") + ".yaml"
			if !file.Exists(composeFile) {
				return nil
			}
		}

		composeYAML := file.ReadFullFile(composeFile)
		if len(composeYAML) == 0 {
			return nil
		}

		composeApp, err := NewComposeAppFromYAML(composeYAML, true, false)
		if err != nil {
			logger.Info("failed to parse compose app - contact the contributor of this app to fix it", zap.Error(err), zap.String("composeFile", composeFile))
			return fs.SkipDir // skip invalid compose app
		}

		// Preserve the on-disk path so the /compose endpoint can serve the raw file
		// (yaml.Marshal strips x-casaos/x-6dainas extension blocks).
		composeApp.ComposeFiles = []string{composeFile}

		catalog[composeApp.Name] = composeApp

		return nil
	}); err != nil {
		return nil, err
	}

	return catalog, nil
}

func StoreRoot(workdir string) (string, error) {
	storeRoot := ""

	// locate the path that contains the Apps directory
	if err := filepath.WalkDir(workdir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() && d.Name() == common.AppsDirectoryName {
			storeRoot = filepath.Dir(path)
			return filepath.SkipDir
		}

		return nil
	}); err != nil {
		return "", err
	}

	if storeRoot != "" {
		return storeRoot, nil
	}

	return "", ErrNotAppStore
}
