package handler

import (
	"context"
	"log/slog"
	"net/http"

	"tast/internal/consts"
	"tast/internal/domain"
	"tast/internal/response"
)

type ProjectUcase interface {
	List(ctx context.Context, userID string) ([]domain.Project, error)
	Create(ctx context.Context, userID string, in domain.NewProject) (domain.Project, error)
	Get(ctx context.Context, userID, id string) (domain.ProjectDetail, error)
	Update(ctx context.Context, userID, id string, patch domain.ProjectPatch) (domain.Project, error)
	Delete(ctx context.Context, userID, id string) error
	Members(ctx context.Context, userID, id string) ([]domain.Member, error)
	RemoveMember(ctx context.Context, userID, id, targetID string) error
	Invite(ctx context.Context, userID, id string) (domain.Invite, error)
	ResetInvite(ctx context.Context, userID, id string) (domain.Invite, error)
	Join(ctx context.Context, userID, token string) (domain.Project, error)
	InviteInfo(ctx context.Context, token string) (domain.InviteInfo, error)
	Activity(ctx context.Context, userID, id string, page, limit int) ([]domain.Activity, int64, error)
	Statuses(ctx context.Context, userID, id string) ([]domain.Status, error)
	SaveStatuses(ctx context.Context, userID, id string, rows []domain.StatusInput) ([]domain.Status, error)
}

type ProjectHandler struct {
	log   *slog.Logger
	ucase ProjectUcase
}

func NewProjectHandler(log *slog.Logger, uc ProjectUcase) *ProjectHandler {
	return &ProjectHandler{log: log, ucase: uc}
}

func (h *ProjectHandler) List(w http.ResponseWriter, r *http.Request) {
	projects, err := h.ucase.List(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, projects)
}

func (h *ProjectHandler) Create(w http.ResponseWriter, r *http.Request) {
	var in domain.NewProject
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	p, err := h.ucase.Create(r.Context(), userIDFrom(r.Context()), in)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusCreated, consts.MsgCreated, p)
}

func (h *ProjectHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	p, err := h.ucase.Get(r.Context(), userIDFrom(r.Context()), id)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, p)
}

func (h *ProjectHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	var patch domain.ProjectPatch
	if err := decodeJSON(w, r, &patch); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	p, err := h.ucase.Update(r.Context(), userIDFrom(r.Context()), id, patch)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, p)
}

func (h *ProjectHandler) Delete(w http.ResponseWriter, r *http.Request) {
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

func (h *ProjectHandler) Members(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	members, err := h.ucase.Members(r.Context(), userIDFrom(r.Context()), id)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, members)
}

func (h *ProjectHandler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	target, err := pathID(r, consts.PathUserID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	if err := h.ucase.RemoveMember(r.Context(), userIDFrom(r.Context()), id, target); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgDeleted, nil)
}

func (h *ProjectHandler) Invite(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	inv, err := h.ucase.Invite(r.Context(), userIDFrom(r.Context()), id)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, inv)
}

func (h *ProjectHandler) ResetInvite(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	inv, err := h.ucase.ResetInvite(r.Context(), userIDFrom(r.Context()), id)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, inv)
}

func (h *ProjectHandler) Join(w http.ResponseWriter, r *http.Request) {
	p, err := h.ucase.Join(r.Context(), userIDFrom(r.Context()), r.PathValue(consts.PathToken))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, p)
}

// InviteInfo is public: the join page shows it before the person signs in.
func (h *ProjectHandler) InviteInfo(w http.ResponseWriter, r *http.Request) {
	info, err := h.ucase.InviteInfo(r.Context(), r.PathValue(consts.PathToken))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, info)
}

func (h *ProjectHandler) Activity(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	page, limit := paging(r)
	items, total, err := h.ucase.Activity(r.Context(), userIDFrom(r.Context()), id, page, limit)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	response.New(http.StatusOK).WithMessage(consts.MsgOK).WithData(items).
		WithMeta(response.NewMetaData(page, limit, total)).Write(w)
}

func (h *ProjectHandler) Statuses(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	list, err := h.ucase.Statuses(r.Context(), userIDFrom(r.Context()), id)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, list)
}

// SaveStatuses takes the whole list, in board order, and returns it as saved.
func (h *ProjectHandler) SaveStatuses(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	var rows []domain.StatusInput
	if err := decodeJSON(w, r, &rows); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	list, err := h.ucase.SaveStatuses(r.Context(), userIDFrom(r.Context()), id, rows)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, list)
}
