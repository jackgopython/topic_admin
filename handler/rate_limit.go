package handler

import (
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"topic_admin/model"
)

// rateLimitSweepThreshold 条目数超过该值时顺带清理过期窗口，防止 map 无限增长
const rateLimitSweepThreshold = 10000

// RateLimiter 基于固定时间窗口的内存限流器（单实例部署适用）
type RateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	entries map[string]*rateWindow
	now     func() time.Time
}

// rateWindow 单个 key 在当前窗口内的计数
type rateWindow struct {
	start time.Time
	count int
}

// NewRateLimiter 创建限流器：每个 key 在 window 内最多放行 limit 次
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		limit:   limit,
		window:  window,
		entries: make(map[string]*rateWindow),
		now:     time.Now,
	}
}

// Allow 判断 key 是否放行；拒绝时返回距窗口重置的剩余时长
func (l *RateLimiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	if len(l.entries) > rateLimitSweepThreshold {
		for k, e := range l.entries {
			if now.Sub(e.start) >= l.window {
				delete(l.entries, k)
			}
		}
	}

	e, ok := l.entries[key]
	if !ok || now.Sub(e.start) >= l.window {
		l.entries[key] = &rateWindow{start: now, count: 1}
		return true, 0
	}
	if e.count >= l.limit {
		return false, l.window - now.Sub(e.start)
	}
	e.count++
	return true, 0
}

// RateLimitMiddleware 按客户端 IP 限流，超限返回 429
func RateLimitMiddleware(l *RateLimiter, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		allowed, retryAfter := l.Allow(clientIP(r))
		if !allowed {
			// 向上取整到秒，至少 1 秒
			seconds := int(retryAfter.Seconds()) + 1
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			respondJSON(w, http.StatusTooManyRequests, model.APIResponse{
				Success: false, Message: "请求过于频繁，请稍后再试",
			})
			return
		}
		next(w, r)
	}
}

// clientIP 取连接对端 IP
// 注：刻意不读取 X-Forwarded-For，该头可被客户端任意伪造从而绕过限流（有意为之）。
// 若部署在反向代理之后，应在代理层限流，或改为只信任代理追加的最后一跳
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
