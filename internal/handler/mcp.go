package handler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tast/internal/consts"
	"tast/internal/domain"
)

// MCP: lets an AI assistant (Claude Code, Claude Desktop) read and plan a user's projects.
// A personal access token from Settings says who it acts as; every tool goes through the same
// use cases as the web app, so access rules, activity and notifications are unchanged.
// Answers are kept short to save the model's tokens: writes return ids, titles and dates, and
// the tasks that moved on their own; descriptions come only from get_task.

type TokenVerifier interface {
	Verify(ctx context.Context, token string) (string, time.Time, error)
}

const mcpInstructions = `Tast is a progress tracker for small groups: projects (with one level of sub-projects),
tasks with custom statuses, start dates, deadlines and an order (a task can wait for other tasks),
and Markdown notes. You act as the user who made the access token, with the same access as them.

Start with list_projects, then get_project for ids of tasks, statuses and members. get_project
leaves out descriptions; read one with get_task. Filter big projects (status, assignee, dates).
Dates are YYYY-MM-DD. Statuses are given by name. Assignees by name, email or user id.
To plan work, prefer create_steps: each step waits for the one before and starts after it.
For many similar changes use update_tasks (one call) instead of update_task over and over.
When a task runs late, the tasks waiting for it move later on their own; nothing moves earlier.
Write tools answer with "shifted": the other tasks that moved, with their new dates.
Changes are recorded under the user's name and teammates are notified as usual, so only make
changes the user asked for. delete_task cannot be undone: ask the user before deleting.`

// MCPHandler serves MCP over streamable HTTP. Stateless: each request stands alone.
type MCPHandler struct {
	verify auth.TokenVerifier
	server http.Handler
}

func NewMCPHandler(log *slog.Logger, tokens TokenVerifier, projects ProjectUcase, tasks TaskUcase, notes NoteUcase, files FileUcase, views ViewUcase) *MCPHandler {
	s := mcp.NewServer(&mcp.Implementation{Name: "tast", Title: "Tast", Version: "1.0.0"},
		&mcp.ServerOptions{Instructions: mcpInstructions})
	t := &mcpTools{log: log, projects: projects, tasks: tasks, notes: notes, files: files, views: views}
	t.register(s)

	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, Logger: log})
	verify := func(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		userID, exp, err := tokens.Verify(ctx, token)
		if errors.Is(err, consts.ErrUnauthorized) {
			return nil, auth.ErrInvalidToken
		}
		if err != nil {
			return nil, err
		}
		return &auth.TokenInfo{UserID: userID, Expiration: exp}, nil
	}
	return &MCPHandler{verify: verify, server: h}
}

// Handler checks the bearer token, then runs perUser (the per-user rate limit) with the
// token's owner where the rest of the API keeps the user ID, then MCP.
func (m *MCPHandler) Handler(perUser func(http.Handler) http.Handler) http.Handler {
	withUser := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := auth.TokenInfoFromContext(r.Context()).UserID
		perUser(m.server).ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, id)))
	})
	return auth.RequireBearerToken(m.verify, nil)(withUser)
}

type mcpTools struct {
	log      *slog.Logger
	projects ProjectUcase
	tasks    TaskUcase
	notes    NoteUcase
	files    FileUcase
	views    ViewUcase
}

func userOf(req *mcp.CallToolRequest) string { return req.Extra.TokenInfo.UserID }

// add registers a tool whose errors the model may read: input, access and not-found errors
// keep their message, anything else is logged and hidden, as in the HTTP API.
func add[In, Out any](s *mcp.Server, log *slog.Logger, t *mcp.Tool, h mcp.ToolHandlerFor[In, Out]) {
	mcp.AddTool(s, t, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		res, out, err := h(ctx, req, in)
		if err != nil {
			if msg := mcpError(err); msg == "something went wrong on the server" {
				log.ErrorContext(ctx, "mcp tool failed", "tool", t.Name, "err", err)
				err = errors.New(msg)
			} else if !errors.Is(err, consts.ErrInvalidInput) {
				err = errors.New(msg)
			}
		}
		return res, out, err
	})
}

var (
	readOnly = &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}
	additive = &mcp.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: new(false)}
	changes  = &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: new(false)}
)

// ---- Outputs: compact, with names next to ids so the model needs fewer calls. ----

type ref struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type taskOut struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Description *string `json:"description,omitempty"`
	ProjectID   string  `json:"project_id"`
	Status      string  `json:"status"`
	Done        bool    `json:"done"`
	Assignee    string  `json:"assignee,omitempty"`
	StartDate   *string `json:"start_date,omitempty"`
	DueDate     *string `json:"due_date,omitempty"`
	Today       bool    `json:"picked_for_today,omitempty"`
	WaitsFor    []ref   `json:"waits_for,omitempty"`
	Documents   int     `json:"linked_documents,omitempty"`
}

// projectCtx is what turns ids into names for one top-level project.
type projectCtx struct {
	root     string
	statuses []domain.Status
	members  []domain.Member
	titles   map[string]string
	tasks    []domain.Task // every task of the top-level project, sub-projects included
}

func (c projectCtx) task(t domain.Task) taskOut {
	o := taskOut{ID: t.ID, Title: t.Title, Description: t.Description, Done: t.Done, StartDate: day(t.StartDate),
		DueDate: day(t.DueDate), Today: t.IsToday, Documents: len(t.NoteIDs) + len(t.FileIDs)}
	if t.ProjectID != nil {
		o.ProjectID = *t.ProjectID
	}
	for _, s := range c.statuses {
		if s.ID == t.StatusID {
			o.Status = s.Name
		}
	}
	if t.AssigneeID != nil {
		o.Assignee = c.memberName(*t.AssigneeID)
	}
	for _, b := range t.BlockedBy {
		o.WaitsFor = append(o.WaitsFor, ref{ID: b, Title: c.titles[b]})
	}
	return o
}

// day writes a date as YYYY-MM-DD; schemas can't be inferred for domain.Date.
func day(d *domain.Date) *string {
	if d == nil {
		return nil
	}
	v := d.Format(consts.DateLayout)
	return &v
}

func (c projectCtx) memberName(id string) string {
	for _, m := range c.members {
		if m.UserID == id {
			return m.Name
		}
	}
	return id
}

// context loads names for the top-level project that projectID is in (or is): tasks can wait
// for tasks anywhere in it, so titles come from the whole tree.
func (m *mcpTools) context(ctx context.Context, userID, projectID string) (projectCtx, error) {
	var c projectCtx
	p, err := m.projects.Get(ctx, userID, projectID)
	if err != nil {
		return c, err
	}
	c.root = p.ID
	if p.ParentID != nil {
		c.root = *p.ParentID
	}
	if c.statuses, err = m.projects.Statuses(ctx, userID, projectID); err != nil {
		return c, err
	}
	if c.members, err = m.projects.Members(ctx, userID, projectID); err != nil {
		return c, err
	}
	if c.tasks, err = m.tasks.ListByProject(ctx, userID, c.root); err != nil {
		return c, err
	}
	c.titles = make(map[string]string, len(c.tasks))
	for _, t := range c.tasks {
		c.titles[t.ID] = t.Title
	}
	return c, nil
}

// brief is how write tools answer: enough to refer to a task again, no description.
type brief struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	StartDate *string `json:"start_date,omitempty"`
	DueDate   *string `json:"due_date,omitempty"`
}

func briefOf(t domain.Task) brief {
	return brief{ID: t.ID, Title: t.Title, StartDate: day(t.StartDate), DueDate: day(t.DueDate)}
}

type writeOut struct {
	Tasks   []brief `json:"tasks"`
	Shifted []brief `json:"shifted,omitempty" jsonschema:"other tasks whose dates moved because of this, with their new dates"`
}

// shifted lists tasks of root, other than the ones in skip, whose dates differ from before.
func (m *mcpTools) shifted(ctx context.Context, userID, root string, before []domain.Task, skip map[string]bool) ([]brief, error) {
	after, err := m.tasks.ListByProject(ctx, userID, root)
	if err != nil {
		return nil, err
	}
	was := make(map[string]brief, len(before))
	for _, t := range before {
		was[t.ID] = briefOf(t)
	}
	var out []brief
	for _, t := range after {
		b, old := briefOf(t), was[t.ID]
		if skip[t.ID] || old.ID == "" {
			continue
		}
		if str(b.StartDate) != str(old.StartDate) || str(b.DueDate) != str(old.DueDate) {
			out = append(out, b)
		}
	}
	return out, nil
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// ---- Input helpers ----

func parseDay(s, field string) (*domain.Date, error) {
	if s == "" {
		return nil, nil
	}
	d, err := domain.ParseDate(s)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	return &d, nil
}

func (c projectCtx) statusID(name string) (string, error) {
	var names []string
	for _, s := range c.statuses {
		if strings.EqualFold(s.Name, strings.TrimSpace(name)) {
			return s.ID, nil
		}
		names = append(names, s.Name)
	}
	return "", fmt.Errorf("%w: no status %q; this project has %s", consts.ErrInvalidInput, name, strings.Join(names, ", "))
}

// memberID finds a member by user id, email or (part of) name. "" means nobody.
func (c projectCtx) memberID(who string) (*string, error) {
	who = strings.TrimSpace(who)
	if who == "" {
		return nil, nil
	}
	var hits []domain.Member
	for _, m := range c.members {
		if m.UserID == who || strings.EqualFold(m.Email, who) {
			return &m.UserID, nil
		}
		if strings.Contains(strings.ToLower(m.Name), strings.ToLower(who)) {
			hits = append(hits, m)
		}
	}
	if len(hits) == 1 {
		return &hits[0].UserID, nil
	}
	names := make([]string, len(c.members))
	for i, m := range c.members {
		names[i] = m.Name
	}
	return nil, fmt.Errorf("%w: %q matches %d members; members are %s", consts.ErrInvalidInput, who, len(hits), strings.Join(names, ", "))
}

// ---- Tools ----

type listProjectsIn struct {
	Today string `json:"today,omitempty" jsonschema:"the user's date today, YYYY-MM-DD; defaults to today in UTC"`
}
type projectCard struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Percent     int      `json:"percent_done"`
	Done        int      `json:"done_tasks"`
	Total       int      `json:"total_tasks"`
	Deadline    *string  `json:"deadline,omitempty"`
	NextTask    *ref     `json:"next_task,omitempty"`
	Stalled     bool     `json:"no_activity_for_a_week,omitempty"`
	SubProjects []ref    `json:"sub_projects,omitempty"`
	People      []string `json:"people"`
}

type projectIn struct {
	ProjectID           string `json:"project_id" jsonschema:"a project or sub-project id"`
	IncludeDescriptions bool   `json:"include_descriptions,omitempty" jsonschema:"also send each task's description (long); default false, use get_task for one"`
	Status              string `json:"status,omitempty" jsonschema:"only tasks with this status name"`
	Assignee            string `json:"assignee,omitempty" jsonschema:"only tasks of this member (name, email or id); 'nobody' for unassigned"`
	Done                *bool  `json:"done,omitempty" jsonschema:"only done (true) or open (false) tasks"`
	DueFrom             string `json:"due_from,omitempty" jsonschema:"only tasks due on or after this day, YYYY-MM-DD"`
	DueTo               string `json:"due_to,omitempty" jsonschema:"only tasks due on or before this day, YYYY-MM-DD"`
	Limit               int    `json:"limit,omitempty" jsonschema:"most tasks to send, default 100"`
	Offset              int    `json:"offset,omitempty" jsonschema:"skip this many tasks (paging)"`
}
type projectOut struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description *string        `json:"description,omitempty"`
	Deadline    *string        `json:"deadline,omitempty"`
	YourRole    string         `json:"your_role"`
	SubProjects []ref          `json:"sub_projects,omitempty"`
	Statuses    []statusOut    `json:"statuses"`
	Members     []memberOut    `json:"members"`
	Tasks       []taskOut      `json:"tasks"`
	TaskCount   int            `json:"matching_tasks" jsonschema:"tasks matching the filters, sent or not"`
	NextOffset  *int           `json:"next_offset,omitempty" jsonschema:"pass as offset for the next page"`
	Notes       []noteListItem `json:"notes"`
}
type statusOut struct {
	Name   string `json:"name"`
	IsDone bool   `json:"counts_as_done"`
}
type memberOut struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
}
type noteListItem struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	ProjectID *string   `json:"project_id,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

type searchIn struct {
	Query string `json:"query" jsonschema:"words to find in task titles and notes"`
}
type noteIn struct {
	NoteID string `json:"note_id"`
}
type noteOut struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	ProjectID *string   `json:"project_id,omitempty"`
	Body      string    `json:"body" jsonschema:"Markdown"`
	UpdatedAt time.Time `json:"updated_at"`
}
type todayIn = listProjectsIn
type inboxItem struct {
	Kind      string         `json:"kind"`
	By        string         `json:"by,omitempty"`
	Project   string         `json:"project,omitempty"`
	TaskID    *string        `json:"task_id,omitempty"`
	NoteID    *string        `json:"note_id,omitempty"`
	Detail    map[string]any `json:"detail,omitempty"`
	Read      bool           `json:"read"`
	CreatedAt time.Time      `json:"created_at"`
}

type createTaskIn struct {
	ProjectID   string   `json:"project_id" jsonschema:"the project or sub-project it belongs to"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Status      string   `json:"status,omitempty" jsonschema:"status name; defaults to the first one"`
	Assignee    string   `json:"assignee,omitempty" jsonschema:"member name, email or user id"`
	StartDate   string   `json:"start_date,omitempty" jsonschema:"YYYY-MM-DD"`
	DueDate     string   `json:"due_date,omitempty" jsonschema:"YYYY-MM-DD"`
	WaitsFor    []string `json:"waits_for,omitempty" jsonschema:"ids of tasks in the same project it can start after"`
	Today       bool     `json:"picked_for_today,omitempty"`
}

type stepIn struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	StartDate   string `json:"start_date,omitempty" jsonschema:"YYYY-MM-DD; defaults to the day after the step before ends"`
	DueDate     string `json:"due_date,omitempty" jsonschema:"YYYY-MM-DD"`
	Assignee    string `json:"assignee,omitempty" jsonschema:"overrides the assignee for this step"`
}
type createStepsIn struct {
	ProjectID string   `json:"project_id"`
	After     string   `json:"after_task_id,omitempty" jsonschema:"an existing task the first step waits for"`
	Assignee  string   `json:"assignee,omitempty" jsonschema:"member name, email or user id for every step"`
	Steps     []stepIn `json:"steps" jsonschema:"in order; each waits for the one before"`
}
type taskIn struct {
	TaskID string `json:"task_id"`
}
type taskDetail struct {
	taskOut
	WaitedBy []ref    `json:"waited_by,omitempty" jsonschema:"tasks that wait for this one"`
	Docs     []docOut `json:"documents,omitempty" jsonschema:"linked notes (read with get_note) and files (read with get_file)"`
}
type docOut struct {
	ID   string `json:"id"`
	Kind string `json:"kind" jsonschema:"note or file"`
	Name string `json:"name"`
}
type updateTasksIn struct {
	Updates []updateTaskIn `json:"updates" jsonschema:"one entry per task; only the fields given change"`
}
type batchOut struct {
	Updated []brief    `json:"updated"`
	Failed  []failItem `json:"failed,omitempty"`
	Shifted []brief    `json:"shifted,omitempty" jsonschema:"other tasks whose dates moved because of these changes"`
}
type failItem struct {
	TaskID string `json:"task_id"`
	Error  string `json:"error"`
}
type subProjectIn struct {
	ParentID    string `json:"parent_id" jsonschema:"the top-level project it goes in"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Deadline    string `json:"deadline,omitempty" jsonschema:"YYYY-MM-DD"`
}
type fileIn struct {
	FileID string `json:"file_id"`
}

type updateTaskIn struct {
	TaskID      string    `json:"task_id"`
	Title       *string   `json:"title,omitempty"`
	Description *string   `json:"description,omitempty" jsonschema:"empty string clears it"`
	Status      *string   `json:"status,omitempty" jsonschema:"status name"`
	Done        *bool     `json:"done,omitempty" jsonschema:"shortcut: moves it to the first done (or not done) status"`
	Assignee    *string   `json:"assignee,omitempty" jsonschema:"member name, email or user id; empty string for nobody"`
	StartDate   *string   `json:"start_date,omitempty" jsonschema:"YYYY-MM-DD; empty string clears it"`
	DueDate     *string   `json:"due_date,omitempty" jsonschema:"YYYY-MM-DD; empty string clears it"`
	WaitsFor    *[]string `json:"waits_for,omitempty" jsonschema:"replaces the tasks it waits for; [] for none"`
	ProjectID   *string   `json:"project_id,omitempty" jsonschema:"moves it to another (sub-)project"`
	Today       *bool     `json:"picked_for_today,omitempty"`
}

type createNoteIn struct {
	ProjectID string `json:"project_id"`
	Title     string `json:"title"`
	Body      string `json:"body" jsonschema:"Markdown"`
}
type appendNoteIn struct {
	NoteID string `json:"note_id"`
	Text   string `json:"text" jsonschema:"Markdown added at the end, after a blank line"`
}

func (m *mcpTools) register(s *mcp.Server) {
	add(s, m.log, &mcp.Tool{Name: "list_projects", Annotations: readOnly,
		Description: "Every project the user is in: progress, deadline, next open task, sub-projects and people."}, m.listProjects)
	add(s, m.log, &mcp.Tool{Name: "get_project", Annotations: readOnly,
		Description: "One project with its sub-projects, statuses, members, note titles and its tasks (status, assignee, dates, what each waits for), without descriptions unless asked. Filter by status, assignee, done or due dates; pages of 100."}, m.getProject)
	add(s, m.log, &mcp.Tool{Name: "get_task", Annotations: readOnly,
		Description: "One task in full: description, what it waits for, what waits for it, linked documents."}, m.getTask)
	add(s, m.log, &mcp.Tool{Name: "get_file", Annotations: readOnly,
		Description: "An uploaded file linked to a task or project: images come back as images, PDFs as documents."}, m.getFile)
	add(s, m.log, &mcp.Tool{Name: "search", Annotations: readOnly,
		Description: "Find tasks and notes by words in their title or text, across the user's projects."}, m.search)
	add(s, m.log, &mcp.Tool{Name: "get_note", Annotations: readOnly,
		Description: "A note's full Markdown text."}, m.getNote)
	add(s, m.log, &mcp.Tool{Name: "list_today", Annotations: readOnly,
		Description: "The tasks the user picked for today, plus their own open tasks due today or overdue."}, m.listToday)
	add(s, m.log, &mcp.Tool{Name: "list_inbox", Annotations: readOnly,
		Description: "The user's notifications, newest first: assignments, moved deadlines, tasks ready to start, notes edited."}, m.listInbox)

	add(s, m.log, &mcp.Tool{Name: "create_task", Annotations: additive,
		Description: "Add one task. Only project_id and title are required."}, m.createTask)
	add(s, m.log, &mcp.Tool{Name: "create_steps", Annotations: additive,
		Description: "Add tasks in order: each waits for the one before and, without dates of its own, starts the day after it ends. Use it to break work into steps."}, m.createSteps)
	add(s, m.log, &mcp.Tool{Name: "update_task", Annotations: changes,
		Description: "Change a task: only the fields given change. Moving a deadline later also moves the tasks waiting for it; those come back in shifted."}, m.updateTask)
	add(s, m.log, &mcp.Tool{Name: "update_tasks", Annotations: changes,
		Description: "Change many tasks in one call (same fields as update_task, per task). Each is applied on its own: failures are listed, the rest still happen."}, m.updateTasks)
	add(s, m.log, &mcp.Tool{Name: "delete_task", Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: new(false)},
		Description: "Delete a task for good. Tasks that waited for it stop waiting. Ask the user first."}, m.deleteTask)
	add(s, m.log, &mcp.Tool{Name: "create_sub_project", Annotations: additive,
		Description: "Add a sub-project under a top-level project (one level deep)."}, m.createSubProject)
	add(s, m.log, &mcp.Tool{Name: "create_note", Annotations: additive,
		Description: "Add a Markdown note to a project."}, m.createNote)
	add(s, m.log, &mcp.Tool{Name: "append_to_note", Annotations: additive,
		Description: "Add Markdown to the end of a note, keeping what is there."}, m.appendToNote)
}

func today(s string) (domain.Date, error) {
	if s == "" {
		return domain.DateOf(time.Now().UTC()), nil
	}
	return domain.ParseDate(s)
}

func (m *mcpTools) listProjects(ctx context.Context, req *mcp.CallToolRequest, in listProjectsIn) (*mcp.CallToolResult, any, error) {
	on, err := today(in.Today)
	if err != nil {
		return nil, nil, err
	}
	uid := userOf(req)
	cards, err := m.views.Dashboard(ctx, uid, on, time.Now())
	if err != nil {
		return nil, nil, err
	}
	all, err := m.projects.List(ctx, uid)
	if err != nil {
		return nil, nil, err
	}
	out := make([]projectCard, 0, len(cards))
	for _, c := range cards {
		p := projectCard{ID: c.ID, Name: c.Name, Percent: c.Percent, Done: c.DoneTasks, Total: c.TotalTasks,
			Deadline: day(c.Deadline), Stalled: c.Stalled}
		if c.NextTask != nil {
			p.NextTask = &ref{ID: c.NextTask.ID, Title: c.NextTask.Title}
		}
		for _, sub := range all {
			if sub.ParentID != nil && *sub.ParentID == c.ID {
				p.SubProjects = append(p.SubProjects, ref{ID: sub.ID, Title: sub.Name})
			}
		}
		for _, mem := range c.Members {
			p.People = append(p.People, mem.Name)
		}
		out = append(out, p)
	}
	return nil, map[string]any{"projects": out, "today": day(&on)}, nil
}

func (m *mcpTools) getProject(ctx context.Context, req *mcp.CallToolRequest, in projectIn) (*mcp.CallToolResult, projectOut, error) {
	uid := userOf(req)
	p, err := m.projects.Get(ctx, uid, in.ProjectID)
	if err != nil {
		return nil, projectOut{}, err
	}
	pc, err := m.context(ctx, uid, in.ProjectID)
	if err != nil {
		return nil, projectOut{}, err
	}
	out := projectOut{ID: p.ID, Name: p.Name, Description: p.Description, Deadline: day(p.Deadline), YourRole: p.Role,
		Statuses: []statusOut{}, Members: []memberOut{}, Tasks: []taskOut{}, Notes: []noteListItem{}}
	all, err := m.projects.List(ctx, uid)
	if err != nil {
		return nil, out, err
	}
	for _, sub := range all {
		if sub.ParentID != nil && *sub.ParentID == p.ID {
			out.SubProjects = append(out.SubProjects, ref{ID: sub.ID, Title: sub.Name})
		}
	}
	for _, s := range pc.statuses {
		out.Statuses = append(out.Statuses, statusOut{Name: s.Name, IsDone: s.IsDone})
	}
	for _, mem := range pc.members {
		out.Members = append(out.Members, memberOut{UserID: mem.UserID, Name: mem.Name, Role: mem.Role})
	}
	tasks, err := m.tasks.ListByProject(ctx, uid, in.ProjectID)
	if err != nil {
		return nil, out, err
	}
	keep, err := pc.filter(in)
	if err != nil {
		return nil, out, err
	}
	limit := in.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	for _, t := range tasks {
		if !keep(t) {
			continue
		}
		out.TaskCount++
		if out.TaskCount <= in.Offset || len(out.Tasks) >= limit {
			continue
		}
		o := pc.task(t)
		if !in.IncludeDescriptions {
			o.Description = nil
		}
		out.Tasks = append(out.Tasks, o)
	}
	if next := in.Offset + len(out.Tasks); next < out.TaskCount {
		out.NextOffset = &next
	}
	notes, err := m.notes.ListByProject(ctx, uid, in.ProjectID)
	if err != nil {
		return nil, out, err
	}
	for _, n := range notes {
		out.Notes = append(out.Notes, noteListItem{ID: n.ID, Title: n.Title, ProjectID: n.ProjectID, UpdatedAt: n.UpdatedAt})
	}
	return nil, out, nil
}

// filter turns get_project's filters into a test for one task.
func (c projectCtx) filter(in projectIn) (func(domain.Task) bool, error) {
	var status string
	var err error
	if in.Status != "" {
		if status, err = c.statusID(in.Status); err != nil {
			return nil, err
		}
	}
	var who *string
	nobody := strings.EqualFold(strings.TrimSpace(in.Assignee), "nobody")
	if in.Assignee != "" && !nobody {
		if who, err = c.memberID(in.Assignee); err != nil {
			return nil, err
		}
	}
	from, err := parseDay(in.DueFrom, "due_from")
	if err != nil {
		return nil, err
	}
	to, err := parseDay(in.DueTo, "due_to")
	if err != nil {
		return nil, err
	}
	return func(t domain.Task) bool {
		switch {
		case status != "" && t.StatusID != status,
			in.Done != nil && t.Done != *in.Done,
			nobody && t.AssigneeID != nil,
			who != nil && (t.AssigneeID == nil || *t.AssigneeID != *who),
			(from != nil || to != nil) && t.DueDate == nil,
			from != nil && t.DueDate.Before(from.Time),
			to != nil && t.DueDate.After(to.Time):
			return false
		}
		return true
	}, nil
}

func (m *mcpTools) getTask(ctx context.Context, req *mcp.CallToolRequest, in taskIn) (*mcp.CallToolResult, taskDetail, error) {
	uid := userOf(req)
	t, err := m.tasks.Get(ctx, uid, in.TaskID)
	if err != nil {
		return nil, taskDetail{}, err
	}
	pc, err := m.context(ctx, uid, *t.ProjectID)
	if err != nil {
		return nil, taskDetail{}, err
	}
	out := taskDetail{taskOut: pc.task(t)}
	for _, o := range pc.tasks {
		for _, b := range o.BlockedBy {
			if b == t.ID {
				out.WaitedBy = append(out.WaitedBy, ref{ID: o.ID, Title: o.Title})
			}
		}
	}
	if len(t.NoteIDs)+len(t.FileIDs) > 0 {
		notes, err := m.notes.ListByProject(ctx, uid, pc.root)
		if err != nil {
			return nil, out, err
		}
		files, err := m.files.ListByProject(ctx, uid, pc.root)
		if err != nil {
			return nil, out, err
		}
		for _, n := range notes {
			if contains(t.NoteIDs, n.ID) {
				out.Docs = append(out.Docs, docOut{ID: n.ID, Kind: "note", Name: n.Title})
			}
		}
		for _, f := range files {
			if contains(t.FileIDs, f.ID) {
				out.Docs = append(out.Docs, docOut{ID: f.ID, Kind: "file", Name: f.Name})
			}
		}
	}
	return nil, out, nil
}

func contains(list []string, id string) bool {
	for _, x := range list {
		if x == id {
			return true
		}
	}
	return false
}

// getFile sends a file as MCP content: images as images, anything else (PDFs) as a resource.
func (m *mcpTools) getFile(ctx context.Context, req *mcp.CallToolRequest, in fileIn) (*mcp.CallToolResult, any, error) {
	f, body, err := m.files.Open(ctx, userOf(req), in.FileID)
	if err != nil {
		return nil, nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, consts.FileMaxBytes+1))
	if err != nil {
		return nil, nil, err
	}
	var c mcp.Content = &mcp.EmbeddedResource{Resource: &mcp.ResourceContents{URI: "tast://files/" + f.ID, MIMEType: f.Mime, Blob: data}}
	if strings.HasPrefix(f.Mime, "image/") {
		c = &mcp.ImageContent{MIMEType: f.Mime, Data: data}
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: f.Name}, c}}, nil, nil
}

func (m *mcpTools) search(ctx context.Context, req *mcp.CallToolRequest, in searchIn) (*mcp.CallToolResult, any, error) {
	res, err := m.views.Search(ctx, userOf(req), in.Query)
	if err != nil {
		return nil, nil, err
	}
	type hit struct {
		ID        string  `json:"id"`
		Title     string  `json:"title"`
		ProjectID *string `json:"project_id,omitempty"`
		Done      bool    `json:"done,omitempty"`
		DueDate   *string `json:"due_date,omitempty"`
	}
	tasks, notes := []hit{}, []hit{}
	for _, t := range res.Tasks {
		tasks = append(tasks, hit{ID: t.ID, Title: t.Title, ProjectID: t.ProjectID, Done: t.Done, DueDate: day(t.DueDate)})
	}
	for _, n := range res.Notes {
		notes = append(notes, hit{ID: n.ID, Title: n.Title, ProjectID: n.ProjectID})
	}
	return nil, map[string]any{"tasks": tasks, "notes": notes}, nil
}

func (m *mcpTools) getNote(ctx context.Context, req *mcp.CallToolRequest, in noteIn) (*mcp.CallToolResult, noteOut, error) {
	n, err := m.notes.Get(ctx, userOf(req), in.NoteID)
	return nil, noteOut{ID: n.ID, Title: n.Title, ProjectID: n.ProjectID, Body: n.Body, UpdatedAt: n.UpdatedAt}, err
}

func (m *mcpTools) listToday(ctx context.Context, req *mcp.CallToolRequest, in todayIn) (*mcp.CallToolResult, any, error) {
	on, err := today(in.Today)
	if err != nil {
		return nil, nil, err
	}
	tasks, err := m.views.Today(ctx, userOf(req), on)
	if err != nil {
		return nil, nil, err
	}
	type item struct {
		ID        string  `json:"id"`
		Title     string  `json:"title"`
		ProjectID *string `json:"project_id,omitempty"`
		Done      bool    `json:"done"`
		DueDate   *string `json:"due_date,omitempty"`
		Picked    bool    `json:"picked_for_today"`
	}
	out := []item{}
	for _, t := range tasks {
		out = append(out, item{ID: t.ID, Title: t.Title, ProjectID: t.ProjectID, Done: t.Done, DueDate: day(t.DueDate), Picked: t.IsToday})
	}
	return nil, map[string]any{"today": day(&on), "tasks": out}, nil
}

func (m *mcpTools) listInbox(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	ns, err := m.views.Notifications(ctx, userOf(req))
	if err != nil {
		return nil, nil, err
	}
	out := []inboxItem{}
	for _, n := range ns[:min(len(ns), consts.DefaultPageLimit)] {
		it := inboxItem{Kind: n.Kind, TaskID: n.TaskID, NoteID: n.NoteID, Detail: n.Detail, Read: n.Read, CreatedAt: n.CreatedAt}
		if n.ActorName != nil {
			it.By = *n.ActorName
		}
		if n.ProjectPath != nil {
			it.Project = *n.ProjectPath
		}
		out = append(out, it)
	}
	return nil, map[string]any{"notifications": out}, nil
}

func (m *mcpTools) createTask(ctx context.Context, req *mcp.CallToolRequest, in createTaskIn) (*mcp.CallToolResult, writeOut, error) {
	uid := userOf(req)
	pc, err := m.context(ctx, uid, in.ProjectID)
	if err != nil {
		return nil, writeOut{}, err
	}
	nt := domain.NewTask{Title: in.Title, ProjectID: &in.ProjectID, IsToday: in.Today, BlockedBy: in.WaitsFor}
	if in.Description != "" {
		nt.Description = &in.Description
	}
	if in.Status != "" {
		if nt.StatusID, err = pc.statusID(in.Status); err != nil {
			return nil, writeOut{}, err
		}
	}
	if nt.AssigneeID, err = pc.memberID(in.Assignee); err != nil {
		return nil, writeOut{}, err
	}
	if nt.StartDate, err = parseDay(in.StartDate, consts.FieldStart); err != nil {
		return nil, writeOut{}, err
	}
	if nt.DueDate, err = parseDay(in.DueDate, consts.FieldDueDate); err != nil {
		return nil, writeOut{}, err
	}
	t, err := m.tasks.Create(ctx, uid, nt)
	if err != nil {
		return nil, writeOut{}, err
	}
	sh, err := m.shifted(ctx, uid, pc.root, pc.tasks, map[string]bool{t.ID: true})
	return nil, writeOut{Tasks: []brief{briefOf(t)}, Shifted: sh}, err
}

func (m *mcpTools) createSteps(ctx context.Context, req *mcp.CallToolRequest, in createStepsIn) (*mcp.CallToolResult, writeOut, error) {
	uid := userOf(req)
	if len(in.Steps) == 0 {
		return nil, writeOut{}, fmt.Errorf("%w: give at least one step", consts.ErrInvalidInput)
	}
	pc, err := m.context(ctx, uid, in.ProjectID)
	if err != nil {
		return nil, writeOut{}, err
	}
	assignee, err := pc.memberID(in.Assignee)
	if err != nil {
		return nil, writeOut{}, err
	}
	var prev *domain.Task
	if in.After != "" {
		t, err := m.tasks.Get(ctx, uid, in.After)
		if err != nil {
			return nil, writeOut{}, err
		}
		prev = &t
	}
	out := writeOut{Tasks: []brief{}}
	for i, st := range in.Steps {
		nt := domain.NewTask{Title: st.Title, ProjectID: &in.ProjectID, AssigneeID: assignee}
		if st.Description != "" {
			nt.Description = &st.Description
		}
		if st.Assignee != "" {
			if nt.AssigneeID, err = pc.memberID(st.Assignee); err != nil {
				return nil, out, fmt.Errorf("step %d: %w", i+1, err)
			}
		}
		if nt.StartDate, err = parseDay(st.StartDate, consts.FieldStart); err != nil {
			return nil, out, fmt.Errorf("step %d: %w", i+1, err)
		}
		if nt.DueDate, err = parseDay(st.DueDate, consts.FieldDueDate); err != nil {
			return nil, out, fmt.Errorf("step %d: %w", i+1, err)
		}
		if prev != nil {
			nt.BlockedBy = []string{prev.ID}
			nt.StartDate = startAfter(*prev, nt.StartDate, nt.DueDate)
		}
		t, err := m.tasks.Create(ctx, uid, nt)
		if err != nil {
			return nil, out, fmt.Errorf("step %d (%d added before it): %w", i+1, i, err)
		}
		pc.titles[t.ID] = t.Title
		out.Tasks = append(out.Tasks, briefOf(t))
		prev = &t
	}
	return nil, out, nil
}

// startAfter: without a start date of its own, a step starts the day after prev ends,
// unless that would be after its own deadline.
func startAfter(prev domain.Task, start, due *domain.Date) *domain.Date {
	if start != nil {
		return start
	}
	end := prev.DueDate
	if end == nil {
		end = prev.StartDate
	}
	if end == nil {
		return nil
	}
	next := domain.Date{Time: end.AddDate(0, 0, 1)}
	if due != nil && next.After(due.Time) {
		return nil
	}
	return &next
}

// patch turns update_task's fields into a TaskPatch, with names resolved in pc.
func (c projectCtx) patch(in updateTaskIn) (domain.TaskPatch, error) {
	p := domain.TaskPatch{Title: in.Title, Done: in.Done, IsToday: in.Today, BlockedBy: in.WaitsFor}
	if in.Description != nil {
		p.Description = domain.Optional[string]{Set: true}
		if *in.Description != "" {
			p.Description.Value = in.Description
		}
	}
	if in.Status != nil {
		id, err := c.statusID(*in.Status)
		if err != nil {
			return p, err
		}
		p.StatusID = &id
	}
	if in.Assignee != nil {
		id, err := c.memberID(*in.Assignee)
		if err != nil {
			return p, err
		}
		p.AssigneeID = domain.Optional[string]{Set: true, Value: id}
	}
	for _, d := range []struct {
		in    *string
		out   *domain.Optional[domain.Date]
		field string
	}{{in.StartDate, &p.StartDate, consts.FieldStart}, {in.DueDate, &p.DueDate, consts.FieldDueDate}} {
		if d.in == nil {
			continue
		}
		v, err := parseDay(*d.in, d.field)
		if err != nil {
			return p, err
		}
		*d.out = domain.Optional[domain.Date]{Set: true, Value: v}
	}
	if in.ProjectID != nil {
		p.ProjectID = domain.Optional[string]{Set: true, Value: in.ProjectID}
	}
	return p, nil
}

func (m *mcpTools) updateTask(ctx context.Context, req *mcp.CallToolRequest, in updateTaskIn) (*mcp.CallToolResult, writeOut, error) {
	out, err := m.update(ctx, userOf(req), []updateTaskIn{in})
	if err != nil {
		return nil, writeOut{}, err
	}
	if len(out.Failed) > 0 {
		return nil, writeOut{}, errors.New(out.Failed[0].Error)
	}
	return nil, writeOut{Tasks: out.Updated, Shifted: out.Shifted}, nil
}

func (m *mcpTools) updateTasks(ctx context.Context, req *mcp.CallToolRequest, in updateTasksIn) (*mcp.CallToolResult, batchOut, error) {
	if len(in.Updates) == 0 || len(in.Updates) > 100 {
		return nil, batchOut{}, fmt.Errorf("%w: give 1 to 100 updates", consts.ErrInvalidInput)
	}
	out, err := m.update(ctx, userOf(req), in.Updates)
	return nil, out, err
}

// update applies each change on its own, then reports which other tasks moved because of them.
func (m *mcpTools) update(ctx context.Context, uid string, ins []updateTaskIn) (batchOut, error) {
	out := batchOut{Updated: []brief{}}
	pcs := map[string]projectCtx{} // by top-level project, loaded once with the dates as they were
	touched := map[string]bool{}
	for _, in := range ins {
		fail := func(err error) { out.Failed = append(out.Failed, failItem{TaskID: in.TaskID, Error: mcpError(err)}) }
		cur, err := m.tasks.Get(ctx, uid, in.TaskID)
		if err != nil {
			fail(err)
			continue
		}
		pc, ok := pcs[*cur.ProjectID]
		if !ok {
			if pc, err = m.context(ctx, uid, *cur.ProjectID); err != nil {
				fail(err)
				continue
			}
			pcs[*cur.ProjectID], pcs[pc.root] = pc, pc
		}
		p, err := pc.patch(in)
		if err != nil {
			fail(err)
			continue
		}
		t, err := m.tasks.Update(ctx, uid, in.TaskID, p)
		if err != nil {
			fail(err)
			continue
		}
		touched[t.ID] = true
		out.Updated = append(out.Updated, briefOf(t))
	}
	seen := map[string]bool{}
	for _, pc := range pcs {
		if seen[pc.root] {
			continue
		}
		seen[pc.root] = true
		sh, err := m.shifted(ctx, uid, pc.root, pc.tasks, touched)
		if err != nil {
			return out, err
		}
		out.Shifted = append(out.Shifted, sh...)
	}
	return out, nil
}

// mcpError is the text a model sees for a failed change (as in add, for one item of a batch).
func mcpError(err error) string {
	switch {
	case errors.Is(err, consts.ErrInvalidInput):
		return err.Error()
	case errors.Is(err, consts.ErrNotFound):
		return "not found, or not in a project you are part of"
	case errors.Is(err, consts.ErrForbidden):
		return "you are not allowed to do that in this project"
	}
	return "something went wrong on the server"
}

func (m *mcpTools) deleteTask(ctx context.Context, req *mcp.CallToolRequest, in taskIn) (*mcp.CallToolResult, any, error) {
	uid := userOf(req)
	t, err := m.tasks.Get(ctx, uid, in.TaskID)
	if err != nil {
		return nil, nil, err
	}
	if err := m.tasks.Delete(ctx, uid, in.TaskID); err != nil {
		return nil, nil, err
	}
	return nil, map[string]any{"deleted": ref{ID: t.ID, Title: t.Title}}, nil
}

func (m *mcpTools) createSubProject(ctx context.Context, req *mcp.CallToolRequest, in subProjectIn) (*mcp.CallToolResult, any, error) {
	np := domain.NewProject{Name: in.Name, ParentID: &in.ParentID}
	if in.Description != "" {
		np.Description = &in.Description
	}
	var err error
	if np.Deadline, err = parseDay(in.Deadline, consts.FieldDeadline); err != nil {
		return nil, nil, err
	}
	p, err := m.projects.Create(ctx, userOf(req), np)
	if err != nil {
		return nil, nil, err
	}
	return nil, map[string]any{"sub_project": ref{ID: p.ID, Title: p.Name}, "parent_id": in.ParentID}, nil
}

func (m *mcpTools) createNote(ctx context.Context, req *mcp.CallToolRequest, in createNoteIn) (*mcp.CallToolResult, noteListItem, error) {
	n, err := m.notes.Create(ctx, userOf(req), domain.NewNote{Title: in.Title, Body: in.Body, ProjectID: &in.ProjectID})
	return nil, noteListItem{ID: n.ID, Title: n.Title, ProjectID: n.ProjectID, UpdatedAt: n.UpdatedAt}, err
}

func (m *mcpTools) appendToNote(ctx context.Context, req *mcp.CallToolRequest, in appendNoteIn) (*mcp.CallToolResult, noteListItem, error) {
	uid := userOf(req)
	n, err := m.notes.Get(ctx, uid, in.NoteID)
	if err != nil {
		return nil, noteListItem{}, err
	}
	body := strings.TrimRight(n.Body, "\n")
	if body != "" {
		body += "\n\n"
	}
	body += strings.TrimSpace(in.Text) + "\n"
	n, err = m.notes.Update(ctx, uid, in.NoteID, domain.NotePatch{Body: &body})
	return nil, noteListItem{ID: n.ID, Title: n.Title, ProjectID: n.ProjectID, UpdatedAt: n.UpdatedAt}, err
}
