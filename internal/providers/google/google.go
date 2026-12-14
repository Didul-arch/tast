// Package google signs people in with Google OAuth (D5).
package google

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"golang.org/x/oauth2"
	googleoauth "golang.org/x/oauth2/google"

	"tast/internal/consts"
	"tast/internal/domain"
)

type Provider struct {
	cfg    *oauth2.Config
	client *http.Client
}

func New(clientID, clientSecret, redirectURL string) *Provider {
	return &Provider{
		cfg: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Endpoint:     googleoauth.Endpoint,
			Scopes:       []string{consts.ScopeOpenID, consts.ScopeEmail, consts.ScopeProfile},
		},
		client: &http.Client{Timeout: consts.HTTPClientTimeout},
	}
}

func (p *Provider) AuthCodeURL(state string) string {
	return p.cfg.AuthCodeURL(state)
}

// Exchange trades the callback code for the person's verified Google profile.
func (p *Provider) Exchange(ctx context.Context, code string) (domain.Profile, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, p.client)
	tok, err := p.cfg.Exchange(ctx, code)
	if err != nil {
		return domain.Profile{}, fmt.Errorf("%w: code exchange failed", consts.ErrUnauthorized)
	}
	resp, err := p.cfg.Client(ctx, tok).Get(consts.GoogleUserInfoURL)
	if err != nil {
		return domain.Profile{}, fmt.Errorf("userinfo: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return domain.Profile{}, fmt.Errorf("userinfo: status %d", resp.StatusCode)
	}

	var info struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return domain.Profile{}, fmt.Errorf("userinfo decode: %w", err)
	}
	if info.Sub == "" || info.Email == "" || !info.EmailVerified {
		return domain.Profile{}, errors.Join(consts.ErrUnauthorized, errors.New("google account has no verified email"))
	}
	name := info.Name
	if name == "" {
		name, _, _ = strings.Cut(info.Email, "@")
	}
	return domain.Profile{Subject: info.Sub, Email: strings.ToLower(info.Email), Name: name}, nil
}
