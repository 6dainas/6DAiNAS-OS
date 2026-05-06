// Package middleware provides shared Echo middleware for all 6DAiNAS-OS services.
package middleware

import (
	"crypto/rand"
	"encoding/hex"

	"github.com/labstack/echo/v4"
)

// RequestID returns Echo middleware that ensures every request carries a
// unique X-Request-ID header.  If the inbound request already supplies one,
// it is propagated unchanged; otherwise a new 16-byte random hex ID is
// generated.  The ID is echoed back in the response header so callers can
// correlate logs end-to-end.
func RequestID() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			id := c.Request().Header.Get("X-Request-ID")
			if id == "" {
				b := make([]byte, 16)
				_, _ = rand.Read(b)
				id = hex.EncodeToString(b)
				c.Request().Header.Set("X-Request-ID", id)
			}
			c.Response().Header().Set("X-Request-ID", id)
			return next(c)
		}
	}
}
