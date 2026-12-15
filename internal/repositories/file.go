package repositories

import (
	"context"

	"github.com/jackc/pgx/v5"

	"tast/internal/domain"
)

type FileRepo struct {
	db *DB
}

func NewFileRepo(db *DB) *FileRepo {
	return &FileRepo{db: db}
}

const fileColumns = `f.id, f.project_id, f.uploader_id, f.name, f.mime, f.size, f.object_key, f.pinned, f.created_at`

func scanFile(row pgx.Row) (domain.File, error) {
	var f domain.File
	err := row.Scan(&f.ID, &f.ProjectID, &f.UploaderID, &f.Name, &f.Mime, &f.Size, &f.ObjectKey, &f.Pinned, &f.CreatedAt)
	return f, notFound(err)
}

func (r *FileRepo) Create(ctx context.Context, f domain.File) (domain.File, error) {
	return scanFile(r.db.conn(ctx).QueryRow(ctx, `
		INSERT INTO files AS f (project_id, uploader_id, name, mime, size, object_key) VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING `+fileColumns, f.ProjectID, f.UploaderID, f.Name, f.Mime, f.Size, f.ObjectKey))
}

func (r *FileRepo) Get(ctx context.Context, id string) (domain.File, error) {
	return scanFile(r.db.conn(ctx).QueryRow(ctx, `SELECT `+fileColumns+` FROM files f WHERE f.id = $1`, id))
}

func (r *FileRepo) Delete(ctx context.Context, id string) error {
	return mustAffect(r.db.conn(ctx).Exec(ctx, `DELETE FROM files WHERE id = $1`, id))
}

// ListByProject returns the files of a project and its sub-projects, newest first.
func (r *FileRepo) ListByProject(ctx context.Context, projectID string) ([]domain.File, error) {
	rows, err := r.db.conn(ctx).Query(ctx, `SELECT `+fileColumns+` FROM files f WHERE f.`+inTree+` ORDER BY f.pinned DESC, f.created_at DESC`, projectID)
	return collect(rows, err, scanFile)
}

// SetPinned pins or unpins it; the edit time stays as it was.
func (r *FileRepo) SetPinned(ctx context.Context, id string, pinned bool) error {
	return mustAffect(r.db.conn(ctx).Exec(ctx, `UPDATE files SET pinned = $2 WHERE id = $1`, id, pinned))
}
