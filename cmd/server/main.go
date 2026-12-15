package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"

	"tast/internal/config"
	"tast/internal/consts"
	"tast/internal/database"
	"tast/internal/handler"
	"tast/internal/providers/google"
	"tast/internal/providers/markdown"
	"tast/internal/providers/ratelimit"
	"tast/internal/providers/storage"
	"tast/internal/repositories"
	"tast/internal/ucase"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Local runs read .env; missing is fine (Docker passes real env vars). Shell vars win.
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := database.Migrate(ctx, pool); err != nil {
		return err
	}

	rdb, err := database.ConnectRedis(ctx, cfg.RedisURL)
	if err != nil {
		return err
	}
	defer rdb.Close()

	// Wiring: plain constructor injection, inside out: repositories → use cases → handlers.
	db := repositories.NewDB(pool)
	users := repositories.NewUserRepo(db)
	sessions := repositories.NewSessionRepo(db)
	projects := repositories.NewProjectRepo(db)
	members := repositories.NewMemberRepo(db)
	tasks := repositories.NewTaskRepo(db)
	notes := repositories.NewNoteRepo(db)
	activity := repositories.NewActivityRepo(db)
	views := repositories.NewViewRepo(db)
	statuses := repositories.NewStatusRepo(db)
	notifications := repositories.NewNotificationRepo(db)
	files := repositories.NewFileRepo(db)
	tokens := repositories.NewTokenRepo(db)

	var objects ucase.ObjectStore = storage.NewDisk(cfg.FilesDir)
	if cfg.S3Enabled() {
		s3, err := storage.NewS3(cfg.S3Endpoint, cfg.S3Region, cfg.S3Bucket, cfg.S3AccessKey, cfg.S3SecretKey)
		if err != nil {
			return err
		}
		objects = s3
	}

	var idp ucase.IdentityProvider
	if cfg.GoogleEnabled() {
		idp = google.New(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRedirectURL)
	}

	authUcase := ucase.NewAuthUcase(users, sessions, idp)
	fileUcase := ucase.NewFileUcase(db, files, members, activity, objects, log)
	projectUcase := ucase.NewProjectUcase(db, projects, members, tasks, statuses, activity, notifications, files, fileUcase)
	taskUcase := ucase.NewTaskUcase(db, tasks, members, statuses, activity, notifications)
	noteUcase := ucase.NewNoteUcase(db, notes, members, activity, notifications, markdown.New())
	viewUcase := ucase.NewViewUcase(views, members, activity, notifications)
	tokenUcase := ucase.NewTokenUcase(tokens)
	exportUcase := ucase.NewExportUcase(db, users, projects, members, tasks, notes, statuses, activity)

	router := handler.NewRouter(handler.Deps{
		Log:           log,
		DevAuth:       cfg.IsDev(),
		TrustProxy:    cfg.TrustProxy,
		SignInEnabled: authUcase.SignInEnabled(),
		Auth:          handler.NewAuthHandler(log, authUcase, !cfg.IsDev()),
		Sessions:      authUcase,
		RateLimiter:   ratelimit.New(rdb),
		Projects:      handler.NewProjectHandler(log, projectUcase),
		Tasks:         handler.NewTaskHandler(log, taskUcase),
		Notes:         handler.NewNoteHandler(log, noteUcase),
		Views:         handler.NewViewHandler(log, viewUcase),
		Export:        handler.NewExportHandler(log, exportUcase),
		Files:         handler.NewFileHandler(log, fileUcase),
		Tokens:        handler.NewTokenHandler(log, tokenUcase),
		MCP:           handler.NewMCPHandler(log, tokenUcase, projectUcase, taskUcase, noteUcase, fileUcase, viewUcase),
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: consts.ReadHeaderTimeout,
		ReadTimeout:       consts.ReadTimeout,
		WriteTimeout:      consts.WriteTimeout,
		IdleTimeout:       consts.IdleTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.HTTPAddr, "env", cfg.AppEnv)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), consts.ShutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
