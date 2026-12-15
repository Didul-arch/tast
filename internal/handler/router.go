package handler

import (
	"log/slog"
	"net/http"

	"tast/internal/consts"
	"tast/internal/response"
)

type Deps struct {
	Log           *slog.Logger
	DevAuth       bool
	TrustProxy    bool
	SignInEnabled bool
	Auth          *AuthHandler
	Sessions      SessionResolver
	RateLimiter   RateLimiter
	Projects      *ProjectHandler
	Tasks         *TaskHandler
	Notes         *NoteHandler
	Views         *ViewHandler
	Export        *ExportHandler
	Files         *FileHandler
	Tokens        *TokenHandler
	MCP           *MCPHandler // nil turns /mcp off
}

func NewRouter(d Deps) http.Handler {
	mux := http.NewServeMux()
	ipRule, authRule, userRule := rateRules(d.TrustProxy)
	limit := func(rule rateRule, h http.Handler) http.Handler { return rateLimit(d.Log, d.RateLimiter, rule, h) }
	// auth: signed-in user required, then limited per user.
	auth := func(h http.HandlerFunc) http.Handler {
		return requireUser(d.Log, d.Sessions, d.DevAuth, limit(userRule, h))
	}

	// Sign-in
	if d.SignInEnabled {
		mux.Handle("GET /auth/google/login", limit(authRule, http.HandlerFunc(d.Auth.Login)))
		mux.Handle("GET /auth/google/callback", limit(authRule, http.HandlerFunc(d.Auth.Callback)))
	}
	if d.DevAuth {
		mux.Handle("POST /auth/dev/login", limit(authRule, http.HandlerFunc(d.Auth.DevLogin)))
	}
	mux.HandleFunc("POST /api/auth/logout", d.Auth.Logout)
	mux.Handle("GET /api/me", auth(d.Auth.Me))
	mux.Handle("PATCH /api/me", auth(d.Auth.UpdateMe))

	// Views
	mux.Handle("GET /api/dashboard", auth(d.Views.Dashboard))
	mux.Handle("GET /api/today", auth(d.Views.Today))
	mux.Handle("GET /api/notifications", auth(d.Views.Notifications))
	mux.Handle("GET /api/notifications/unread", auth(d.Views.UnreadCount))
	mux.Handle("POST /api/notifications/read", auth(d.Views.MarkRead))
	mux.Handle("GET /api/search", auth(d.Views.Search))
	mux.Handle("GET /api/activity", auth(d.Views.RecentActivity))

	// Projects, members and invites
	mux.Handle("GET /api/projects", auth(d.Projects.List))
	mux.Handle("POST /api/projects", auth(d.Projects.Create))
	mux.Handle("GET /api/projects/{id}", auth(d.Projects.Get))
	mux.Handle("PATCH /api/projects/{id}", auth(d.Projects.Update))
	mux.Handle("DELETE /api/projects/{id}", auth(d.Projects.Delete))
	mux.Handle("GET /api/projects/{id}/tasks", auth(d.Tasks.ListByProject))
	mux.Handle("GET /api/projects/{id}/notes", auth(d.Notes.ListByProject))
	mux.Handle("GET /api/projects/{id}/files", auth(d.Files.ListByProject))
	mux.Handle("POST /api/projects/{id}/files", auth(d.Files.Upload))
	mux.Handle("GET /api/projects/{id}/activity", auth(d.Projects.Activity))
	mux.Handle("GET /api/projects/{id}/members", auth(d.Projects.Members))
	mux.Handle("GET /api/projects/{id}/statuses", auth(d.Projects.Statuses))
	mux.Handle("PUT /api/projects/{id}/statuses", auth(d.Projects.SaveStatuses))
	mux.Handle("DELETE /api/projects/{id}/members/{userID}", auth(d.Projects.RemoveMember))
	mux.Handle("GET /api/projects/{id}/invite", auth(d.Projects.Invite))
	mux.Handle("POST /api/projects/{id}/invite/reset", auth(d.Projects.ResetInvite))
	mux.Handle("GET /api/invites/{token}", http.HandlerFunc(d.Projects.InviteInfo))
	mux.Handle("POST /api/invites/{token}/accept", auth(d.Projects.Join))

	// Tasks
	mux.Handle("POST /api/tasks", auth(d.Tasks.Create))
	mux.Handle("GET /api/tasks/{id}", auth(d.Tasks.Get))
	mux.Handle("PATCH /api/tasks/{id}", auth(d.Tasks.Update))
	mux.Handle("DELETE /api/tasks/{id}", auth(d.Tasks.Delete))

	// Notes
	mux.Handle("POST /api/notes", auth(d.Notes.Create))
	mux.Handle("GET /api/notes/{id}", auth(d.Notes.Get))
	mux.Handle("PATCH /api/notes/{id}", auth(d.Notes.Update))
	mux.Handle("DELETE /api/notes/{id}", auth(d.Notes.Delete))
	mux.Handle("PUT /api/notes/{id}/pin", auth(d.Notes.Pin))

	// Files: uploaded PDFs and images, served to members only
	mux.Handle("GET /api/files/{id}", auth(d.Files.Download))
	mux.Handle("DELETE /api/files/{id}", auth(d.Files.Delete))
	mux.Handle("PUT /api/files/{id}/pin", auth(d.Files.Pin))

	// Personal access tokens, for MCP
	mux.Handle("GET /api/tokens", auth(d.Tokens.List))
	mux.Handle("POST /api/tokens", auth(d.Tokens.Create))
	mux.Handle("DELETE /api/tokens/{id}", auth(d.Tokens.Delete))
	// MCP: an AI assistant acting as a token's owner. The token is checked first, then the
	// per-user limit. Cookies are not accepted here, so a web page can't drive it.
	if d.MCP != nil {
		mux.Handle(consts.PathMCP, d.MCP.Handler(func(h http.Handler) http.Handler { return limit(userRule, h) }))
	}

	// Export and import
	mux.Handle("GET /api/export", auth(d.Export.JSON))
	mux.Handle("GET /api/export/vault", auth(d.Export.Vault))
	mux.Handle("POST /api/import/vault", auth(d.Export.ImportVault))

	// Everything but the health check is also limited per IP.
	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		response.New(http.StatusOK).WithMessage(consts.MsgOK).Write(w)
	})
	root.Handle("/", limit(ipRule, mux))

	return logRequests(d.Log, root)
}
