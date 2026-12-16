package httpapi

import (
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type limiter struct {
	mu            sync.Mutex
	window        time.Time
	counts        map[string]int
	maximum, keys int
}

func newLimiter(maximum, keys int) *limiter { return &limiter{maximum: maximum, keys: keys} }
func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if !now.Before(l.window) {
		l.window = now.Add(time.Minute)
		l.counts = make(map[string]int)
	}
	n := l.counts[key]
	if (n == 0 && len(l.counts) >= l.keys) || n >= l.maximum {
		return false
	}
	l.counts[key] = n + 1
	return true
}
func limited(c *gin.Context) {
	c.Header("Retry-After", "60")
	fail(c, 429, "rate_limited")
}
func rate(l *limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !l.allow(c.ClientIP()) {
			limited(c)
			return
		}
		c.Next()
	}
}
func ratePrincipal(l *limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !l.allow(strconv.FormatInt(current(c).ID, 10)) {
			limited(c)
			return
		}
		c.Next()
	}
}
