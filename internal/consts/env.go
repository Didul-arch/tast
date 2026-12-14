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

// File storage: S3-compatible object storage. Without a bucket, dev keeps files on disk in FILES_DIR.
const (
	EnvS3Endpoint   = "S3_ENDPOINT"
	EnvS3Region     = "S3_REGION"
	EnvS3Bucket     = "S3_BUCKET"
	EnvS3AccessKey  = "S3_ACCESS_KEY"
	EnvS3SecretKey  = "S3_SECRET_KEY"
	EnvFilesDir     = "FILES_DIR"
	DefaultS3Region = "garage"
	DefaultFilesDir = "data/files"
)
