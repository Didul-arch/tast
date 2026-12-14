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
	t.status_id, (SELECT is_done FROM statuses WHERE id = t.status_id), t.start_date, t.due_date, t.is_today,
	ARRAY(SELECT blocker_id::text FROM task_blockers WHERE task_id = t.id ORDER BY blocker_id),
	ARRAY(SELECT note_id::text FROM task_notes WHERE task_id = t.id ORDER BY note_id),
	ARRAY(SELECT file_id::text FROM task_files WHERE task_id = t.id ORDER BY file_id),
	t.created_at, t.updated_at`

// taskOrder: board order of the status, then by due date.
const taskOrder = `ORDER BY (SELECT position FROM statuses WHERE id = t.status_id), t.due_date NULLS LAST, t.created_at`

// inTree matches tasks (or notes) in project $1 or one of its sub-projects.
const inTree = `project_id IN (SELECT id FROM projects WHERE id = $1 OR parent_id = $1)`

func scanTask(row pgx.Row) (domain.Task, error) {
	var t domain.Task
	err := row.Scan(&t.ID, &t.ProjectID, &t.CreatedBy, &t.AssigneeID, &t.AssignerID, &t.Title, &t.Description,
		&t.StatusID, &t.Done, &t.StartDate, &t.DueDate, &t.IsToday, &t.BlockedBy, &t.NoteIDs, &t.FileIDs,
		&t.CreatedAt, &t.UpdatedAt)
	return t, notFound(err)
}

func (r *TaskRepo) Create(ctx context.Context, t domain.Task) (domain.Task, error) {
	return scanTask(r.db.conn(ctx).QueryRow(ctx, `
		INSERT INTO tasks AS t (project_id, created_by, assignee_id, assigner_id, title, description, status_id, start_date, due_date, is_today)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING `+taskColumns,
		t.ProjectID, t.CreatedBy, t.AssigneeID, t.AssignerID, t.Title, t.Description, t.StatusID, t.StartDate, t.DueDate, t.IsToday))
}

func (r *TaskRepo) Get(ctx context.Context, id string) (domain.Task, error) {
	return scanTask(r.db.conn(ctx).QueryRow(ctx, `SELECT `+taskColumns+` FROM tasks t WHERE t.id = $1`, id))
}

// Update saves every field; the last save wins.
func (r *TaskRepo) Update(ctx context.Context, t domain.Task) (domain.Task, error) {
	return scanTask(r.db.conn(ctx).QueryRow(ctx, `
		UPDATE tasks AS t SET project_id = $2, assignee_id = $3, assigner_id = $4, title = $5, description = $6,
			status_id = $7, start_date = $8, due_date = $9, is_today = $10, updated_at = now()
		WHERE t.id = $1
		RETURNING `+taskColumns,
		t.ID, t.ProjectID, t.AssigneeID, t.AssignerID, t.Title, t.Description, t.StatusID, t.StartDate, t.DueDate, t.IsToday))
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

// sameRoot matches rows whose project shares a top-level project with project $1.
const sameRoot = `project_id IN (SELECT id FROM projects WHERE coalesce(parent_id, id) =
	(SELECT coalesce(parent_id, id) FROM projects WHERE id = $1))`

// CountInRoot counts how many of ids are rows of table ("tasks", "notes" or "files") in the same
// top-level project as projectID. table is always a constant from the use case, never user input.
func (r *TaskRepo) CountInRoot(ctx context.Context, table, projectID string, ids []string) (int, error) {
	var n int
	err := r.db.conn(ctx).QueryRow(ctx,
		`SELECT count(*) FROM `+pgx.Identifier{table}.Sanitize()+` WHERE id = ANY($2::uuid[]) AND `+sameRoot,
		projectID, ids).Scan(&n)
	return n, err
}

// WouldLoop reports whether taskID waiting on blockers would make a loop: some blocker already
// waits, directly or through other tasks, on taskID.
func (r *TaskRepo) WouldLoop(ctx context.Context, taskID string, blockers []string) (bool, error) {
	var loop bool
	err := r.db.conn(ctx).QueryRow(ctx, `
		WITH RECURSIVE upstream(id) AS (
			SELECT unnest($2::uuid[])
			UNION
			SELECT b.blocker_id FROM task_blockers b JOIN upstream u ON b.task_id = u.id
		)
		SELECT EXISTS (SELECT 1 FROM upstream WHERE id = $1)`, taskID, blockers).Scan(&loop)
	return loop, err
}

// SetLinks replaces a task's blockers, notes and files; a nil list is left as it is.
func (r *TaskRepo) SetLinks(ctx context.Context, taskID string, blockers, notes, files *[]string) error {
	sets := []struct {
		table, col string
		ids        *[]string
	}{{"task_blockers", "blocker_id", blockers}, {"task_notes", "note_id", notes}, {"task_files", "file_id", files}}
	for _, s := range sets {
		if s.ids == nil {
			continue
		}
		t, c := pgx.Identifier{s.table}.Sanitize(), pgx.Identifier{s.col}.Sanitize()
		if _, err := r.db.conn(ctx).Exec(ctx, `DELETE FROM `+t+` WHERE task_id = $1`, taskID); err != nil {
			return err
		}
		if _, err := r.db.conn(ctx).Exec(ctx,
			`INSERT INTO `+t+` (task_id, `+c+`) SELECT $1, unnest($2::uuid[]) ON CONFLICT DO NOTHING`,
			taskID, *s.ids); err != nil {
			return err
		}
	}
	return nil
}

// Waiting returns the tasks that wait on taskID.
func (r *TaskRepo) Waiting(ctx context.Context, taskID string) ([]domain.Task, error) {
	rows, err := r.db.conn(ctx).Query(ctx, `SELECT `+taskColumns+` FROM tasks t
		WHERE t.id IN (SELECT task_id FROM task_blockers WHERE blocker_id = $1)`, taskID)
	return collect(rows, err, scanTask)
}

// Unlink drops every link of taskID: what it waits on, what waits on it, and its documents.
// Used when a task moves to another top-level project, where none of them may follow.
func (r *TaskRepo) Unlink(ctx context.Context, taskID string) error {
	for _, q := range []string{
		`DELETE FROM task_blockers WHERE task_id = $1 OR blocker_id = $1`,
		`DELETE FROM task_notes WHERE task_id = $1`,
		`DELETE FROM task_files WHERE task_id = $1`,
	} {
		if _, err := r.db.conn(ctx).Exec(ctx, q, taskID); err != nil {
			return err
		}
	}
	return nil
}

// OpenBlockers counts the blockers of taskID that are not done yet.
func (r *TaskRepo) OpenBlockers(ctx context.Context, taskID string) (int, error) {
	var n int
	err := r.db.conn(ctx).QueryRow(ctx, `
		SELECT count(*) FROM task_blockers b JOIN tasks t ON t.id = b.blocker_id
		JOIN statuses s ON s.id = t.status_id WHERE b.task_id = $1 AND NOT s.is_done`, taskID).Scan(&n)
	return n, err
}
