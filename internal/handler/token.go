package handler

import (
	"context"
	"log/slog"
	"net/http"

	"tast/internal/consts"
	"tast/internal/domain"
)

type TokenUcase interface {
	TokenVerifier
	List(ctx context.Context, userID string) ([]domain.APIToken, error)
	Create(ctx context.Context, userID, name string) (domain.NewAPIToken, error)
	Delete(ctx context.Context, userID, id string) error
}

// TokenHandler lets a signed-in user make and revoke personal access tokens for MCP.
type TokenHandler struct {
	log   *slog.Logger
	ucase TokenUcase
}

func NewTokenHandler(log *slog.Logger, uc TokenUcase) *TokenHandler {
	return &TokenHandler{log: log, ucase: uc}
}

func (h *TokenHandler) List(w http.ResponseWriter, r *http.Request) {
	tokens, err := h.ucase.List(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, tokens)
}

func (h *TokenHandler) Create(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	t, err := h.ucase.Create(r.Context(), userIDFrom(r.Context()), in.Name)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusCreated, consts.MsgCreated, t)
}

func (h *TokenHandler) Delete(w http.ResponseWriter, r *http.Request) {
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
