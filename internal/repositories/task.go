package repositories

import (
	"context"

	"github.com/jackc/pgx/v5"

	"tast/internal/domain"
)

type TaskRepo struct {
	db *DB
}

func NewTaskRepo(db *DB) *TaskRepo {
	return &TaskRepo{db: db}
}

const taskColumns = `t.id, t.project_id, t.created_by, t.assignee_id, t.assigner_id, t.title, t.description,
	t.status_id, (SELECT is_done FROM statuses WHERE id = t.status_id), t.due_date, t.is_today, t.created_at, t.updated_at`

// taskOrder: board order of the status, then by due date.
const taskOrder = `ORDER BY (SELECT position FROM statuses WHERE id = t.status_id), t.due_date NULLS LAST, t.created_at`

// inTree matches tasks (or notes) in project $1 or one of its sub-projects.
const inTree = `project_id IN (SELECT id FROM projects WHERE id = $1 OR parent_id = $1)`

func scanTask(row pgx.Row) (domain.Task, error) {
	var t domain.Task
	err := row.Scan(&t.ID, &t.ProjectID, &t.CreatedBy, &t.AssigneeID, &t.AssignerID, &t.Title, &t.Description,
		&t.StatusID, &t.Done, &t.DueDate, &t.IsToday, &t.CreatedAt, &t.UpdatedAt)
	return t, notFound(err)
}

func (r *TaskRepo) Create(ctx context.Context, t domain.Task) (domain.Task, error) {
	return scanTask(r.db.conn(ctx).QueryRow(ctx, `
		INSERT INTO tasks AS t (project_id, created_by, assignee_id, assigner_id, title, description, status_id, due_date, is_today)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING `+taskColumns,
		t.ProjectID, t.CreatedBy, t.AssigneeID, t.AssignerID, t.Title, t.Description, t.StatusID, t.DueDate, t.IsToday))
}

func (r *TaskRepo) Get(ctx context.Context, id string) (domain.Task, error) {
	return scanTask(r.db.conn(ctx).QueryRow(ctx, `SELECT `+taskColumns+` FROM tasks t WHERE t.id = $1`, id))
}

// Update saves every field; the last save wins.
func (r *TaskRepo) Update(ctx context.Context, t domain.Task) (domain.Task, error) {
	return scanTask(r.db.conn(ctx).QueryRow(ctx, `
		UPDATE tasks AS t SET project_id = $2, assignee_id = $3, assigner_id = $4, title = $5, description = $6,
			status_id = $7, due_date = $8, is_today = $9, updated_at = now()
		WHERE t.id = $1
		RETURNING `+taskColumns,
		t.ID, t.ProjectID, t.AssigneeID, t.AssignerID, t.Title, t.Description, t.StatusID, t.DueDate, t.IsToday))
}

func (r *TaskRepo) Delete(ctx context.Context, id string) error {
	return mustAffect(r.db.conn(ctx).Exec(ctx, `DELETE FROM tasks WHERE id = $1`, id))
}

// ListByProject returns the tasks of a project and its sub-projects.
func (r *TaskRepo) ListByProject(ctx context.Context, projectID string) ([]domain.Task, error) {
	rows, err := r.db.conn(ctx).Query(ctx, `SELECT `+taskColumns+` FROM tasks t WHERE t.`+inTree+` `+taskOrder, projectID)
	return collect(rows, err, scanTask)
}

// UnassignInProject clears userID's assignments in a top-level project and its sub-projects.
func (r *TaskRepo) UnassignInProject(ctx context.Context, projectID, userID string) error {
	_, err := r.db.conn(ctx).Exec(ctx,
		`UPDATE tasks SET assignee_id = NULL, assigner_id = NULL, updated_at = now() WHERE `+inTree+` AND assignee_id = $2`,
		projectID, userID)
	return err
}
