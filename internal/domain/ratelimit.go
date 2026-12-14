package domain

import "time"

// RateLimitResult is one rate limiter decision.
type RateLimitResult struct {
	Allowed    bool
	Remaining  int
	RetryAfter time.Duration
}
