package handler

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"tast/internal/domain"
)

type fakeLimiter struct {
	count int
	err   error
}

func (f *fakeLimiter) Allow(_ context.Context, _ string, limit int, _ time.Duration) (domain.RateLimitResult, error) {
	f.count++
	return domain.RateLimitResult{Allowed: f.count <= limit, Remaining: max(limit-f.count, 0), RetryAfter: 1500 * time.Millisecond}, f.err
}

func TestRateLimit(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	rule := rateRule{limit: 2, window: time.Minute, key: func(*http.Request) string { return "k" }}

	h := rateLimit(log, &fakeLimiter{}, rule, okHandler)
	codes := []int{}
	var last *httptest.ResponseRecorder
	for range 3 {
		last = httptest.NewRecorder()
		h.ServeHTTP(last, httptest.NewRequest(http.MethodGet, "/", nil))
		codes = append(codes, last.Code)
	}
	if codes[0] != 200 || codes[1] != 200 || codes[2] != http.StatusTooManyRequests {
		t.Fatalf("codes = %v", codes)
	}
	if last.Header().Get("Retry-After") != "2" || last.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Fatalf("headers = %v", last.Header())
	}

	// Redis down: fail open.
	down := rateLimit(log, &fakeLimiter{count: 99, err: errors.New("down")}, rule, okHandler)
	rec := httptest.NewRecorder()
	down.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("fail-open code = %d", rec.Code)
	}
}

// Building the MCP server infers a JSON schema for every tool and panics on a type it can't
// describe, so this catches that before the server would crash at startup.
func TestMCPToolsRegister(t *testing.T) {
	_ = NewMCPHandler(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil)
}
