package middleware

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
)

var processStart = time.Now()

// RegisterHealthRoutes adds GET /health and GET /ready to e.
//
//   - /health always returns 200 {status:"ok"} — used by load balancers and
//     watchdogs to confirm the process is alive.
//   - /ready runs the provided readiness checks and returns 200 only when ALL
//     pass.  Pass nil to skip all checks (always ready).
//
// Both endpoints are unauthenticated and excluded from metrics instrumentation
// to avoid polluting latency distributions.
func RegisterHealthRoutes(e *echo.Echo, checks ...ReadinessCheck) {
	e.GET("/health", func(c echo.Context) error {
		return c.JSON(http.StatusOK, echo.Map{
			"status": "ok",
			"uptime": time.Since(processStart).Truncate(time.Second).String(),
		})
	})

	e.GET("/ready", func(c echo.Context) error {
		failures := map[string]string{}
		for _, check := range checks {
			if err := check.Check(); err != nil {
				failures[check.Name()] = err.Error()
			}
		}
		if len(failures) > 0 {
			return c.JSON(http.StatusServiceUnavailable, echo.Map{
				"status":   "not ready",
				"failures": failures,
			})
		}
		return c.JSON(http.StatusOK, echo.Map{"status": "ready"})
	})
}

// ReadinessCheck is implemented by any component that can report whether it
// is ready to serve traffic.
type ReadinessCheck interface {
	Name() string
	Check() error
}

// ReadinessFn wraps a plain function as a ReadinessCheck.
type ReadinessFn struct {
	name string
	fn   func() error
}

// NewReadinessCheck creates a ReadinessFn with the given name and probe.
func NewReadinessCheck(name string, fn func() error) ReadinessCheck {
	return &ReadinessFn{name: name, fn: fn}
}

func (r *ReadinessFn) Name() string  { return r.name }
func (r *ReadinessFn) Check() error  { return r.fn() }
