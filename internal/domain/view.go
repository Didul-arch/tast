package domain

import "time"

type TaskRef struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	DueDate    *Date   `json:"due_date"`
	AssigneeID *string `json:"assignee_id"`
}

// DashboardCard is one active project on the dashboard. Every number is calculated.
type DashboardCard struct {
	Project
	TotalTasks        int        `json:"total_tasks"`
	DoneTasks         int        `json:"done_tasks"`
	Percent           int        `json:"percent"`
	NextTask          *TaskRef   `json:"next_task"`
	DaysLeft          *int       `json:"days_left"`
	LastActivityAt    *time.Time `json:"last_activity_at"`
	DaysSinceActivity *int       `json:"days_since_activity"`
	Stalled           bool       `json:"stalled"`
	Members           []Member   `json:"members"`
	SubProjects       int        `json:"sub_projects"`
}

type SearchResult struct {
	Tasks []Task `json:"tasks"`
	Notes []Note `json:"notes"`
}

// ExportProject is one top-level project with its sub-projects; tasks and notes cover all of them.
type ExportProject struct {
	Project
	SubProjects []Project `json:"sub_projects"`
	Statuses    []Status  `json:"statuses"`
	Members     []Member  `json:"members"`
	Tasks       []Task    `json:"tasks"`
	Notes       []Note    `json:"notes"`
}

type Export struct {
	ExportedAt time.Time       `json:"exported_at"`
	User       User            `json:"user"`
	Projects   []ExportProject `json:"projects"`
}

// ImportFile is one Markdown file from an uploaded vault (zip entry or loose file).
type ImportFile struct {
	Path string
	Body []byte
}

type ImportResult struct {
	Notes           int      `json:"notes"`
	ProjectsCreated int      `json:"projects_created"`
	Skipped         []string `json:"skipped"`
}
