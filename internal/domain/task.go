package domain

import "time"

// Task always sits in a project (pointer only so "missing" can be told apart in input).
// AssignerID is whoever last set the assignee; Done mirrors its status's "counts as done".
type Task struct {
	ID          string    `json:"id"`
	ProjectID   *string   `json:"project_id"`
	CreatedBy   string    `json:"created_by"`
	AssigneeID  *string   `json:"assignee_id"`
	AssignerID  *string   `json:"assigner_id"`
	Title       string    `json:"title"`
	Description *string   `json:"description"`
	StatusID    string    `json:"status_id"`
	Done        bool      `json:"done"`
	DueDate     *Date     `json:"due_date"`
	IsToday     bool      `json:"is_today"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type NewTask struct {
	Title       string  `json:"title"`
	Description *string `json:"description"`
	ProjectID   *string `json:"project_id"`
	AssigneeID  *string `json:"assignee_id"`
	StatusID    string  `json:"status_id"`
	DueDate     *Date   `json:"due_date"`
	IsToday     bool    `json:"is_today"`
}

// TaskPatch: Done is a shortcut for the checkbox; it picks the first done (or not-done) status.
type TaskPatch struct {
	Title       *string          `json:"title"`
	Description Optional[string] `json:"description"`
	StatusID    *string          `json:"status_id"`
	Done        *bool            `json:"done"`
	DueDate     Optional[Date]   `json:"due_date"`
	IsToday     *bool            `json:"is_today"`
	AssigneeID  Optional[string] `json:"assignee_id"`
	ProjectID   Optional[string] `json:"project_id"`
}

// Note always sits in a project. BodyHTML is the sanitized render.
type Note struct {
	ID        string    `json:"id"`
	ProjectID *string   `json:"project_id"`
	AuthorID  string    `json:"author_id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	BodyHTML  string    `json:"body_html,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type NewNote struct {
	Title     string  `json:"title"`
	Body      string  `json:"body"`
	ProjectID *string `json:"project_id"`
}

type NotePatch struct {
	Title     *string          `json:"title"`
	Body      *string          `json:"body"`
	ProjectID Optional[string] `json:"project_id"`
}
