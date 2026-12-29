package middleware

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"smartpass_api/internal/httpx"
)

// RateLimit throttles requests per client IP and route using a fixed window.
// It is an in-process limiter: when the API runs as more than one instance,
// each instance enforces its own budget, so a shared store (e.g. Redis) is
// needed to scale out. A limit <= 0 disables throttling.
func RateLimit(limit int, window time.Duration) gin.HandlerFunc {
	return newRateLimiter(limit, window, time.Now).middleware()
}

type rateLimiter struct {
	limit  int
	window time.Duration
	now    func() time.Time

	mu      sync.Mutex
	clients map[string]rateWindow
}

type rateWindow struct {
	count int
	reset time.Time
}

func newRateLimiter(limit int, window time.Duration, now func() time.Time) *rateLimiter {
	return &rateLimiter{
		limit:   limit,
		window:  window,
		now:     now,
		clients: make(map[string]rateWindow),
	}
}

func (l *rateLimiter) middleware() gin.HandlerFunc {
	if l.limit <= 0 || l.window <= 0 {
		return func(c *gin.Context) { c.Next() }
	}
	return func(c *gin.Context) {
		allowed, retryAfter := l.allow(c.ClientIP() + "|" + c.FullPath())
		if !allowed {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
			httpx.Error(c, http.StatusTooManyRequests, "Terlalu banyak permintaan, coba lagi nanti")
			return
		}
		c.Next()
	}
}

func (l *rateLimiter) allow(key string) (bool, int) {
	now := l.now()

	l.mu.Lock()
	defer l.mu.Unlock()

	l.cleanupLocked(now)

	state, seen := l.clients[key]
	if !seen || !now.Before(state.reset) {
		l.clients[key] = rateWindow{count: 1, reset: now.Add(l.window)}
		return true, 0
	}
	if state.count >= l.limit {
		retryAfter := int(state.reset.Sub(now).Seconds()) + 1
		return false, retryAfter
	}
	state.count++
	l.clients[key] = state
	return true, 0
}

// cleanupLocked keeps the map bounded: expired windows are only swept once
// the map grows past a small threshold, so the amortized cost stays O(1).
func (l *rateLimiter) cleanupLocked(now time.Time) {
	const sweepThreshold = 1024
	if len(l.clients) < sweepThreshold {
		return
	}
	for key, state := range l.clients {
		if !now.Before(state.reset) {
			delete(l.clients, key)
		}
	}
}
