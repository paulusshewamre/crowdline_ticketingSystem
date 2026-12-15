package middleware

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"crowdline/backend/internal/dto"
)

type tokenBucket struct {
	tokens     float64
	lastRefill time.Time
}

// RateLimiter implements a per-client-IP token-bucket rate limiter (§9.4, §16).
type RateLimiter struct {
	mu          sync.Mutex
	buckets     map[string]*tokenBucket
	capacity    float64
	refillRate  float64 // tokens per second
	staleWindow time.Duration
	ops         uint64
	now         func() time.Time
}

// NewRateLimiter constructs a token-bucket rate limiter allowing maxRequests per window.
func NewRateLimiter(maxRequests int, window time.Duration) *RateLimiter {
	if maxRequests <= 0 {
		maxRequests = 10
	}
	if window <= 0 {
		window = time.Minute
	}
	return &RateLimiter{
		buckets:     make(map[string]*tokenBucket),
		capacity:    float64(maxRequests),
		refillRate:  float64(maxRequests) / window.Seconds(),
		staleWindow: window * 2,
		now:         time.Now,
	}
}

// Middleware enforces the token-bucket limit keyed by c.ClientIP().
func (rl *RateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.ClientIP()
		if key == "" {
			key = "unknown"
		}

		allowed, retryAfter := rl.allow(key)
		if !allowed {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, dto.ErrorResponse{
				Error: dto.ErrorBody{
					Code:    "RATE_LIMIT_EXCEEDED",
					Message: "Too many requests; please try again later",
				},
				RequestID: c.GetString("request_id"),
			})
			return
		}

		c.Next()
	}
}

func (rl *RateLimiter) allow(key string) (bool, int) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	current := rl.now()
	rl.ops++
	if rl.ops%512 == 0 {
		for k, b := range rl.buckets {
			if current.Sub(b.lastRefill) > rl.staleWindow {
				delete(rl.buckets, k)
			}
		}
	}

	b, exists := rl.buckets[key]
	if !exists {
		rl.buckets[key] = &tokenBucket{
			tokens:     rl.capacity - 1.0,
			lastRefill: current,
		}
		return true, 0
	}

	elapsed := current.Sub(b.lastRefill).Seconds()
	if elapsed > 0 {
		b.tokens = math.Min(rl.capacity, b.tokens+elapsed*rl.refillRate)
		b.lastRefill = current
	}

	if b.tokens >= 1.0 {
		b.tokens -= 1.0
		return true, 0
	}

	needed := 1.0 - b.tokens
	retryAfter := int(math.Ceil(needed / rl.refillRate))
	if retryAfter < 1 {
		retryAfter = 1
	}
	return false, retryAfter
}
