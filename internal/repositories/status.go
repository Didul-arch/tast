package repositories

import (
	"context"

	"github.com/jackc/pgx/v5"

	"tast/internal/domain"
)

type StatusRepo struct {
	db *DB
}

func NewStatusRepo(db *DB) *StatusRepo {
	return &StatusRepo{db: db}
}

const statusColumns = `s.id, s.project_id, s.name, s.color, s.position, s.is_done`

func scanStatus(row pgx.Row) (domain.Status, error) {
	var s domain.Status
	err := row.Scan(&s.ID, &s.ProjectID, &s.Name, &s.Color, &s.Position, &s.IsDone)
	return s, notFound(err)
}

// List returns the statuses of the project's top-level project, in board order.
func (r *StatusRepo) List(ctx context.Context, projectID string) ([]domain.Status, error) {
	rows, err := r.db.conn(ctx).Query(ctx, `
		SELECT `+statusColumns+` FROM statuses s
		WHERE s.project_id = (SELECT `+rootOf+` FROM projects p WHERE p.id = $1)
		ORDER BY s.position`, projectID)
	return collect(rows, err, scanStatus)
}

func (r *StatusRepo) Get(ctx context.Context, id string) (domain.Status, error) {
	return scanStatus(r.db.conn(ctx).QueryRow(ctx, `SELECT `+statusColumns+` FROM statuses s WHERE s.id = $1`, id))
}

func (r *StatusRepo) Create(ctx context.Context, s domain.Status) (domain.Status, error) {
	return scanStatus(r.db.conn(ctx).QueryRow(ctx, `
		INSERT INTO statuses AS s (project_id, name, color, position, is_done) VALUES ($1, $2, $3, $4, $5)
		RETURNING `+statusColumns, s.ProjectID, s.Name, s.Color, s.Position, s.IsDone))
}

func (r *StatusRepo) Update(ctx context.Context, s domain.Status) error {
	return mustAffect(r.db.conn(ctx).Exec(ctx,
		`UPDATE statuses SET name = $2, color = $3, position = $4, is_done = $5 WHERE id = $1`,
		s.ID, s.Name, s.Color, s.Position, s.IsDone))
}

func (r *StatusRepo) Delete(ctx context.Context, id string) error {
	return mustAffect(r.db.conn(ctx).Exec(ctx, `DELETE FROM statuses WHERE id = $1`, id))
}

// TaskCount says how many tasks still use the status.
func (r *StatusRepo) TaskCount(ctx context.Context, id string) (int, error) {
	var n int
	err := r.db.conn(ctx).QueryRow(ctx, `SELECT count(*) FROM tasks WHERE status_id = $1`, id).Scan(&n)
	return n, err
}
