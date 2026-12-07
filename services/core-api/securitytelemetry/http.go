package securitytelemetry

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v4"
)

type requestBucket struct {
	started  time.Time
	requests int
}

type requestLimiter struct {
	mu      sync.Mutex
	limit   int
	buckets map[string]requestBucket
}

func newRequestLimiter(limit int) *requestLimiter {
	return &requestLimiter{limit: limit, buckets: make(map[string]requestBucket)}
}

func (l *requestLimiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if key == "" {
		key = "anonymous"
	}
	bucket := l.buckets[key]
	if bucket.started.IsZero() || now.Sub(bucket.started) >= time.Minute {
		bucket = requestBucket{started: now}
	}
	if bucket.requests >= l.limit {
		l.buckets[key] = bucket
		return false
	}
	bucket.requests++
	l.buckets[key] = bucket
	if len(l.buckets) > 10_000 {
		cutoff := now.Add(-2 * time.Minute)
		for bucketKey, candidate := range l.buckets {
			if candidate.started.Before(cutoff) {
				delete(l.buckets, bucketKey)
			}
		}
	}
	return true
}

// AttackMapHandler exposes the versioned, authenticated-by-parent-router,
// read-only attack map query. Callers must mount it inside the existing JWT
// protected /v1 group.
func (s *Service) AttackMapHandler(ctx echo.Context) error {
	identity := strings.TrimSpace(ctx.Request().Header.Get("user_id"))
	if identity == "" {
		identity = "ip:" + ctx.RealIP()
	} else {
		identity = "user:" + identity
	}
	if !s.queryLimiter.allow(identity, time.Now().UTC()) {
		ctx.Response().Header().Set("Retry-After", "60")
		return ctx.JSON(http.StatusTooManyRequests, map[string]any{
			"error": map[string]string{"code": "rate_limited", "message": "Security telemetry query limit exceeded."},
		})
	}
	query, err := parseQuery(ctx)
	if err != nil {
		return ctx.JSON(http.StatusBadRequest, map[string]any{
			"error": map[string]string{"code": "invalid_query", "message": err.Error()},
		})
	}
	data, err := s.Query(ctx.Request().Context(), query)
	if err != nil {
		return ctx.JSON(http.StatusServiceUnavailable, map[string]any{
			"error": map[string]string{"code": "telemetry_unavailable", "message": "Security telemetry could not be queried."},
		})
	}
	ctx.Response().Header().Set("Cache-Control", "private, no-store")
	ctx.Response().Header().Set("X-Content-Type-Options", "nosniff")
	return ctx.JSON(http.StatusOK, AttackMapEnvelope{Data: data})
}

func parseQuery(ctx echo.Context) (Query, error) {
	query := Query{
		Window: strings.TrimSpace(ctx.QueryParam("window")), Severity: strings.TrimSpace(ctx.QueryParam("severity")),
		Sensor: strings.TrimSpace(ctx.QueryParam("sensor")), Limit: 250,
	}
	if query.Window == "" {
		query.Window = "24h"
	}
	if _, ok := windowDuration(query.Window); !ok {
		return Query{}, &queryError{"window must be one of 1h, 6h, 24h or 7d"}
	}
	if query.Severity == "" {
		query.Severity = "all"
	}
	if query.Severity != "all" && !validSeverity(query.Severity) {
		return Query{}, &queryError{"severity must be one of all, critical, high, medium or low"}
	}
	if query.Sensor == "" {
		query.Sensor = "all"
	}
	if query.Sensor != "all" && query.Sensor != SensorSuricata && query.Sensor != SensorFail2Ban {
		return Query{}, &queryError{"sensor must be one of all, suricata or fail2ban"}
	}
	if limitValue := strings.TrimSpace(ctx.QueryParam("limit")); limitValue != "" {
		limit, err := strconv.Atoi(limitValue)
		if err != nil || limit < 1 || limit > 500 {
			return Query{}, &queryError{"limit must be an integer from 1 to 500"}
		}
		query.Limit = limit
	}
	return query, nil
}

type queryError struct{ message string }

func (e *queryError) Error() string { return e.message }
