package domain

import "time"

// Project is top-level when ParentID is nil; a sub-project has a top-level parent (one level only).
type Project struct {
	ID          string    `json:"id"`
	ParentID    *string   `json:"parent_id"`
	Name        string    `json:"name"`
	Status      string    `json:"status"`
	Description *string   `json:"description"`
	Deadline    *Date     `json:"deadline"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	// MemberCount (of the top-level project) is filled on project lists only.
	MemberCount int `json:"member_count,omitempty"`
}

// RootID is the top-level project that holds memberships and statuses.
func (p Project) RootID() string {
	if p.ParentID != nil {
		return *p.ParentID
	}
	return p.ID
}

type NewProject struct {
	Name        string  `json:"name"`
	ParentID    *string `json:"parent_id"`
	Description *string `json:"description"`
	Deadline    *Date   `json:"deadline"`
}

type ProjectPatch struct {
	Name        *string          `json:"name"`
	Status      *string          `json:"status"`
	Description Optional[string] `json:"description"`
	Deadline    Optional[Date]   `json:"deadline"`
}

// Status is one step in a top-level project's workflow; Position is also the board's column order.
type Status struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Position  int    `json:"position"`
	IsDone    bool   `json:"is_done"`
}

// StatusInput is one row of the Statuses window; a blank ID adds a status.
type StatusInput struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Color  string `json:"color"`
	IsDone bool   `json:"is_done"`
}

// ProjectDetail is a project plus the caller's role in it.
type ProjectDetail struct {
	Project
	Role string `json:"role"`
}

type Member struct {
	UserID   string    `json:"user_id"`
	Name     string    `json:"name"`
	Email    string    `json:"email"`
	Role     string    `json:"role"`
	JoinedAt time.Time `json:"joined_at"`
}

type Invite struct {
	Token string `json:"token"`
}

// InviteInfo is what someone holding an invite link may see before joining.
type InviteInfo struct {
	ProjectName string `json:"project_name"`
	OwnerName   string `json:"owner_name"`
}

// Notification is one line in someone's Inbox. ProjectPath is "Parent / Sub" for sub-projects.
type Notification struct {
	ID          int64          `json:"id"`
	Kind        string         `json:"kind"`
	ActorID     *string        `json:"actor_id"`
	ActorName   *string        `json:"actor_name"`
	ProjectID   *string        `json:"project_id"`
	ProjectPath *string        `json:"project_path"`
	TaskID      *string        `json:"task_id"`
	NoteID      *string        `json:"note_id"`
	Detail      map[string]any `json:"detail"`
	Read        bool           `json:"read"`
	CreatedAt   time.Time      `json:"created_at"`
}

// NewNotification is what a use case asks to deliver; UserID is the recipient.
type NewNotification struct {
	UserID    string
	Kind      string
	ActorID   string
	ProjectID string
	TaskID    *string
	NoteID    *string
	Detail    map[string]any
}

type Activity struct {
	ID          int64          `json:"id"`
	ProjectID   string         `json:"project_id"`
	ProjectName string         `json:"project_name"`
	ActorID     *string        `json:"actor_id"`
	ActorName   *string        `json:"actor_name"`
	Action      string         `json:"action"`
	Detail      map[string]any `json:"detail"`
	CreatedAt   time.Time      `json:"created_at"`
}
