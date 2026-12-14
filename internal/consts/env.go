package consts

// Environment variable names.
const (
	EnvAppEnv             = "APP_ENV"
	EnvHTTPAddr           = "HTTP_ADDR"
	EnvDatabaseURL        = "DATABASE_URL"
	EnvGoogleClientID     = "GOOGLE_CLIENT_ID"
	EnvGoogleClientSecret = "GOOGLE_CLIENT_SECRET"
	EnvGoogleRedirectURL  = "GOOGLE_REDIRECT_URL"
)

// App environments and defaults.
const (
	AppEnvDev  = "dev"
	AppEnvProd = "prod"

	DefaultAppEnv   = AppEnvProd
	DefaultHTTPAddr = ":8080"
)

const (
	EnvRedisURL   = "REDIS_URL"
	EnvTrustProxy = "TRUST_PROXY" // "true" when only the web server can reach the API
)
