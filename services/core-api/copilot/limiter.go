package copilot

import (
	"sync"
	"time"
)

const maxTrackedLimiterUsers = 4096

type userWindow struct {
	started time.Time
	count   int
}

type perUserLimiter struct {
	mu       sync.Mutex
	limit    int
	windows  map[int]userWindow
	now      func() time.Time
	lastTrim time.Time
}

func newPerUserLimiter(limit int) *perUserLimiter {
	now := time.Now
	return &perUserLimiter{
		limit:    limit,
		windows:  make(map[int]userWindow),
		now:      now,
		lastTrim: now(),
	}
}

func (limiter *perUserLimiter) allow(userID int) bool {
	limiter.mu.Lock()
	defer limiter.mu.Unlock()

	now := limiter.now()
	if _, exists := limiter.windows[userID]; !exists && len(limiter.windows) >= maxTrackedLimiterUsers {
		limiter.trim(now)
		if len(limiter.windows) >= maxTrackedLimiterUsers {
			return false
		}
	}
	window := limiter.windows[userID]
	if window.started.IsZero() || now.Sub(window.started) >= time.Minute || now.Before(window.started) {
		window = userWindow{started: now}
	}
	if window.count >= limiter.limit {
		limiter.trim(now)
		return false
	}
	window.count++
	limiter.windows[userID] = window
	limiter.trim(now)
	return true
}

func (limiter *perUserLimiter) trim(now time.Time) {
	if len(limiter.windows) < 1024 && now.Sub(limiter.lastTrim) < time.Minute {
		return
	}
	for userID, window := range limiter.windows {
		if now.Before(window.started) || now.Sub(window.started) >= time.Minute {
			delete(limiter.windows, userID)
		}
	}
	limiter.lastTrim = now
}
