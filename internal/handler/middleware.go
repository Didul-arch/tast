package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"tast/internal/consts"
)

type ctxKey struct{}

func userIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

type SessionResolver interface {
	UserID(ctx context.Context, token string) (string, error)
}

// requireUser puts the signed-in user's ID in the context or answers 401.
// In dev, an X-User-ID header also works, so the API can be tried without Google.
func requireUser(log *slog.Logger, sessions SessionResolver, devAuth bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		withUser := func(id string) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, id)))
		}
		if devAuth {
			if id := r.Header.Get(consts.HeaderDevUserID); uuidRe.MatchString(id) {
				withUser(id)
				return
			}
		}
		if c, err := r.Cookie(consts.CookieSession); err == nil {
			id, err := sessions.UserID(r.Context(), c.Value)
			if err == nil {
				withUser(id)
				return
			}
			if !errors.Is(err, consts.ErrUnauthorized) {
				writeError(w, r, log, err)
				return
			}
		}
		writeError(w, r, log, consts.ErrUnauthorized)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func logRequests(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.InfoContext(r.Context(), "http",
			"method", r.Method, "path", r.URL.Path, "status", rec.status, "dur", time.Since(start))
	})
}
