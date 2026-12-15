package repositories

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"tast/internal/consts"
	"tast/internal/domain"
)

type TokenRepo struct {
	db *DB
}

func NewTokenRepo(db *DB) *TokenRepo {
	return &TokenRepo{db: db}
}

const tokenColumns = `id, name, created_at, last_used_at, expires_at`

func scanToken(row pgx.Row) (domain.APIToken, error) {
	var t domain.APIToken
	err := row.Scan(&t.ID, &t.Name, &t.CreatedAt, &t.LastUsedAt, &t.ExpiresAt)
	return t, err
}

func (r *TokenRepo) Create(ctx context.Context, userID, name string, hash []byte, expiresAt time.Time) (domain.APIToken, error) {
	return scanToken(r.db.conn(ctx).QueryRow(ctx, `
		INSERT INTO api_tokens (user_id, name, token_hash, expires_at) VALUES ($1, $2, $3, $4)
		RETURNING `+tokenColumns, userID, name, hash, expiresAt))
}

func (r *TokenRepo) List(ctx context.Context, userID string) ([]domain.APIToken, error) {
	rows, err := r.db.conn(ctx).Query(ctx,
		`SELECT `+tokenColumns+` FROM api_tokens WHERE user_id = $1 ORDER BY created_at DESC`, userID)
	return collect(rows, err, scanToken)
}

func (r *TokenRepo) Count(ctx context.Context, userID string) (int, error) {
	var n int
	err := r.db.conn(ctx).QueryRow(ctx, `SELECT count(*) FROM api_tokens WHERE user_id = $1`, userID).Scan(&n)
	return n, err
}

func (r *TokenRepo) Delete(ctx context.Context, userID, id string) error {
	return mustAffect(r.db.conn(ctx).Exec(ctx, `DELETE FROM api_tokens WHERE id = $1 AND user_id = $2`, id, userID))
}

// Use returns the owner and expiry of a live token and records that it was used.
func (r *TokenRepo) Use(ctx context.Context, hash []byte) (string, time.Time, error) {
	var userID string
	var expiresAt time.Time
	err := r.db.conn(ctx).QueryRow(ctx, `
		UPDATE api_tokens SET last_used_at = now() WHERE token_hash = $1 AND expires_at > now()
		RETURNING user_id, expires_at`, hash).Scan(&userID, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, consts.ErrNotFound
	}
	return userID, expiresAt, err
}
