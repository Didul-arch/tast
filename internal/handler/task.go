package handler

import (
	"context"
	"log/slog"
	"net/http"

	"tast/internal/consts"
	"tast/internal/domain"
)

type TaskUcase interface {
	ListByProject(ctx context.Context, userID, projectID string) ([]domain.Task, error)
	Create(ctx context.Context, userID string, in domain.NewTask) (domain.Task, error)
	Get(ctx context.Context, userID, id string) (domain.Task, error)
	Update(ctx context.Context, userID, id string, patch domain.TaskPatch) (domain.Task, error)
	Delete(ctx context.Context, userID, id string) error
}

type TaskHandler struct {
	log   *slog.Logger
	ucase TaskUcase
}

func NewTaskHandler(log *slog.Logger, uc TaskUcase) *TaskHandler {
	return &TaskHandler{log: log, ucase: uc}
}

func (h *TaskHandler) ListByProject(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	tasks, err := h.ucase.ListByProject(r.Context(), userIDFrom(r.Context()), id)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, tasks)
}

func (h *TaskHandler) Create(w http.ResponseWriter, r *http.Request) {
	var in domain.NewTask
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	t, err := h.ucase.Create(r.Context(), userIDFrom(r.Context()), in)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusCreated, consts.MsgCreated, t)
}

func (h *TaskHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	t, err := h.ucase.Get(r.Context(), userIDFrom(r.Context()), id)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, t)
}

func (h *TaskHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	var patch domain.TaskPatch
	if err := decodeJSON(w, r, &patch); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	t, err := h.ucase.Update(r.Context(), userIDFrom(r.Context()), id, patch)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, t)
}

func (h *TaskHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	if err := h.ucase.Delete(r.Context(), userIDFrom(r.Context()), id); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgDeleted, nil)
}
