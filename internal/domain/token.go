package domain

import "time"

// APIToken is a personal access token, as listed in Settings. The token itself is never stored.
type APIToken struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
}

// NewAPIToken is a token just made: the only time its secret is shown.
type NewAPIToken struct {
	APIToken
	Token string `json:"token"`
}
