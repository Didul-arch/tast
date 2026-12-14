package consts

import "time"

// Rate limits. Fixed windows counted in Redis.
const (
	// Per client IP on every route except /healthz. High, because a campus or village network shares one IP.
	RateLimitIPRequests = 600
	RateLimitIPWindow   = time.Minute

	// Per client IP on the Google sign-in routes.
	RateLimitAuthRequests = 20
	RateLimitAuthWindow   = time.Minute

	// Per signed-in user on /api routes.
	RateLimitUserRequests = 300
	RateLimitUserWindow   = time.Minute

	RateLimitKeyPrefix = "rl:"
	RateLimitKeyIP     = "ip:"
	RateLimitKeyAuth   = "auth:"
	RateLimitKeyUser   = "user:"

	RedisConnectTimeout = 5 * time.Second
)

// Rate limit headers.
const (
	HeaderRateLimitLimit     = "X-RateLimit-Limit"
	HeaderRateLimitRemaining = "X-RateLimit-Remaining"
	HeaderRetryAfter         = "Retry-After"
	HeaderForwardedFor       = "X-Forwarded-For"
)
