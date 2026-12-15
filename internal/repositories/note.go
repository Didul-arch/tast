package repositories

import (
	"context"

	"github.com/jackc/pgx/v5"

	"tast/internal/domain"
)

type NoteRepo struct {
	db *DB
}

func NewNoteRepo(db *DB) *NoteRepo {
	return &NoteRepo{db: db}
}

const noteColumns = `n.id, n.project_id, n.author_id, n.title, n.body, n.pinned, n.created_at, n.updated_at`

func scanNote(row pgx.Row) (domain.Note, error) {
	var n domain.Note
	err := row.Scan(&n.ID, &n.ProjectID, &n.AuthorID, &n.Title, &n.Body, &n.Pinned, &n.CreatedAt, &n.UpdatedAt)
	return n, notFound(err)
}

func (r *NoteRepo) Create(ctx context.Context, n domain.Note) (domain.Note, error) {
	return scanNote(r.db.conn(ctx).QueryRow(ctx, `
		INSERT INTO notes AS n (project_id, author_id, title, body) VALUES ($1, $2, $3, $4)
		RETURNING `+noteColumns, n.ProjectID, n.AuthorID, n.Title, n.Body))
}

func (r *NoteRepo) Get(ctx context.Context, id string) (domain.Note, error) {
	return scanNote(r.db.conn(ctx).QueryRow(ctx, `SELECT `+noteColumns+` FROM notes n WHERE n.id = $1`, id))
}

func (r *NoteRepo) Update(ctx context.Context, n domain.Note) (domain.Note, error) {
	return scanNote(r.db.conn(ctx).QueryRow(ctx, `
		UPDATE notes AS n SET project_id = $2, author_id = $3, title = $4, body = $5, updated_at = now()
		WHERE n.id = $1
		RETURNING `+noteColumns, n.ID, n.ProjectID, n.AuthorID, n.Title, n.Body))
}

func (r *NoteRepo) Delete(ctx context.Context, id string) error {
	return mustAffect(r.db.conn(ctx).Exec(ctx, `DELETE FROM notes WHERE id = $1`, id))
}

// ListByProject returns the notes of a project and its sub-projects.
func (r *NoteRepo) ListByProject(ctx context.Context, projectID string) ([]domain.Note, error) {
	rows, err := r.db.conn(ctx).Query(ctx,
		`SELECT `+noteColumns+` FROM notes n WHERE n.`+inTree+` ORDER BY n.pinned DESC, n.updated_at DESC`, projectID)
	return collect(rows, err, scanNote)
}

// SetPinned pins or unpins it; the edit time stays as it was.
func (r *NoteRepo) SetPinned(ctx context.Context, id string, pinned bool) error {
	return mustAffect(r.db.conn(ctx).Exec(ctx, `UPDATE notes SET pinned = $2 WHERE id = $1`, id, pinned))
}
