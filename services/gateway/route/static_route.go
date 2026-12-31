package route

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Gateway/service"
	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
)

type StaticRoute struct {
	state *service.State
}

var startTime = time.Now()

func NewStaticRoute(state *service.State) *StaticRoute {
	return &StaticRoute{
		state: state,
	}
}

type CustomFS struct {
	base fs.FS
}

func NewCustomFS(prefix string) *CustomFS {
	return &CustomFS{
		base: fs.FS(os.DirFS(prefix)),
	}
}

func (c *CustomFS) Open(name string) (fs.File, error) {
	file, err := c.base.Open(name)
	if err != nil {
		return nil, err
	}
	return &CustomFile{
		File: file,
	}, nil
}

func (c *CustomFS) Stat(name string) (fs.FileInfo, error) {
	file, err := c.base.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	return &CustomFileInfo{
		FileInfo: info,
	}, nil
}

type CustomFile struct {
	fs.File
}

func (c *CustomFile) Stat() (fs.FileInfo, error) {
	info, err := c.File.Stat()
	if err != nil {
		return nil, err
	}
	return &CustomFileInfo{
		FileInfo: info,
	}, nil
}

func (c *CustomFile) Read(p []byte) (int, error) {
	if seeker, ok := c.File.(io.Reader); ok {
		return seeker.Read(p)
	}
	return 0, fmt.Errorf("file does not implement io.Reader")
}

func (c *CustomFile) Seek(offset int64, whence int) (int64, error) {
	if seeker, ok := c.File.(io.Seeker); ok {
		return seeker.Seek(offset, whence)
	}
	return 0, fmt.Errorf("file does not implement io.Seeker")
}

type CustomFileInfo struct {
	fs.FileInfo
}

func (c *CustomFileInfo) ModTime() time.Time {
	return startTime
}

var indexRE = regexp.MustCompile(`/($|modules/[^\/]*/($|(index\.(html?|aspx?|cgi|do|jsp))|((default|index|home)\.php)))`)

var faviconRE = regexp.MustCompile(`^/(favicon\.(?:ico|svg)|site\.webmanifest|browserconfig\.xml|img/icon/(?:favicon-(?:16x16|32x32)|apple-touch-icon|android-chrome-(?:192x192|512x512)|mstile-150x150)\.png)$`)

func setStaticResponseHeaders(ctx echo.Context) {
	urlPath := ctx.Request().URL.Path
	header := ctx.Response().Header()
	header.Set("X-Content-Type-Options", "nosniff")

	if urlPath == "/site.webmanifest" {
		header.Set(echo.HeaderContentType, "application/manifest+json; charset=utf-8")
	}

	// Browser favicon caches are unusually persistent. Always revalidate the
	// stable compatibility URLs; HTML also carries content-versioned URLs.
	if faviconRE.MatchString(urlPath) {
		header.Set(echo.HeaderCacheControl, "no-cache, must-revalidate")
	}
}

const uiV2Prefix = "/ui-v2/"

// uiV2DeepLink maps a UI 2.0 page typed without the hash (/ui-v2/apps) to the
// address its hash router reads (/ui-v2/#/apps). A name with a dot is a file
// that is really missing, so it keeps its 404.
func uiV2DeepLink(u *url.URL) (string, bool) {
	page, ok := strings.CutPrefix(u.EscapedPath(), uiV2Prefix)
	page = strings.Trim(page, "/")
	if !ok || page == "" || strings.Contains(path.Base(page), ".") {
		return "", false
	}
	target := uiV2Prefix + "#/" + page
	if u.RawQuery != "" {
		target += "?" + u.RawQuery
	}
	return target, true
}

func (s *StaticRoute) GetRoute() http.Handler {
	e := echo.New()
	e.IPExtractor = platform.ClientIP

	e.Use(echo_middleware.Gzip())
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(ctx echo.Context) error {
			setStaticResponseHeaders(ctx)
			if indexRE.MatchString(ctx.Request().URL.Path) {
				ctx.Response().Writer.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate, proxy-revalidate, max-age=0")
			}
			err := next(ctx)
			if errors.Is(err, echo.ErrNotFound) && ctx.Request().Method == http.MethodGet {
				if target, ok := uiV2DeepLink(ctx.Request().URL); ok {
					return ctx.Redirect(http.StatusFound, target)
				}
			}
			return err
		}
	})

	// sovle 304 cache problem by 'If-Modified-Since: Wed, 21 Oct 2015 07:28:00 GMT' from web browser
	e.StaticFS("/", NewCustomFS(s.state.GetWWWPath()))
	return e
}
