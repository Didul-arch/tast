package consts

import "time"

// Server timeouts.
const (
	ReadHeaderTimeout = 5 * time.Second
	ReadTimeout       = 30 * time.Second
	WriteTimeout      = 30 * time.Second
	IdleTimeout       = 60 * time.Second
	ShutdownTimeout   = 10 * time.Second
	FileTransferTime  = 5 * time.Minute // an upload or download of one file may take this long
	DBConnectTimeout  = 10 * time.Second
	HTTPClientTimeout = 10 * time.Second
)

// Request limits and paging.
const (
	MaxBodyBytes     = 1 << 20 // 1 MiB
	DefaultPage      = 1
	DefaultPageLimit = 50
	MaxPageLimit     = 200
)

// Sessions and sign-in.
const (
	SessionTTL        = 30 * 24 * time.Hour
	SessionTokenBytes = 32
	OAuthStateTTL     = 10 * time.Minute
	APITokenTTL       = 365 * 24 * time.Hour // personal access tokens for MCP
	APITokenPrefix    = "tast_"
	MaxAPITokens      = 10
	PathMCP           = "/mcp"
	CookieSession     = "tast_session"
	CookieOAuthState  = "tast_oauth_state"
	CookieOAuthNext   = "tast_oauth_next"
	CookiePathRoot    = "/"
	CookiePathAuth    = "/auth"
	DefaultRedirect   = "/"
)

// Google OAuth.
const (
	GoogleUserInfoURL = "https://openidconnect.googleapis.com/v1/userinfo"
	ScopeOpenID       = "openid"
	ScopeEmail        = "email"
	ScopeProfile      = "profile"
)

// Headers and content types.
const (
	// HeaderDevUserID is read only when APP_ENV=dev.
	HeaderDevUserID          = "X-User-ID"
	HeaderContentType        = "Content-Type"
	HeaderContentDisposition = "Content-Disposition"
	ContentTypeJSON          = "application/json"
	ContentTypeZip           = "application/zip"
	HeaderNoSniff            = "X-Content-Type-Options"
	HeaderCacheControl       = "Cache-Control"
	HeaderContentLength      = "Content-Length"
)

// Path, query and form parameter names.
const (
	PathID     = "id"
	PathUserID = "userID"
	PathToken  = "token"

	QueryPage  = "page"
	QueryLimit = "limit"
	QueryQ     = "q"
	QueryDate  = "date"
	QueryNext  = "next"
	QueryState = "state"
	QueryCode  = "code"

	FormFile   = "file"
	FormTarget = "target"
	FormPath   = "path" // one per file, its path inside the vault folder (multipart drops folders)
)

// UUIDPattern matches a canonical UUID; path IDs are checked against it.
const UUIDPattern = `^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`
