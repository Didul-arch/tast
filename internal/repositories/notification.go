package repositories

import (
	"context"

	"github.com/jackc/pgx/v5"

	"tast/internal/domain"
)

type NotificationRepo struct {
	db *DB
}

func NewNotificationRepo(db *DB) *NotificationRepo {
	return &NotificationRepo{db: db}
}

func (r *NotificationRepo) Add(ctx context.Context, n domain.NewNotification) error {
	if n.Detail == nil {
		n.Detail = map[string]any{}
	}
	_, err := r.db.conn(ctx).Exec(ctx, `
		INSERT INTO notifications (user_id, kind, actor_id, project_id, task_id, note_id, detail)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		n.UserID, n.Kind, n.ActorID, n.ProjectID, n.TaskID, n.NoteID, n.Detail)
	return err
}

// List returns the user's newest notifications, unread first.
func (r *NotificationRepo) List(ctx context.Context, userID string, limit int) ([]domain.Notification, error) {
	rows, err := r.db.conn(ctx).Query(ctx, `
		SELECT n.id, n.kind, n.actor_id, u.name, n.project_id,
			CASE WHEN p.id IS NULL THEN NULL ELSE `+projectPath+` END,
			n.task_id, n.note_id, n.detail, n.read_at IS NOT NULL, n.created_at
		FROM notifications n
		LEFT JOIN users u ON u.id = n.actor_id
		LEFT JOIN projects p ON p.id = n.project_id
		LEFT JOIN projects pp ON pp.id = p.parent_id
		WHERE n.user_id = $1
		ORDER BY n.read_at IS NOT NULL, n.created_at DESC, n.id DESC
		LIMIT $2`, userID, limit)
	return collect(rows, err, func(row pgx.Row) (domain.Notification, error) {
		var n domain.Notification
		err := row.Scan(&n.ID, &n.Kind, &n.ActorID, &n.ActorName, &n.ProjectID, &n.ProjectPath,
			&n.TaskID, &n.NoteID, &n.Detail, &n.Read, &n.CreatedAt)
		return n, err
	})
}

func (r *NotificationRepo) Unread(ctx context.Context, userID string) (int, error) {
	var n int
	err := r.db.conn(ctx).QueryRow(ctx,
		`SELECT count(*) FROM notifications WHERE user_id = $1 AND read_at IS NULL`, userID).Scan(&n)
	return n, err
}

// MarkRead marks the given notifications as read, or all of them when ids is empty.
func (r *NotificationRepo) MarkRead(ctx context.Context, userID string, ids []int64) error {
	if ids == nil {
		ids = []int64{} // a nil slice is NULL in SQL, which would match nothing
	}
	_, err := r.db.conn(ctx).Exec(ctx, `
		UPDATE notifications SET read_at = now()
		WHERE user_id = $1 AND read_at IS NULL AND (cardinality($2::bigint[]) = 0 OR id = ANY($2))`,
		userID, ids)
	return err
}
