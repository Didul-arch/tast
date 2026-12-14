package repositories

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"tast/internal/consts"
	"tast/internal/domain"
)

// ViewRepo holds the read-only queries behind Dashboard, Today and Search.
type ViewRepo struct {
	db *DB
}

func NewViewRepo(db *DB) *ViewRepo {
	return &ViewRepo{db: db}
}

// visibleProjects is every project userID ($1) can open: through membership of its top-level project.
const visibleProjects = `(SELECT p.id FROM projects p JOIN memberships m ON m.project_id = ` + rootOf + ` WHERE m.user_id = $1)`

// Dashboard returns the raw counts for each active top-level project, its sub-projects' tasks
// included; ucase computes the rest.
func (r *ViewRepo) Dashboard(ctx context.Context, userID string) ([]domain.DashboardCard, error) {
	rows, err := r.db.conn(ctx).Query(ctx, `
		SELECT `+projectColumns+`,
			c.total, c.done,
			nt.id, nt.title, nt.due_date, nt.assignee_id,
			la.last_at,
			(SELECT count(*) FROM projects WHERE parent_id = p.id)
		FROM projects p
		JOIN memberships m ON m.project_id = p.id AND m.user_id = $1
		CROSS JOIN LATERAL (
			SELECT count(*) AS total, count(*) FILTER (WHERE s.is_done) AS done
			FROM tasks t JOIN statuses s ON s.id = t.status_id
			WHERE t.project_id IN (SELECT id FROM projects WHERE id = p.id OR parent_id = p.id)
		) c
		LEFT JOIN LATERAL (
			SELECT t.id, t.title, t.due_date, t.assignee_id
			FROM tasks t JOIN statuses s ON s.id = t.status_id
			WHERE t.project_id IN (SELECT id FROM projects WHERE id = p.id OR parent_id = p.id) AND NOT s.is_done
			ORDER BY s.position DESC, t.due_date NULLS LAST, t.created_at
			LIMIT 1
		) nt ON true
		LEFT JOIN LATERAL (
			SELECT max(created_at) AS last_at FROM activities
			WHERE project_id IN (SELECT id FROM projects WHERE id = p.id OR parent_id = p.id)
		) la ON true
		WHERE p.status = $2 AND p.parent_id IS NULL
		ORDER BY p.deadline NULLS LAST, p.created_at`,
		userID, consts.ProjectStatusActive)
	return collect(rows, err, func(row pgx.Row) (domain.DashboardCard, error) {
		var (
			c       domain.DashboardCard
			next    domain.TaskRef
			nextID  *string
			nextTtl *string
			lastAt  *time.Time
		)
		err := row.Scan(append(projectFields(&c.Project),
			&c.TotalTasks, &c.DoneTasks,
			&nextID, &nextTtl, &next.DueDate, &next.AssigneeID,
			&lastAt, &c.SubProjects)...)
		if nextID != nil {
			next.ID, next.Title = *nextID, *nextTtl
			c.NextTask = &next
		}
		c.LastActivityAt = lastAt
		return c, err
	})
}

// Today: open tasks flagged for today or due by day, that are the user's
// (assigned to them, or unassigned in a project where they're the only member).
func (r *ViewRepo) Today(ctx context.Context, userID string, day domain.Date) ([]domain.Task, error) {
	rows, err := r.db.conn(ctx).Query(ctx, `
		SELECT `+taskColumns+` FROM tasks t
		JOIN statuses s ON s.id = t.status_id
		JOIN projects p ON p.id = t.project_id
		WHERE NOT s.is_done
		  AND (t.is_today OR t.due_date <= $2)
		  AND t.project_id IN `+visibleProjects+`
		  AND (
			t.assignee_id = $1
			OR (t.assignee_id IS NULL AND (SELECT count(*) FROM memberships WHERE project_id = `+rootOf+`) = 1)
		  )
		ORDER BY t.due_date NULLS LAST, t.created_at`,
		userID, day)
	return collect(rows, err, scanTask)
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func likePattern(q string) string { return "%" + likeEscaper.Replace(q) + "%" }

func (r *ViewRepo) SearchTasks(ctx context.Context, userID, q string, limit int) ([]domain.Task, error) {
	rows, err := r.db.conn(ctx).Query(ctx, `
		SELECT `+taskColumns+` FROM tasks t
		WHERE t.title ILIKE $2 AND t.project_id IN `+visibleProjects+`
		ORDER BY t.updated_at DESC LIMIT $3`, userID, likePattern(q), limit)
	return collect(rows, err, scanTask)
}

// ponytail: ILIKE scan; switch to Postgres full-text or pg_trgm when notes get large.
func (r *ViewRepo) SearchNotes(ctx context.Context, userID, q string, limit int) ([]domain.Note, error) {
	rows, err := r.db.conn(ctx).Query(ctx, `
		SELECT `+noteColumns+` FROM notes n
		WHERE (n.title ILIKE $2 OR n.body ILIKE $2) AND n.project_id IN `+visibleProjects+`
		ORDER BY n.updated_at DESC LIMIT $3`, userID, likePattern(q), limit)
	return collect(rows, err, scanNote)
}
