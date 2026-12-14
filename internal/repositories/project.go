package repositories

import (
	"context"

	"github.com/jackc/pgx/v5"

	"tast/internal/consts"
	"tast/internal/domain"
)

type ProjectRepo struct {
	db *DB
}

func NewProjectRepo(db *DB) *ProjectRepo {
	return &ProjectRepo{db: db}
}

const projectColumns = `p.id, p.parent_id, p.name, p.status, p.description, p.deadline, p.created_at, p.updated_at`

// rootOf is the top-level project that holds memberships and statuses for p.
const rootOf = `coalesce(p.parent_id, p.id)`

func projectFields(p *domain.Project) []any {
	return []any{&p.ID, &p.ParentID, &p.Name, &p.Status, &p.Description, &p.Deadline, &p.CreatedAt, &p.UpdatedAt}
}

func scanProject(row pgx.Row) (domain.Project, error) {
	var p domain.Project
	return p, notFound(row.Scan(projectFields(&p)...))
}

// ListForUser returns every project userID can open: top-level ones they belong to and their sub-projects.
func (r *ProjectRepo) ListForUser(ctx context.Context, userID string) ([]domain.Project, error) {
	rows, err := r.db.conn(ctx).Query(ctx, `
		SELECT `+projectColumns+`,
			(SELECT count(*) FROM memberships WHERE project_id = `+rootOf+`)
		FROM projects p
		JOIN memberships m ON m.project_id = `+rootOf+`
		WHERE m.user_id = $1
		ORDER BY p.created_at`, userID)
	return collect(rows, err, func(row pgx.Row) (domain.Project, error) {
		var p domain.Project
		err := row.Scan(append(projectFields(&p), &p.MemberCount)...)
		return p, err
	})
}

// Children returns a top-level project's sub-projects, oldest first.
func (r *ProjectRepo) Children(ctx context.Context, id string) ([]domain.Project, error) {
	rows, err := r.db.conn(ctx).Query(ctx,
		`SELECT `+projectColumns+` FROM projects p WHERE p.parent_id = $1 ORDER BY p.created_at`, id)
	return collect(rows, err, scanProject)
}

func (r *ProjectRepo) Get(ctx context.Context, id string) (domain.Project, error) {
	return scanProject(r.db.conn(ctx).QueryRow(ctx, `SELECT `+projectColumns+` FROM projects p WHERE p.id = $1`, id))
}

// FindByName returns a project with exactly this name that userID belongs to.
func (r *ProjectRepo) FindByName(ctx context.Context, userID, name string) (domain.Project, error) {
	return scanProject(r.db.conn(ctx).QueryRow(ctx, `
		SELECT `+projectColumns+`
		FROM projects p
		JOIN memberships m ON m.project_id = `+rootOf+`
		WHERE m.user_id = $1 AND p.name = $2
		ORDER BY p.created_at
		LIMIT 1`, userID, name))
}

func (r *ProjectRepo) Create(ctx context.Context, in domain.NewProject) (domain.Project, error) {
	return scanProject(r.db.conn(ctx).QueryRow(ctx, `
		INSERT INTO projects AS p (parent_id, name, description, deadline) VALUES ($1, $2, $3, $4)
		RETURNING `+projectColumns, in.ParentID, in.Name, in.Description, in.Deadline))
}

func (r *ProjectRepo) Update(ctx context.Context, p domain.Project) (domain.Project, error) {
	return scanProject(r.db.conn(ctx).QueryRow(ctx, `
		UPDATE projects AS p SET name = $2, status = $3, description = $4, deadline = $5, updated_at = now()
		WHERE p.id = $1
		RETURNING `+projectColumns, p.ID, p.Name, p.Status, p.Description, p.Deadline))
}

func (r *ProjectRepo) Delete(ctx context.Context, id string) error {
	return mustAffect(r.db.conn(ctx).Exec(ctx, `DELETE FROM projects WHERE id = $1`, id))
}

func (r *ProjectRepo) InviteToken(ctx context.Context, id string) (string, error) {
	var token string
	err := r.db.conn(ctx).QueryRow(ctx, `SELECT invite_token FROM projects WHERE id = $1`, id).Scan(&token)
	return token, notFound(err)
}

func (r *ProjectRepo) ResetInviteToken(ctx context.Context, id string) (string, error) {
	var token string
	err := r.db.conn(ctx).QueryRow(ctx, `
		UPDATE projects SET invite_token = replace(gen_random_uuid()::text, '-', '')
		WHERE id = $1 RETURNING invite_token`, id).Scan(&token)
	return token, notFound(err)
}

func (r *ProjectRepo) InviteInfo(ctx context.Context, token string) (domain.InviteInfo, error) {
	var info domain.InviteInfo
	err := r.db.conn(ctx).QueryRow(ctx, `
		SELECT p.name, u.name
		FROM projects p
		JOIN memberships m ON m.project_id = p.id AND m.role = $2
		JOIN users u ON u.id = m.user_id
		WHERE p.invite_token = $1`, token, consts.RoleOwner).Scan(&info.ProjectName, &info.OwnerName)
	return info, notFound(err)
}

func (r *ProjectRepo) GetByInviteToken(ctx context.Context, token string) (domain.Project, error) {
	return scanProject(r.db.conn(ctx).QueryRow(ctx,
		`SELECT `+projectColumns+` FROM projects p WHERE p.invite_token = $1`, token))
}
