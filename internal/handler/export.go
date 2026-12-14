package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"tast/internal/consts"
	"tast/internal/domain"
)

type ExportUcase interface {
	JSON(ctx context.Context, userID string, now time.Time) (domain.Export, error)
	Vault(ctx context.Context, userID string) ([]byte, error)
	ImportVault(ctx context.Context, userID string, uploads []domain.ImportFile, target string) (domain.ImportResult, error)
}

type ExportHandler struct {
	log   *slog.Logger
	ucase ExportUcase
}

func NewExportHandler(log *slog.Logger, uc ExportUcase) *ExportHandler {
	return &ExportHandler{log: log, ucase: uc}
}

// JSON downloads everything as a file, so it is the raw export, not wrapped in the response envelope.
func (h *ExportHandler) JSON(w http.ResponseWriter, r *http.Request) {
	export, err := h.ucase.JSON(r.Context(), userIDFrom(r.Context()), time.Now().UTC())
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	attachment(w, consts.ContentTypeJSON, consts.JSONExportFilename)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(export)
}

func (h *ExportHandler) Vault(w http.ResponseWriter, r *http.Request) {
	zipped, err := h.ucase.Vault(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	attachment(w, consts.ContentTypeZip, consts.VaultExportFilename)
	_, _ = w.Write(zipped)
}

// ImportVault takes a multipart upload: one zipped vault, or every file of a vault folder,
// in "file" fields (filenames keep their folder paths), plus "target" (new, inbox or a project ID).
func (h *ExportHandler) ImportVault(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, consts.VaultMaxUploadBytes)
	if err := r.ParseMultipartForm(consts.VaultMaxUploadBytes); err != nil {
		writeError(w, r, h.log, errors.Join(consts.ErrInvalidInput, err))
		return
	}
	defer r.MultipartForm.RemoveAll()

	headers := r.MultipartForm.File[consts.FormFile]
	if len(headers) == 0 {
		writeError(w, r, h.log, fmt.Errorf("%w: no files uploaded", consts.ErrInvalidInput))
		return
	}
	paths := r.MultipartForm.Value[consts.FormPath]
	uploads := make([]domain.ImportFile, 0, len(headers))
	for i, fh := range headers {
		f, err := fh.Open()
		if err != nil {
			writeError(w, r, h.log, errors.Join(consts.ErrInvalidInput, err))
			return
		}
		body, err := io.ReadAll(f)
		_ = f.Close()
		if err != nil {
			writeError(w, r, h.log, errors.Join(consts.ErrInvalidInput, err))
			return
		}
		name := fh.Filename
		if len(paths) == len(headers) && paths[i] != "" {
			name = paths[i]
		}
		uploads = append(uploads, domain.ImportFile{Path: name, Body: body})
	}

	target := r.FormValue(consts.FormTarget)
	if target != "" && target != consts.ImportTargetNew && !uuidRe.MatchString(target) {
		writeError(w, r, h.log, fmt.Errorf("%w: %s must be new or a project ID", consts.ErrInvalidInput, consts.FormTarget))
		return
	}
	res, err := h.ucase.ImportVault(r.Context(), userIDFrom(r.Context()), uploads, target)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusCreated, consts.MsgImported, res)
}

func attachment(w http.ResponseWriter, contentType, filename string) {
	w.Header().Set(consts.HeaderContentType, contentType)
	w.Header().Set(consts.HeaderContentDisposition, mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
}
