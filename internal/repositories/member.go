package repositories

import (
	"context"

	"github.com/jackc/pgx/v5"

	"tast/internal/consts"
	"tast/internal/domain"
)

type MemberRepo struct {
	db *DB
}

func NewMemberRepo(db *DB) *MemberRepo {
	return &MemberRepo{db: db}
}

const memberColumns = `m.project_id, u.id, u.name, u.email, m.role, m.created_at`

type projectMember struct {
	projectID string
	domain.Member
}

func scanProjectMember(row pgx.Row) (projectMember, error) {
	var pm projectMember
	err := row.Scan(&pm.projectID, &pm.UserID, &pm.Name, &pm.Email, &pm.Role, &pm.JoinedAt)
	return pm, err
}

// Role returns userID's role in the project (checked on its top-level project, so sub-projects
// share their parent's members), or ErrNotFound if they aren't a member.
func (r *MemberRepo) Role(ctx context.Context, projectID, userID string) (string, error) {
	var role string
	err := r.db.conn(ctx).QueryRow(ctx, `
		SELECT m.role FROM projects p
		JOIN memberships m ON m.project_id = `+rootOf+`
		WHERE p.id = $1 AND m.user_id = $2`, projectID, userID).Scan(&role)
	return role, notFound(err)
}

// Add returns false when the user was already a member. projectID must be top-level.
func (r *MemberRepo) Add(ctx context.Context, projectID, userID, role string) (bool, error) {
	tag, err := r.db.conn(ctx).Exec(ctx, `
		INSERT INTO memberships (project_id, user_id, role) VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING`, projectID, userID, role)
	return tag.RowsAffected() == 1, err
}

func (r *MemberRepo) Remove(ctx context.Context, projectID, userID string) error {
	return mustAffect(r.db.conn(ctx).Exec(ctx,
		`DELETE FROM memberships WHERE project_id = $1 AND user_id = $2`, projectID, userID))
}

// List returns the members of the project's top-level project.
func (r *MemberRepo) List(ctx context.Context, projectID string) ([]domain.Member, error) {
	var root string
	if err := r.db.conn(ctx).QueryRow(ctx,
		`SELECT `+rootOf+` FROM projects p WHERE p.id = $1`, projectID).Scan(&root); err != nil {
		return nil, notFound(err)
	}
	byProject, err := r.ListForProjects(ctx, []string{root})
	if err != nil {
		return nil, err
	}
	if ms := byProject[root]; ms != nil {
		return ms, nil
	}
	return []domain.Member{}, nil
}

func (r *MemberRepo) ListForProjects(ctx context.Context, projectIDs []string) (map[string][]domain.Member, error) {
	rows, err := r.db.conn(ctx).Query(ctx, `
		SELECT `+memberColumns+`
		FROM memberships m JOIN users u ON u.id = m.user_id
		WHERE m.project_id = ANY($1::uuid[])
		ORDER BY m.role = $2 DESC, m.created_at`, projectIDs, consts.RoleOwner)
	pms, err := collect(rows, err, scanProjectMember)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]domain.Member, len(projectIDs))
	for _, pm := range pms {
		out[pm.projectID] = append(out[pm.projectID], pm.Member)
	}
	return out, nil
}
