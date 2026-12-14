package config

import (
	"errors"
	"os"

	"tast/internal/consts"
)

type Config struct {
	AppEnv             string
	HTTPAddr           string
	DatabaseURL        string
	RedisURL           string
	TrustProxy         bool
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURL  string
	S3Endpoint         string
	S3Region           string
	S3Bucket           string
	S3AccessKey        string
	S3SecretKey        string
	FilesDir           string
}

func Load() (Config, error) {
	cfg := Config{
		AppEnv:             getenv(consts.EnvAppEnv, consts.DefaultAppEnv),
		HTTPAddr:           getenv(consts.EnvHTTPAddr, consts.DefaultHTTPAddr),
		DatabaseURL:        os.Getenv(consts.EnvDatabaseURL),
		RedisURL:           os.Getenv(consts.EnvRedisURL),
		TrustProxy:         os.Getenv(consts.EnvTrustProxy) == "true",
		GoogleClientID:     os.Getenv(consts.EnvGoogleClientID),
		GoogleClientSecret: os.Getenv(consts.EnvGoogleClientSecret),
		GoogleRedirectURL:  os.Getenv(consts.EnvGoogleRedirectURL),
		S3Endpoint:         os.Getenv(consts.EnvS3Endpoint),
		S3Region:           getenv(consts.EnvS3Region, consts.DefaultS3Region),
		S3Bucket:           os.Getenv(consts.EnvS3Bucket),
		S3AccessKey:        os.Getenv(consts.EnvS3AccessKey),
		S3SecretKey:        os.Getenv(consts.EnvS3SecretKey),
		FilesDir:           getenv(consts.EnvFilesDir, consts.DefaultFilesDir),
	}
	if cfg.DatabaseURL == "" {
		return cfg, errors.New(consts.EnvDatabaseURL + " is required")
	}
	if cfg.RedisURL == "" {
		return cfg, errors.New(consts.EnvRedisURL + " is required")
	}
	// Sign-in is optional in dev (the X-User-ID header works there), required everywhere else.
	if !cfg.IsDev() && !cfg.GoogleEnabled() {
		return cfg, errors.New(consts.EnvGoogleClientID + ", " + consts.EnvGoogleClientSecret + " and " +
			consts.EnvGoogleRedirectURL + " are required outside dev")
	}
	// Files go to object storage outside dev; local disk is only a dev convenience.
	if !cfg.IsDev() && !cfg.S3Enabled() {
		return cfg, errors.New(consts.EnvS3Endpoint + ", " + consts.EnvS3Bucket + ", " + consts.EnvS3AccessKey +
			" and " + consts.EnvS3SecretKey + " are required outside dev")
	}
	return cfg, nil
}

func (c Config) S3Enabled() bool {
	return c.S3Endpoint != "" && c.S3Bucket != "" && c.S3AccessKey != "" && c.S3SecretKey != ""
}

func (c Config) IsDev() bool { return c.AppEnv == consts.AppEnvDev }

func (c Config) GoogleEnabled() bool {
	return c.GoogleClientID != "" && c.GoogleClientSecret != "" && c.GoogleRedirectURL != ""
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
