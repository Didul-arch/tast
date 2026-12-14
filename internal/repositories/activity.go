package repositories

import (
	"context"

	"github.com/jackc/pgx/v5"

	"tast/internal/domain"
)

type ActivityRepo struct {
	db *DB
}

func NewActivityRepo(db *DB) *ActivityRepo {
	return &ActivityRepo{db: db}
}

func (r *ActivityRepo) Add(ctx context.Context, projectID, actorID, action string, detail map[string]any) error {
	if detail == nil {
		detail = map[string]any{}
	}
	_, err := r.db.conn(ctx).Exec(ctx,
		`INSERT INTO activities (project_id, actor_id, action, detail) VALUES ($1, $2, $3, $4)`,
		projectID, actorID, action, detail)
	return err
}

func (r *ActivityRepo) List(ctx context.Context, projectID string, limit, offset int) ([]domain.Activity, int64, error) {
	var total int64
	if err := r.db.conn(ctx).QueryRow(ctx,
		`SELECT count(*) FROM activities WHERE `+inTree, projectID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.conn(ctx).Query(ctx, `
		SELECT `+activityColumns+`
		FROM activities a
		JOIN projects p ON p.id = a.project_id
		LEFT JOIN projects pp ON pp.id = p.parent_id
		LEFT JOIN users u ON u.id = a.actor_id
		WHERE a.`+inTree+`
		ORDER BY a.created_at DESC, a.id DESC
		LIMIT $2 OFFSET $3`, projectID, limit, offset)
	items, err := collect(rows, err, scanActivity)
	return items, total, err
}

// Recent returns the newest lines across every project userID belongs to.
func (r *ActivityRepo) Recent(ctx context.Context, userID string, limit int) ([]domain.Activity, error) {
	rows, err := r.db.conn(ctx).Query(ctx, `
		SELECT `+activityColumns+`
		FROM activities a
		JOIN projects p ON p.id = a.project_id
		JOIN memberships m ON m.project_id = `+rootOf+` AND m.user_id = $1
		LEFT JOIN projects pp ON pp.id = p.parent_id
		LEFT JOIN users u ON u.id = a.actor_id
		ORDER BY a.created_at DESC, a.id DESC
		LIMIT $2`, userID, limit)
	return collect(rows, err, scanActivity)
}

// projectPath is "Parent / Sub" for a sub-project, else the project's name (needs p and pp joined).
const projectPath = `coalesce(pp.name || ' / ', '') || p.name`

const activityColumns = `a.id, a.project_id, ` + projectPath + `, a.actor_id, u.name, a.action, a.detail, a.created_at`

func scanActivity(row pgx.Row) (domain.Activity, error) {
	var a domain.Activity
	err := row.Scan(&a.ID, &a.ProjectID, &a.ProjectName, &a.ActorID, &a.ActorName, &a.Action, &a.Detail, &a.CreatedAt)
	return a, err
}
