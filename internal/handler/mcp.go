package handler

import (
	"context"
	"errors"
	"fmt"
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
// There are no delete tools on purpose: deleting stays in the app.

type TokenVerifier interface {
	Verify(ctx context.Context, token string) (string, time.Time, error)
}

const mcpInstructions = `Tast is a progress tracker for small groups: projects (with one level of sub-projects),
tasks with custom statuses, start dates, deadlines and an order (a task can wait for other tasks),
and Markdown notes. You act as the user who made the access token, with the same access as them.

Start with list_projects, then get_project for ids of tasks, statuses and members.
Dates are YYYY-MM-DD. Statuses are given by name. Assignees by name, email or user id.
To plan work, prefer create_steps: each step waits for the one before and starts after it.
When a task runs late, the tasks waiting for it move later on their own; nothing moves earlier.
Changes are recorded under the user's name and teammates are notified as usual, so only make
changes the user asked for. Deleting is not possible here; tell the user to do it in the app.`

// MCPHandler serves MCP over streamable HTTP. Stateless: each request stands alone.
type MCPHandler struct {
	verify auth.TokenVerifier
	server http.Handler
}

func NewMCPHandler(log *slog.Logger, tokens TokenVerifier, projects ProjectUcase, tasks TaskUcase, notes NoteUcase, views ViewUcase) *MCPHandler {
	s := mcp.NewServer(&mcp.Implementation{Name: "tast", Title: "Tast", Version: "1.0.0"},
		&mcp.ServerOptions{Instructions: mcpInstructions})
	t := &mcpTools{log: log, projects: projects, tasks: tasks, notes: notes, views: views}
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
	views    ViewUcase
}

func userOf(req *mcp.CallToolRequest) string { return req.Extra.TokenInfo.UserID }

// add registers a tool whose errors the model may read: input, access and not-found errors
// keep their message, anything else is logged and hidden, as in the HTTP API.
func add[In, Out any](s *mcp.Server, log *slog.Logger, t *mcp.Tool, h mcp.ToolHandlerFor[In, Out]) {
	mcp.AddTool(s, t, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		res, out, err := h(ctx, req, in)
		switch {
		case err == nil, errors.Is(err, consts.ErrInvalidInput):
		case errors.Is(err, consts.ErrNotFound):
			err = fmt.Errorf("not found, or not in a project you are part of")
		case errors.Is(err, consts.ErrForbidden):
			err = fmt.Errorf("you are not allowed to do that in this project")
		default:
			log.ErrorContext(ctx, "mcp tool failed", "tool", t.Name, "err", err)
			err = fmt.Errorf("something went wrong on the server")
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
	statuses []domain.Status
	members  []domain.Member
	titles   map[string]string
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

func (m *mcpTools) context(ctx context.Context, userID, projectID string) (projectCtx, error) {
	var c projectCtx
	var err error
	if c.statuses, err = m.projects.Statuses(ctx, userID, projectID); err != nil {
		return c, err
	}
	if c.members, err = m.projects.Members(ctx, userID, projectID); err != nil {
		return c, err
	}
	all, err := m.tasks.ListByProject(ctx, userID, projectID)
	if err != nil {
		return c, err
	}
	c.titles = make(map[string]string, len(all))
	for _, t := range all {
		c.titles[t.ID] = t.Title
	}
	return c, nil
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
	ProjectID string `json:"project_id" jsonschema:"a project or sub-project id"`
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
type tasksOut struct {
	Tasks []taskOut `json:"tasks"`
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
		Description: "One project with its sub-projects, statuses, members, every task (status, assignee, dates, what it waits for) and note titles."}, m.getProject)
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
		Description: "Change a task: only the fields given change. Moving a deadline later also moves the tasks waiting for it."}, m.updateTask)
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
	for _, t := range tasks {
		out.Tasks = append(out.Tasks, pc.task(t))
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

func (m *mcpTools) createTask(ctx context.Context, req *mcp.CallToolRequest, in createTaskIn) (*mcp.CallToolResult, taskOut, error) {
	uid := userOf(req)
	pc, err := m.context(ctx, uid, in.ProjectID)
	if err != nil {
		return nil, taskOut{}, err
	}
	nt := domain.NewTask{Title: in.Title, ProjectID: &in.ProjectID, IsToday: in.Today, BlockedBy: in.WaitsFor}
	if in.Description != "" {
		nt.Description = &in.Description
	}
	if in.Status != "" {
		if nt.StatusID, err = pc.statusID(in.Status); err != nil {
			return nil, taskOut{}, err
		}
	}
	if nt.AssigneeID, err = pc.memberID(in.Assignee); err != nil {
		return nil, taskOut{}, err
	}
	if nt.StartDate, err = parseDay(in.StartDate, consts.FieldStart); err != nil {
		return nil, taskOut{}, err
	}
	if nt.DueDate, err = parseDay(in.DueDate, consts.FieldDueDate); err != nil {
		return nil, taskOut{}, err
	}
	t, err := m.tasks.Create(ctx, uid, nt)
	if err != nil {
		return nil, taskOut{}, err
	}
	pc.titles[t.ID] = t.Title
	return nil, pc.task(t), nil
}

func (m *mcpTools) createSteps(ctx context.Context, req *mcp.CallToolRequest, in createStepsIn) (*mcp.CallToolResult, tasksOut, error) {
	uid := userOf(req)
	if len(in.Steps) == 0 {
		return nil, tasksOut{}, fmt.Errorf("%w: give at least one step", consts.ErrInvalidInput)
	}
	pc, err := m.context(ctx, uid, in.ProjectID)
	if err != nil {
		return nil, tasksOut{}, err
	}
	assignee, err := pc.memberID(in.Assignee)
	if err != nil {
		return nil, tasksOut{}, err
	}
	var prev *domain.Task
	if in.After != "" {
		t, err := m.tasks.Get(ctx, uid, in.After)
		if err != nil {
			return nil, tasksOut{}, err
		}
		prev = &t
	}
	out := tasksOut{Tasks: []taskOut{}}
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
		out.Tasks = append(out.Tasks, pc.task(t))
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

func (m *mcpTools) updateTask(ctx context.Context, req *mcp.CallToolRequest, in updateTaskIn) (*mcp.CallToolResult, taskOut, error) {
	uid := userOf(req)
	cur, err := m.tasks.Get(ctx, uid, in.TaskID)
	if err != nil {
		return nil, taskOut{}, err
	}
	pc, err := m.context(ctx, uid, *cur.ProjectID)
	if err != nil {
		return nil, taskOut{}, err
	}
	p := domain.TaskPatch{Title: in.Title, Done: in.Done, IsToday: in.Today, BlockedBy: in.WaitsFor}
	if in.Description != nil {
		p.Description = domain.Optional[string]{Set: true}
		if *in.Description != "" {
			p.Description.Value = in.Description
		}
	}
	if in.Status != nil {
		id, err := pc.statusID(*in.Status)
		if err != nil {
			return nil, taskOut{}, err
		}
		p.StatusID = &id
	}
	if in.Assignee != nil {
		id, err := pc.memberID(*in.Assignee)
		if err != nil {
			return nil, taskOut{}, err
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
			return nil, taskOut{}, err
		}
		*d.out = domain.Optional[domain.Date]{Set: true, Value: v}
	}
	if in.ProjectID != nil {
		p.ProjectID = domain.Optional[string]{Set: true, Value: in.ProjectID}
	}
	t, err := m.tasks.Update(ctx, uid, in.TaskID, p)
	if err != nil {
		return nil, taskOut{}, err
	}
	return nil, pc.task(t), nil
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
