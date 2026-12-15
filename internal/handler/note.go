package handler

import (
	"context"
	"log/slog"
	"net/http"

	"tast/internal/consts"
	"tast/internal/domain"
)

type NoteUcase interface {
	ListByProject(ctx context.Context, userID, projectID string) ([]domain.Note, error)
	Create(ctx context.Context, userID string, in domain.NewNote) (domain.Note, error)
	Get(ctx context.Context, userID, id string) (domain.Note, error)
	Update(ctx context.Context, userID, id string, patch domain.NotePatch) (domain.Note, error)
	Delete(ctx context.Context, userID, id string) error
	Preview(src string) (string, error)
}

type NoteHandler struct {
	log   *slog.Logger
	ucase NoteUcase
}

func NewNoteHandler(log *slog.Logger, uc NoteUcase) *NoteHandler {
	return &NoteHandler{log: log, ucase: uc}
}

func (h *NoteHandler) ListByProject(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	notes, err := h.ucase.ListByProject(r.Context(), userIDFrom(r.Context()), id)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, notes)
}

func (h *NoteHandler) Create(w http.ResponseWriter, r *http.Request) {
	var in domain.NewNote
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	n, err := h.ucase.Create(r.Context(), userIDFrom(r.Context()), in)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusCreated, consts.MsgCreated, n)
}

func (h *NoteHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	n, err := h.ucase.Get(r.Context(), userIDFrom(r.Context()), id)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, n)
}

func (h *NoteHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	var patch domain.NotePatch
	if err := decodeJSON(w, r, &patch); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	n, err := h.ucase.Update(r.Context(), userIDFrom(r.Context()), id, patch)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, n)
}

func (h *NoteHandler) Delete(w http.ResponseWriter, r *http.Request) {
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

// Preview renders Markdown to sanitized HTML: body {"text"}, answers {"html"}.
func (h *NoteHandler) Preview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	html, err := h.ucase.Preview(in.Text)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, map[string]string{"html": html})
}
