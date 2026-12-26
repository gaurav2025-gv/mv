package middleware

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type bucket struct {
	tokens   float64
	lastTime time.Time
}

type RateLimiter struct {
	mu         sync.Mutex
	buckets    map[string]*bucket
	rate       float64 // tokens added per second
	burst      float64 // max bucket capacity
	staleAfter time.Duration
}

func NewRateLimiter(ratePerSec float64,burst int) *RateLimiter {
	rl:= &RateLimiter{
    	buckets:    make(map[string]*bucket),
		rate:       ratePerSec,
		burst:      float64(burst),
		staleAfter: 10 * time.Minute,
	}
	go rl.cleanupLoop()
	return rl
	
}

func (rl *RateLimiter) Allow(key string)(allowed bool,retryAfterSec int) {
	now:=time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()
    
	b,exists :=rl.buckets[key]
	if !exists {
		rl.buckets[key] = &bucket{
			tokens:   rl.burst - 1,
			lastTime: now,
		}
	}
	elapsed := now.Sub(b.lastTime).Seconds()
	b.tokens += elapsed * rl.rate
	if b.tokens > rl.burst {
		b.tokens = rl.burst
	}
	b.lastTime = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	needed := (1 - b.tokens) / rl.rate
	sec := int(needed) + 1
	return false, sec
}

func(rl *RateLimiter) cleanupLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		cutoff := time.Now().Add(-rl.staleAfter)
		rl.mu.Lock()
		for k, b := range rl.buckets {
			if b.lastTime.Before(cutoff) {
				delete(rl.buckets, k)
			}
		}
		rl.mu.Unlock()
	}
}

func RateLimit(rl *RateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := "ip:" + c.ClientIP()
		if uid := c.GetInt64("user_id"); uid > 0 {
			key = "user:" + strconv.FormatInt(uid, 10)
		}

		if ok, retryAfter := rl.Allow(key); !ok {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "rate limit exceeded",
			})
			return
		}
		c.Next()
	}
}