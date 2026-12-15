package ucase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"tast/internal/consts"
	"tast/internal/domain"
)

// TokenUcase manages personal access tokens: each lets an AI assistant act as its owner over MCP.
type TokenUcase struct {
	tokens TokenStore
}

func NewTokenUcase(tokens TokenStore) *TokenUcase {
	return &TokenUcase{tokens: tokens}
}

func (u *TokenUcase) List(ctx context.Context, userID string) ([]domain.APIToken, error) {
	return u.tokens.List(ctx, userID)
}

// Create makes a token; its secret is returned this once and only its hash is kept.
func (u *TokenUcase) Create(ctx context.Context, userID, name string) (domain.NewAPIToken, error) {
	name, err := cleanText(name, consts.FieldName, consts.TokenNameMaxLen)
	if err != nil {
		return domain.NewAPIToken{}, err
	}
	n, err := u.tokens.Count(ctx, userID)
	if err != nil {
		return domain.NewAPIToken{}, err
	}
	if n >= consts.MaxAPITokens {
		return domain.NewAPIToken{}, fmt.Errorf("%w: at most %d tokens; delete one first", consts.ErrInvalidInput, consts.MaxAPITokens)
	}
	secret := consts.APITokenPrefix + randomToken()
	t, err := u.tokens.Create(ctx, userID, name, hashToken(secret), time.Now().Add(consts.APITokenTTL))
	return domain.NewAPIToken{APIToken: t, Token: secret}, err
}

func (u *TokenUcase) Delete(ctx context.Context, userID, id string) error {
	return u.tokens.Delete(ctx, userID, id)
}

// Verify returns who a token belongs to and when it expires, or ErrUnauthorized.
func (u *TokenUcase) Verify(ctx context.Context, token string) (string, time.Time, error) {
	userID, exp, err := u.tokens.Use(ctx, hashToken(token))
	if errors.Is(err, consts.ErrNotFound) {
		return "", exp, consts.ErrUnauthorized
	}
	return userID, exp, err
}
