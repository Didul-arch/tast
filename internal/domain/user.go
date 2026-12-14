package domain

import "time"

type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Theme     string    `json:"theme"`
	CreatedAt time.Time `json:"created_at"`
}

type UserPatch struct {
	Name  *string `json:"name"`
	Theme *string `json:"theme"`
}

// Profile is what the identity provider tells us about a signed-in person.
type Profile struct {
	Subject string
	Email   string
	Name    string
}
