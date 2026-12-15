package handler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"tast/internal/consts"
	"tast/internal/domain"
)

type FileUcase interface {
	ListByProject(ctx context.Context, userID, projectID string) ([]domain.File, error)
	Upload(ctx context.Context, userID, projectID, name string, data []byte) (domain.File, error)
	Open(ctx context.Context, userID, id string) (domain.File, io.ReadCloser, error)
	Delete(ctx context.Context, userID, id string) error
	Pin(ctx context.Context, userID, id string, pinned bool) error
}

type FileHandler struct {
	log   *slog.Logger
	ucase FileUcase
}

func NewFileHandler(log *slog.Logger, uc FileUcase) *FileHandler {
	return &FileHandler{log: log, ucase: uc}
}

func (h *FileHandler) ListByProject(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	files, err := h.ucase.ListByProject(r.Context(), userIDFrom(r.Context()), id)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, files)
}

// Upload takes one multipart "file" field. It streams the part instead of parsing the whole form,
// so nothing is written to a temp folder, and gives slow connections more time than other requests.
func (h *FileHandler) Upload(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(consts.FileTransferTime))
	r.Body = http.MaxBytesReader(w, r.Body, consts.FileMaxBytes+consts.MaxBodyBytes)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, r, h.log, errors.Join(consts.ErrInvalidInput, err))
		return
	}
	for {
		part, err := mr.NextPart()
		if err != nil {
			writeError(w, r, h.log, fmt.Errorf("%w: no file uploaded", consts.ErrInvalidInput))
			return
		}
		if part.FormName() != consts.FormFile {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(part, consts.FileMaxBytes+1)) // +1 tells "too big" from "exactly the cap"
		if err != nil {
			writeError(w, r, h.log, errors.Join(consts.ErrInvalidInput, err))
			return
		}
		f, err := h.ucase.Upload(r.Context(), userIDFrom(r.Context()), id, part.FileName(), data)
		if err != nil {
			writeError(w, r, h.log, err)
			return
		}
		ok(w, http.StatusCreated, consts.MsgCreated, f)
		return
	}
}

// Download streams the bytes, shown in the browser (PDF viewer, image) unless ?download=1.
func (h *FileHandler) Download(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, consts.PathID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	f, rc, err := h.ucase.Open(r.Context(), userIDFrom(r.Context()), id)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	defer rc.Close()
	disposition := "inline"
	if r.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}
	hdr := w.Header()
	hdr.Set(consts.HeaderContentType, f.Mime) // one of the allowed types, checked on upload
	hdr.Set(consts.HeaderContentLength, strconv.FormatInt(f.Size, 10))
	hdr.Set(consts.HeaderContentDisposition, mime.FormatMediaType(disposition, map[string]string{"filename": f.Name}))
	hdr.Set(consts.HeaderNoSniff, "nosniff")
	hdr.Set(consts.HeaderCacheControl, "private, max-age=300")
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(consts.FileTransferTime))
	if _, err := io.Copy(w, rc); err != nil {
		h.log.Warn("send file", "file", f.ID, "err", err)
	}
}

func (h *FileHandler) Delete(w http.ResponseWriter, r *http.Request) {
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

func (h *FileHandler) Pin(w http.ResponseWriter, r *http.Request) {
	pinHandler(h.log, h.ucase.Pin)(w, r)
}
