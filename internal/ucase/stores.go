package ucase

import (
	"context"
	"io"
	"time"

	"tast/internal/domain"
)

// The interfaces below are what the use cases need; repositories and providers satisfy them.

type TxRunner interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type UserStore interface {
	Get(ctx context.Context, id string) (domain.User, error)
	FindByGoogleSub(ctx context.Context, sub string) (domain.User, error)
	UpsertByEmail(ctx context.Context, p domain.Profile) (domain.User, error)
	EnsureByEmail(ctx context.Context, email, name string) (domain.User, error)
	Update(ctx context.Context, u domain.User) (domain.User, error)
}

type SessionStore interface {
	Create(ctx context.Context, tokenHash []byte, userID string, expiresAt time.Time) error
	UserID(ctx context.Context, tokenHash []byte) (string, error)
	Delete(ctx context.Context, tokenHash []byte) error
}

type ProjectStore interface {
	ListForUser(ctx context.Context, userID string) ([]domain.Project, error)
	Get(ctx context.Context, id string) (domain.Project, error)
	Children(ctx context.Context, id string) ([]domain.Project, error)
	FindByName(ctx context.Context, userID, name string) (domain.Project, error)
	Create(ctx context.Context, in domain.NewProject) (domain.Project, error)
	Update(ctx context.Context, p domain.Project) (domain.Project, error)
	Delete(ctx context.Context, id string) error
	InviteToken(ctx context.Context, id string) (string, error)
	ResetInviteToken(ctx context.Context, id string) (string, error)
	GetByInviteToken(ctx context.Context, token string) (domain.Project, error)
	InviteInfo(ctx context.Context, token string) (domain.InviteInfo, error)
}

type MemberStore interface {
	Role(ctx context.Context, projectID, userID string) (string, error)
	Add(ctx context.Context, projectID, userID, role string) (bool, error)
	Remove(ctx context.Context, projectID, userID string) error
	List(ctx context.Context, projectID string) ([]domain.Member, error)
	ListForProjects(ctx context.Context, projectIDs []string) (map[string][]domain.Member, error)
}

type TaskStore interface {
	Create(ctx context.Context, t domain.Task) (domain.Task, error)
	Get(ctx context.Context, id string) (domain.Task, error)
	Update(ctx context.Context, t domain.Task) (domain.Task, error)
	Delete(ctx context.Context, id string) error
	ListByProject(ctx context.Context, projectID string) ([]domain.Task, error)
	UnassignInProject(ctx context.Context, projectID, userID string) error
	CountInRoot(ctx context.Context, table, projectID string, ids []string) (int, error)
	WouldLoop(ctx context.Context, taskID string, blockers []string) (bool, error)
	SetLinks(ctx context.Context, taskID string, blockers, notes, files *[]string) error
	Unlink(ctx context.Context, taskID string) error
	Waiting(ctx context.Context, taskID string) ([]domain.Task, error)
	OpenBlockers(ctx context.Context, taskID string) (int, error)
}

type NoteStore interface {
	Create(ctx context.Context, n domain.Note) (domain.Note, error)
	Get(ctx context.Context, id string) (domain.Note, error)
	Update(ctx context.Context, n domain.Note) (domain.Note, error)
	Delete(ctx context.Context, id string) error
	ListByProject(ctx context.Context, projectID string) ([]domain.Note, error)
	SetPinned(ctx context.Context, id string, pinned bool) error
}

type FileStore interface {
	Create(ctx context.Context, f domain.File) (domain.File, error)
	Get(ctx context.Context, id string) (domain.File, error)
	Delete(ctx context.Context, id string) error
	ListByProject(ctx context.Context, projectID string) ([]domain.File, error)
	SetPinned(ctx context.Context, id string, pinned bool) error
}

// ObjectStore keeps files' bytes (providers/storage).
type ObjectStore interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, mime string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

type StatusStore interface {
	List(ctx context.Context, projectID string) ([]domain.Status, error)
	Get(ctx context.Context, id string) (domain.Status, error)
	Create(ctx context.Context, s domain.Status) (domain.Status, error)
	Update(ctx context.Context, s domain.Status) error
	Delete(ctx context.Context, id string) error
	TaskCount(ctx context.Context, id string) (int, error)
}

type NotificationStore interface {
	Add(ctx context.Context, n domain.NewNotification) error
	List(ctx context.Context, userID string, limit int) ([]domain.Notification, error)
	Unread(ctx context.Context, userID string) (int, error)
	MarkRead(ctx context.Context, userID string, ids []int64) error
}

type ActivityStore interface {
	Add(ctx context.Context, projectID, actorID, action string, detail map[string]any) error
	List(ctx context.Context, projectID string, limit, offset int) ([]domain.Activity, int64, error)
	Recent(ctx context.Context, userID string, limit int) ([]domain.Activity, error)
}

type ViewStore interface {
	Dashboard(ctx context.Context, userID string) ([]domain.DashboardCard, error)
	Today(ctx context.Context, userID string, day domain.Date) ([]domain.Task, error)
	SearchTasks(ctx context.Context, userID, q string, limit int) ([]domain.Task, error)
	SearchNotes(ctx context.Context, userID, q string, limit int) ([]domain.Note, error)
}

type IdentityProvider interface {
	AuthCodeURL(state string) string
	Exchange(ctx context.Context, code string) (domain.Profile, error)
}

type MarkdownRenderer interface {
	Render(src string) (string, error)
}

type TokenStore interface {
	Create(ctx context.Context, userID, name string, hash []byte, expiresAt time.Time) (domain.APIToken, error)
	List(ctx context.Context, userID string) ([]domain.APIToken, error)
	Count(ctx context.Context, userID string) (int, error)
	Delete(ctx context.Context, userID, id string) error
	Use(ctx context.Context, hash []byte) (string, time.Time, error)
}
