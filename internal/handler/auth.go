package handler

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"tast/internal/consts"
	"tast/internal/domain"
)

type AuthUcase interface {
	SessionResolver
	NewState() string
	LoginURL(state string) string
	Login(ctx context.Context, code string) (string, error)
	DevLogin(ctx context.Context, email string) (string, error)
	Logout(ctx context.Context, token string) error
	Me(ctx context.Context, userID string) (domain.User, error)
	UpdateMe(ctx context.Context, userID string, p domain.UserPatch) (domain.User, error)
}

type AuthHandler struct {
	log           *slog.Logger
	ucase         AuthUcase
	secureCookies bool
}

func NewAuthHandler(log *slog.Logger, uc AuthUcase, secureCookies bool) *AuthHandler {
	return &AuthHandler{log: log, ucase: uc, secureCookies: secureCookies}
}

// Login sends the browser to Google. ?next=/path is where to land afterwards (an invite link, say).
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	state := h.ucase.NewState()
	h.setCookie(w, consts.CookieOAuthState, state, consts.CookiePathAuth, consts.OAuthStateTTL)
	if next := r.URL.Query().Get(consts.QueryNext); safeNext(next) {
		h.setCookie(w, consts.CookieOAuthNext, url.QueryEscape(next), consts.CookiePathAuth, consts.OAuthStateTTL)
	}
	http.Redirect(w, r, h.ucase.LoginURL(state), http.StatusFound)
}

func (h *AuthHandler) Callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	c, err := r.Cookie(consts.CookieOAuthState)
	if err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(q.Get(consts.QueryState))) != 1 {
		writeError(w, r, h.log, consts.ErrUnauthorized)
		return
	}
	token, err := h.ucase.Login(r.Context(), q.Get(consts.QueryCode))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	h.setCookie(w, consts.CookieSession, token, consts.CookiePathRoot, consts.SessionTTL)

	next := consts.DefaultRedirect
	if c, err := r.Cookie(consts.CookieOAuthNext); err == nil {
		if v, err := url.QueryUnescape(c.Value); err == nil && safeNext(v) {
			next = v
		}
	}
	h.setCookie(w, consts.CookieOAuthState, "", consts.CookiePathAuth, -1)
	h.setCookie(w, consts.CookieOAuthNext, "", consts.CookiePathAuth, -1)
	http.Redirect(w, r, next, http.StatusFound)
}

// DevLogin signs in by email with no password. Registered only when APP_ENV=dev.
func (h *AuthHandler) DevLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	token, err := h.ucase.DevLogin(r.Context(), in.Email)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	h.setCookie(w, consts.CookieSession, token, consts.CookiePathRoot, consts.SessionTTL)
	ok(w, http.StatusOK, consts.MsgOK, nil)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(consts.CookieSession); err == nil {
		if err := h.ucase.Logout(r.Context(), c.Value); err != nil {
			writeError(w, r, h.log, err)
			return
		}
	}
	h.setCookie(w, consts.CookieSession, "", consts.CookiePathRoot, -1)
	ok(w, http.StatusOK, consts.MsgLoggedOut, nil)
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	u, err := h.ucase.Me(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, u)
}

func (h *AuthHandler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	var p domain.UserPatch
	if err := decodeJSON(w, r, &p); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	u, err := h.ucase.UpdateMe(r.Context(), userIDFrom(r.Context()), p)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ok(w, http.StatusOK, consts.MsgOK, u)
}

// setCookie sets an HttpOnly, SameSite=Lax cookie; a negative ttl deletes it.
func (h *AuthHandler) setCookie(w http.ResponseWriter, name, value, path string, ttl time.Duration) {
	maxAge := int(ttl.Seconds())
	if ttl < 0 {
		maxAge = -1
	}
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: path, MaxAge: maxAge,
		HttpOnly: true, Secure: h.secureCookies, SameSite: http.SameSiteLaxMode,
	})
}

// safeNext allows only same-site paths, so ?next= can't redirect to another site.
func safeNext(next string) bool {
	return strings.HasPrefix(next, "/") && !strings.HasPrefix(next, "//") && !strings.HasPrefix(next, `/\`)
}
