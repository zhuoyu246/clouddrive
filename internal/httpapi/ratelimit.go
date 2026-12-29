// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package httpapi

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type bucket struct {
	tokens  float64
	updated time.Time
}

// The gateway limits requests per client IP per instance.
func newRateLimit() gin.HandlerFunc {
	var mu sync.Mutex
	clients := make(map[string]bucket)
	nextSweep := time.Now().Add(time.Minute)
	return func(c *gin.Context) {
		if c.Request.URL.Path == "/healthz" {
			c.Next()
			return
		}
		now := time.Now()
		ip := c.ClientIP()
		mu.Lock()
		if now.After(nextSweep) {
			for key, b := range clients {
				if now.Sub(b.updated) > 5*time.Minute {
					delete(clients, key)
				}
			}
			nextSweep = now.Add(time.Minute)
		}
		b, ok := clients[ip]
		if !ok {
			if len(clients) >= 100000 {
				mu.Unlock()
				fail(c, http.StatusServiceUnavailable, "rate limiter capacity reached")
				c.Abort()
				return
			}
			b = bucket{tokens: 40, updated: now}
		}
		b.tokens += now.Sub(b.updated).Seconds() * 20
		if b.tokens > 40 {
			b.tokens = 40
		}
		b.updated = now
		allowed := b.tokens >= 1
		if allowed {
			b.tokens--
		}
		clients[ip] = b
		mu.Unlock()
		if !allowed {
			c.Header("Retry-After", "1")
			fail(c, http.StatusTooManyRequests, "rate limit exceeded")
			c.Abort()
			return
		}
		c.Next()
	}
}
