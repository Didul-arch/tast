package handler

import (
	"context"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tast/internal/consts"
	"tast/internal/domain"
	"tast/internal/response"
)

type RateLimiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (domain.RateLimitResult, error)
}

type rateRule struct {
	limit  int
	window time.Duration
	key    func(r *http.Request) string // "" skips limiting for this request
}

// rateRules builds the three limits. trustProxy makes the IP come from X-Forwarded-For.
func rateRules(trustProxy bool) (ip, auth, user rateRule) {
	ipOf := func(r *http.Request) string { return clientIP(r, trustProxy) }
	ip = rateRule{consts.RateLimitIPRequests, consts.RateLimitIPWindow,
		func(r *http.Request) string { return consts.RateLimitKeyIP + ipOf(r) }}
	auth = rateRule{consts.RateLimitAuthRequests, consts.RateLimitAuthWindow,
		func(r *http.Request) string { return consts.RateLimitKeyAuth + ipOf(r) }}
	user = rateRule{consts.RateLimitUserRequests, consts.RateLimitUserWindow,
		func(r *http.Request) string { return consts.RateLimitKeyUser + userIDFrom(r.Context()) }}
	return ip, auth, user
}

// rateLimit answers 429 once key has used up its window. If Redis is down it lets the request
// through: sign-in is Google's, so there's no password to brute-force, and staying up matters more.
func rateLimit(log *slog.Logger, rl RateLimiter, rule rateRule, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := rule.key(r)
		if key == "" {
			next.ServeHTTP(w, r)
			return
		}
		res, err := rl.Allow(r.Context(), key, rule.limit, rule.window)
		if err != nil {
			log.WarnContext(r.Context(), "rate limiter unavailable, allowing request", "err", err)
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set(consts.HeaderRateLimitLimit, strconv.Itoa(rule.limit))
		w.Header().Set(consts.HeaderRateLimitRemaining, strconv.Itoa(res.Remaining))
		if !res.Allowed {
			w.Header().Set(consts.HeaderRetryAfter, strconv.Itoa(int(math.Ceil(res.RetryAfter.Seconds()))))
			response.New(http.StatusTooManyRequests).WithMessage(consts.MsgTooManyRequests).Write(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// clientIP is the TCP peer address, or with trustProxy the first X-Forwarded-For hop
// (the web server sets it). Only enable trustProxy when clients can't reach the API directly.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if first, _, _ := strings.Cut(r.Header.Get(consts.HeaderForwardedFor), ","); strings.TrimSpace(first) != "" {
			return strings.TrimSpace(first)
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
