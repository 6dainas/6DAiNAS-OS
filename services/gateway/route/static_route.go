package route

import (
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/iampmpksamy/6dainas-os/services/gateway/service"
	"github.com/labstack/echo/v4"
	echo_middleware "github.com/labstack/echo/v4/middleware"
	"golang.org/x/time/rate"
)

// ── Phase 3: per-IP rate limiter for static asset serving ─────────────────────
// Limit: 60 requests/second burst per IP — generous for static files but
// prevents hammering from a single client (e.g., broken retry loops).
var (
	staticLimiters sync.Map
	staticTicker   = time.NewTicker(time.Hour)
)

func init() {
	// Hourly cleanup of stale limiter entries to bound memory growth.
	go func() {
		for range staticTicker.C {
			staticLimiters.Range(func(k, _ interface{}) bool {
				staticLimiters.Delete(k)
				return true
			})
		}
	}()
}

func getStaticLimiter(ip string) *rate.Limiter {
	if l, ok := staticLimiters.Load(ip); ok {
		return l.(*rate.Limiter)
	}
	lim := rate.NewLimiter(rate.Every(time.Second/60), 120) // 60 req/s, burst 120
	staticLimiters.Store(ip, lim)
	return lim
}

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

func setBrandAssetHeaders(c echo.Context) {
	path := c.Request().URL.Path
	header := c.Response().Header()

	if path == "/site.webmanifest" {
		header.Set(echo.HeaderContentType, "application/manifest+json; charset=utf-8")
	}

	// Browser favicon caches are unusually persistent. Always revalidate the
	// stable compatibility URLs; HTML also carries content-versioned URLs.
	if faviconRE.MatchString(path) {
		header.Set(echo.HeaderCacheControl, "no-cache, must-revalidate")
	}
}

func (s *StaticRoute) GetRoute() http.Handler {
	e := echo.New()
	wwwPath := s.state.GetWWWPath()

	// Phase 3: body size limit (protects against oversized uploads to static handler)
	e.Use(echo_middleware.BodyLimit("50MB"))

	// Phase 3: per-IP rate limiting for static file serving
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if !getStaticLimiter(c.RealIP()).Allow() {
				return c.JSON(http.StatusTooManyRequests, map[string]string{
					"error": "rate limit exceeded — slow down",
				})
			}
			return next(c)
		}
	})

	e.Use(echo_middleware.Gzip())
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			setBrandAssetHeaders(c)
			c.Response().Header().Set("X-Frame-Options", "DENY")
			c.Response().Header().Set("X-Content-Type-Options", "nosniff")
			c.Response().Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
			c.Response().Header().Set("X-XSS-Protection", "1; mode=block")
			c.Response().Header().Set("Content-Security-Policy",
				"default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https:; connect-src 'self' wss: ws: https://docs.google.com https://www.google.com; font-src 'self' data:;")
			return next(c)
		}
	})
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(ctx echo.Context) error {
			if indexRE.MatchString(ctx.Request().URL.Path) {
				ctx.Response().Writer.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate, proxy-revalidate, max-age=0")
			}
			return next(ctx)
		}
	})

	e.GET("/ping", func(c echo.Context) error {
		return c.String(http.StatusOK, "pong")
	})

	// sovle 304 cache problem by 'If-Modified-Since: Wed, 21 Oct 2015 07:28:00 GMT' from web browser
	e.StaticFS("/", NewCustomFS(wwwPath))

	// SPA fallback: serve index.html for unknown routes so Vue/React routing works
	e.HTTPErrorHandler = func(err error, c echo.Context) {
		if he, ok := err.(*echo.HTTPError); ok && he.Code == http.StatusNotFound {
			if ferr := c.File(filepath.Join(wwwPath, "index.html")); ferr != nil {
				e.DefaultHTTPErrorHandler(err, c)
			}
			return
		}
		e.DefaultHTTPErrorHandler(err, c)
	}

	return e
}
