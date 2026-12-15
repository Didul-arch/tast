package ucase

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path"
	"strings"

	"tast/internal/consts"
	"tast/internal/domain"
)

// FileUcase handles uploaded PDFs and images. Bytes go to object storage; the API serves them to
// project members only (PRD: never from a public link).
type FileUcase struct {
	tx       TxRunner
	files    FileStore
	members  MemberStore
	activity ActivityStore
	objects  ObjectStore
	log      *slog.Logger
}

func NewFileUcase(tx TxRunner, files FileStore, members MemberStore, activity ActivityStore, objects ObjectStore, log *slog.Logger) *FileUcase {
	return &FileUcase{tx: tx, files: files, members: members, activity: activity, objects: objects, log: log}
}

// allowedMime maps what the bytes sniff as to the file extension kept on the object key.
var allowedMime = map[string]string{
	"application/pdf": ".pdf",
	"image/png":       ".png",
	"image/jpeg":      ".jpg",
	"image/webp":      ".webp",
}

func (u *FileUcase) ListByProject(ctx context.Context, userID, projectID string) ([]domain.File, error) {
	if _, err := requireRole(ctx, u.members, projectID, userID); err != nil {
		return nil, err
	}
	return u.files.ListByProject(ctx, projectID)
}

// Upload stores data as a file of projectID. The type comes from the bytes, not the name or the
// browser, so a renamed file can't slip through as something else.
func (u *FileUcase) Upload(ctx context.Context, userID, projectID, name string, data []byte) (domain.File, error) {
	if _, err := requireRole(ctx, u.members, projectID, userID); err != nil {
		return domain.File{}, err
	}
	name, err := cleanText(path.Base(strings.ReplaceAll(name, `\`, "/")), consts.FieldName, consts.FileNameMaxLen)
	if err != nil || name == "." || name == "/" {
		return domain.File{}, fmt.Errorf("%w: the file needs a name", consts.ErrInvalidInput)
	}
	if len(data) == 0 || len(data) > consts.FileMaxBytes {
		return domain.File{}, fmt.Errorf("%w: files must be 1 byte to %d MB", consts.ErrInvalidInput, consts.FileMaxBytes>>20)
	}
	mime := http.DetectContentType(data)
	ext, ok := allowedMime[mime]
	if !ok {
		return domain.File{}, fmt.Errorf("%w: only PDF, PNG, JPG and WebP files can be uploaded", consts.ErrInvalidInput)
	}
	key, err := objectKey(projectID, ext)
	if err != nil {
		return domain.File{}, err
	}
	if err := u.objects.Put(ctx, key, bytes.NewReader(data), int64(len(data)), mime); err != nil {
		return domain.File{}, fmt.Errorf("store file: %w", err)
	}
	f := domain.File{ProjectID: projectID, UploaderID: &userID, Name: name, Mime: mime, Size: int64(len(data)), ObjectKey: key}
	err = u.tx.WithinTx(ctx, func(ctx context.Context) error {
		if f, err = u.files.Create(ctx, f); err != nil {
			return err
		}
		return record(ctx, u.activity, &f.ProjectID, userID, consts.ActivityFileUploaded,
			map[string]any{consts.DetailFileID: f.ID, consts.DetailName: f.Name})
	})
	if err != nil {
		u.removeObject(ctx, key) // the row didn't land, so the bytes would be orphaned
	}
	return f, err
}

// Open returns a file and its bytes for a member of its project. The caller closes the reader.
func (u *FileUcase) Open(ctx context.Context, userID, id string) (domain.File, io.ReadCloser, error) {
	f, err := u.files.Get(ctx, id)
	if err != nil {
		return f, nil, err
	}
	if _, err := requireRole(ctx, u.members, f.ProjectID, userID); err != nil {
		return f, nil, err
	}
	rc, err := u.objects.Get(ctx, f.ObjectKey)
	return f, rc, err
}

func (u *FileUcase) Delete(ctx context.Context, userID, id string) error {
	f, err := u.files.Get(ctx, id)
	if err != nil {
		return err
	}
	if _, err := requireRole(ctx, u.members, f.ProjectID, userID); err != nil {
		return err
	}
	err = u.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := u.files.Delete(ctx, id); err != nil {
			return err
		}
		return record(ctx, u.activity, &f.ProjectID, userID, consts.ActivityFileDeleted,
			map[string]any{consts.DetailFileID: f.ID, consts.DetailName: f.Name})
	})
	if err == nil {
		u.removeObject(ctx, f.ObjectKey)
	}
	return err
}

// RemoveObjects deletes the bytes of files whose rows are already gone (a deleted project).
func (u *FileUcase) RemoveObjects(ctx context.Context, files []domain.File) {
	for _, f := range files {
		u.removeObject(ctx, f.ObjectKey)
	}
}

// removeObject is best effort: the row is the source of truth, a leftover object is only wasted space.
func (u *FileUcase) removeObject(ctx context.Context, key string) {
	if err := u.objects.Delete(context.WithoutCancel(ctx), key); err != nil {
		u.log.Warn("delete stored file", "key", key, "err", err)
	}
}

// objectKey is "<project>/<random>.<ext>": unguessable, and grouped per project for cleanup by hand.
func objectKey(projectID, ext string) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return projectID + "/" + hex.EncodeToString(b) + ext, nil
}

// Pin keeps the file at the top of its project's documents (or lets it go back in line).
func (u *FileUcase) Pin(ctx context.Context, userID, id string, pinned bool) error {
	f, err := u.files.Get(ctx, id)
	if err != nil {
		return err
	}
	if _, err := requireRole(ctx, u.members, f.ProjectID, userID); err != nil {
		return err
	}
	return u.files.SetPinned(ctx, id, pinned)
}
