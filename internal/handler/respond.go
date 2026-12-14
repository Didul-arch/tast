package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"tast/internal/consts"
	"tast/internal/domain"
	"tast/internal/response"
)

var uuidRe = regexp.MustCompile(consts.UUIDPattern)

func ok(w http.ResponseWriter, code int, msg string, data any) {
	response.New(code).WithMessage(msg).WithData(data).Write(w)
}

// writeError maps errors to responses; anything unknown is logged and hidden.
func writeError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	switch {
	case errors.Is(err, consts.ErrInvalidInput):
		response.New(http.StatusBadRequest).WithMessage(consts.MsgInvalidInput).WithErrors(err.Error()).Write(w)
	case errors.Is(err, consts.ErrUnauthorized):
		response.New(http.StatusUnauthorized).WithMessage(consts.MsgUnauthorized).Write(w)
	case errors.Is(err, consts.ErrForbidden):
		response.New(http.StatusForbidden).WithMessage(consts.MsgForbidden).Write(w)
	case errors.Is(err, consts.ErrNotFound):
		response.New(http.StatusNotFound).WithMessage(consts.MsgNotFound).Write(w)
	default:
		log.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		response.New(http.StatusInternalServerError).WithMessage(consts.MsgInternalError).Write(w)
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, consts.MaxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errors.Join(consts.ErrInvalidInput, err)
	}
	return nil
}

// pathID reads a UUID path parameter.
func pathID(r *http.Request, name string) (string, error) {
	v := r.PathValue(name)
	if !uuidRe.MatchString(v) {
		return "", fmt.Errorf("%w: %s must be a UUID", consts.ErrInvalidInput, name)
	}
	return v, nil
}

// paging reads ?page= and ?limit=, falling back to defaults and capping the limit.
func paging(r *http.Request) (page, limit int) {
	page, limit = consts.DefaultPage, consts.DefaultPageLimit
	if v, err := strconv.Atoi(r.URL.Query().Get(consts.QueryPage)); err == nil && v > 0 {
		page = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get(consts.QueryLimit)); err == nil && v > 0 {
		limit = min(v, consts.MaxPageLimit)
	}
	return page, limit
}

// requestDay is the caller's calendar day from ?date=YYYY-MM-DD, else today in UTC.
// The client sends it because only the client knows the user's time zone.
func requestDay(r *http.Request) (domain.Date, error) {
	if v := r.URL.Query().Get(consts.QueryDate); v != "" {
		return domain.ParseDate(v)
	}
	return domain.DateOf(time.Now().UTC()), nil
}
