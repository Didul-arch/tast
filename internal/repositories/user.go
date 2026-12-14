package repositories

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"tast/internal/domain"
)

type UserRepo struct {
	db *DB
}

func NewUserRepo(db *DB) *UserRepo {
	return &UserRepo{db: db}
}

const userColumns = `id, email, name, theme, created_at`

func scanUser(row pgx.Row) (domain.User, error) {
	var u domain.User
	err := row.Scan(&u.ID, &u.Email, &u.Name, &u.Theme, &u.CreatedAt)
	return u, notFound(err)
}

func (r *UserRepo) Get(ctx context.Context, id string) (domain.User, error) {
	return scanUser(r.db.conn(ctx).QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
}

func (r *UserRepo) FindByGoogleSub(ctx context.Context, sub string) (domain.User, error) {
	return scanUser(r.db.conn(ctx).QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE google_sub = $1`, sub))
}

// UpsertByEmail creates the user, or links an existing account with the same email to this Google identity.
func (r *UserRepo) UpsertByEmail(ctx context.Context, p domain.Profile) (domain.User, error) {
	return scanUser(r.db.conn(ctx).QueryRow(ctx, `
		INSERT INTO users (email, name, google_sub) VALUES ($1, $2, $3)
		ON CONFLICT (email) DO UPDATE SET google_sub = EXCLUDED.google_sub
		RETURNING `+userColumns, p.Email, p.Name, p.Subject))
}

// EnsureByEmail returns the user with this email, creating them if needed (dev sign-in).
func (r *UserRepo) EnsureByEmail(ctx context.Context, email, name string) (domain.User, error) {
	return scanUser(r.db.conn(ctx).QueryRow(ctx, `
		INSERT INTO users (email, name) VALUES ($1, $2)
		ON CONFLICT (email) DO UPDATE SET email = EXCLUDED.email
		RETURNING `+userColumns, email, name))
}

func (r *UserRepo) Update(ctx context.Context, u domain.User) (domain.User, error) {
	return scanUser(r.db.conn(ctx).QueryRow(ctx, `
		UPDATE users SET name = $2, theme = $3 WHERE id = $1
		RETURNING `+userColumns, u.ID, u.Name, u.Theme))
}

type SessionRepo struct {
	db *DB
}

func NewSessionRepo(db *DB) *SessionRepo {
	return &SessionRepo{db: db}
}

func (r *SessionRepo) Create(ctx context.Context, tokenHash []byte, userID string, expiresAt time.Time) error {
	_, err := r.db.conn(ctx).Exec(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, tokenHash, userID, expiresAt)
	return err
}

// ponytail: expired rows are ignored, not deleted; add a periodic DELETE when the table grows.
func (r *SessionRepo) UserID(ctx context.Context, tokenHash []byte) (string, error) {
	var id string
	err := r.db.conn(ctx).QueryRow(ctx,
		`SELECT user_id FROM sessions WHERE token_hash = $1 AND expires_at > now()`, tokenHash).Scan(&id)
	return id, notFound(err)
}

func (r *SessionRepo) Delete(ctx context.Context, tokenHash []byte) error {
	_, err := r.db.conn(ctx).Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}
