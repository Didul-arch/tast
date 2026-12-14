// Package ratelimit counts requests per key in Redis.
package ratelimit

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"

	"tast/internal/consts"
	"tast/internal/domain"
)

// incrWindow bumps the counter and starts the window on the first hit, atomically.
// Returns {count, ms until the window resets}.
var incrWindow = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return {n, redis.call('PTTL', KEYS[1])}
`)

type Limiter struct {
	rdb *redis.Client
}

func New(rdb *redis.Client) *Limiter {
	return &Limiter{rdb: rdb}
}

// Allow counts one request for key in a fixed window.
// ponytail: fixed window allows up to 2x limit across a window edge; switch to GCRA (go-redis/redis_rate) if that matters.
func (l *Limiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (domain.RateLimitResult, error) {
	res, err := incrWindow.Run(ctx, l.rdb, []string{consts.RateLimitKeyPrefix + key}, window.Milliseconds()).Int64Slice()
	if err != nil {
		return domain.RateLimitResult{}, err
	}
	count, ttl := int(res[0]), time.Duration(res[1])*time.Millisecond
	return domain.RateLimitResult{
		Allowed:    count <= limit,
		Remaining:  max(limit-count, 0),
		RetryAfter: max(ttl, 0),
	}, nil
}
