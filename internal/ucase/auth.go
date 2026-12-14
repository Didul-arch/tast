package ucase

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"tast/internal/consts"
	"tast/internal/domain"
)

type AuthUcase struct {
	users    UserStore
	sessions SessionStore
	idp      IdentityProvider // nil when sign-in isn't configured (dev only)
}

func NewAuthUcase(users UserStore, sessions SessionStore, idp IdentityProvider) *AuthUcase {
	return &AuthUcase{users: users, sessions: sessions, idp: idp}
}

func (u *AuthUcase) SignInEnabled() bool { return u.idp != nil }

// NewState returns a random value for the OAuth state cookie.
func (u *AuthUcase) NewState() string { return randomToken() }

func (u *AuthUcase) LoginURL(state string) string { return u.idp.AuthCodeURL(state) }

// Login finishes sign-in and returns a new session token.
func (u *AuthUcase) Login(ctx context.Context, code string) (string, error) {
	profile, err := u.idp.Exchange(ctx, code)
	if err != nil {
		return "", err
	}
	user, err := u.users.FindByGoogleSub(ctx, profile.Subject)
	if errors.Is(err, consts.ErrNotFound) {
		user, err = u.users.UpsertByEmail(ctx, profile)
	}
	if err != nil {
		return "", err
	}
	return u.startSession(ctx, user.ID)
}

// DevLogin signs in by email alone, creating the account if needed. Only wired up when APP_ENV=dev.
func (u *AuthUcase) DevLogin(ctx context.Context, email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	name, _, ok := strings.Cut(email, "@")
	if !ok || name == "" || len(email) > consts.EmailMaxLen {
		return "", fmt.Errorf("%w: a valid email is required", consts.ErrInvalidInput)
	}
	user, err := u.users.EnsureByEmail(ctx, email, name)
	if err != nil {
		return "", err
	}
	return u.startSession(ctx, user.ID)
}

func (u *AuthUcase) startSession(ctx context.Context, userID string) (string, error) {
	token := randomToken()
	if err := u.sessions.Create(ctx, hashToken(token), userID, time.Now().Add(consts.SessionTTL)); err != nil {
		return "", err
	}
	return token, nil
}

func (u *AuthUcase) UserID(ctx context.Context, token string) (string, error) {
	id, err := u.sessions.UserID(ctx, hashToken(token))
	if errors.Is(err, consts.ErrNotFound) {
		return "", consts.ErrUnauthorized
	}
	return id, err
}

func (u *AuthUcase) Logout(ctx context.Context, token string) error {
	return u.sessions.Delete(ctx, hashToken(token))
}

func (u *AuthUcase) Me(ctx context.Context, userID string) (domain.User, error) {
	return u.users.Get(ctx, userID)
}

func (u *AuthUcase) UpdateMe(ctx context.Context, userID string, p domain.UserPatch) (domain.User, error) {
	user, err := u.users.Get(ctx, userID)
	if err != nil {
		return user, err
	}
	if p.Name != nil {
		if user.Name, err = cleanText(*p.Name, consts.FieldName, consts.UserNameMaxLen); err != nil {
			return user, err
		}
	}
	if p.Theme != nil {
		if err := oneOf(*p.Theme, consts.FieldTheme, consts.ThemeSystem, consts.ThemeLight, consts.ThemeDark); err != nil {
			return user, err
		}
		user.Theme = *p.Theme
	}
	return u.users.Update(ctx, user)
}

func randomToken() string {
	b := make([]byte, consts.SessionTokenBytes)
	_, _ = rand.Read(b) // crypto/rand.Read never fails on supported platforms
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
