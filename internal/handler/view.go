package handler

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"tast/internal/consts"
	"tast/internal/domain"
)

type ViewUcase interface {
	Dashboard(ctx context.Context, userID string, today domain.Date, now time.Time) ([]domain.DashboardCard, error)
	Today(ctx context.Context, userID string, today domain.Date) ([]domain.Task, error)
	Notifications(ctx context.Context, userID string) ([]domain.Notification, error)
	UnreadCount(ctx context.Context, userID string) (int, error)
	MarkRead(ctx context.Context, userID string, ids []int64) error
	Search(ctx context.Context, userID, q string) (domain.SearchResult, error)
	RecentActivity(ctx context.Context, userID string) ([]domain.Activity, error)
}

type ViewHandler struct {
	log   *slog.Logger
	ucase ViewUcase
}

func NewViewHandler(log *slog.Logger, uc ViewUcase) *ViewHandler {
	return &ViewHandler{log: log, ucase: uc}
}

func (h *ViewHandler) Dashboard(w http.ResponseWriter, r *http.Request) {
	day, err := requestDay(r)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	cards, err := h.ucase.Dashboard(r.Context(), userIDFrom(r.Context()), day, time.Now())
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, cards)
}

func (h *ViewHandler) Today(w http.ResponseWriter, r *http.Request) {
	day, err := requestDay(r)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	tasks, err := h.ucase.Today(r.Context(), userIDFrom(r.Context()), day)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, tasks)
}

// Notifications is the Inbox: what changed for the user, unread first.
func (h *ViewHandler) Notifications(w http.ResponseWriter, r *http.Request) {
	items, err := h.ucase.Notifications(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, items)
}

func (h *ViewHandler) UnreadCount(w http.ResponseWriter, r *http.Request) {
	n, err := h.ucase.UnreadCount(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, map[string]int{"unread": n})
}

// MarkRead takes {"ids": [...]}; no ids marks everything read.
func (h *ViewHandler) MarkRead(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	if err := h.ucase.MarkRead(r.Context(), userIDFrom(r.Context()), in.IDs); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, nil)
}

func (h *ViewHandler) RecentActivity(w http.ResponseWriter, r *http.Request) {
	items, err := h.ucase.RecentActivity(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, items)
}

func (h *ViewHandler) Search(w http.ResponseWriter, r *http.Request) {
	res, err := h.ucase.Search(r.Context(), userIDFrom(r.Context()), r.URL.Query().Get(consts.QueryQ))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, res)
}
