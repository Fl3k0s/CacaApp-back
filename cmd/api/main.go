package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cacapp/backend/internal/config"
	"github.com/cacapp/backend/internal/database"
	"github.com/cacapp/backend/internal/handler"
	"github.com/cacapp/backend/internal/repository"
	"github.com/cacapp/backend/internal/service"
)

func main() {
	migrateOnly := flag.Bool("migrate-only", false, "run SQL migrations and exit")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	logger := newLogger(cfg.AppEnv)

	if cfg.AutoMigrate || *migrateOnly {
		logger.Info("running database migrations")
		if err := database.RunMigrations(cfg.DatabaseURL); err != nil {
			logger.Error("failed to run migrations", "error", err)
			os.Exit(1)
		}
		logger.Info("database migrations applied successfully")
		if *migrateOnly {
			return
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := database.NewPool(ctx, cfg)
	if err != nil {
		logger.Error("failed to connect to PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	// Repositories
	userRepo := repository.NewUserRepository(pool)
	authRepo := repository.NewAuthRepository(pool)
	promptRepo := repository.NewPromptRepository(pool)
	postRepo := repository.NewPostRepository(pool)
	friendRepo := repository.NewFriendRepository(pool)
	modRepo := repository.NewModerationRepository(pool)

	// Security & Services
	hasher := service.NewPasswordHasher(service.DefaultArgon2Params)
	tokenManager := service.NewTokenManager(cfg.JWTSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL)

	authSvc := service.NewAuthService(userRepo, authRepo, hasher, tokenManager)
	postSvc := service.NewPostService(postRepo, promptRepo)
	userSvc := service.NewUserService(userRepo, postRepo, friendRepo, modRepo)
	friendSvc := service.NewFriendService(friendRepo, userRepo, modRepo)
	modSvc := service.NewModerationService(modRepo, postRepo, userRepo)

	// HTTP Handlers & Router
	router := handler.NewRouter(ctx, handler.RouterDeps{
		Logger:             logger,
		Tokens:             tokenManager,
		CORSAllowedOrigins: cfg.CORSAllowedOrigins,
		AuthHandler:        handler.NewAuthHandler(authSvc, logger),
		PostHandler:        handler.NewPostHandler(postSvc, logger),
		UserHandler:        handler.NewUserHandler(userSvc, logger),
		FriendHandler:      handler.NewFriendHandler(friendSvc, logger),
		ModerationHandler:  handler.NewModerationHandler(modSvc, logger),
		HealthCheck: func(hcCtx context.Context) error {
			pingCtx, cancel := context.WithTimeout(hcCtx, 2*time.Second)
			defer cancel()
			return pool.Ping(pingCtx)
		},
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting Cacapp API server", "port", cfg.Port, "env", cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutting down gracefully")
	case err := <-errCh:
		logger.Error("server error", "error", err)
		os.Exit(1)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("server stopped cleanly")
}

func newLogger(appEnv string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: slog.LevelInfo}
	if appEnv == "production" {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	opts.Level = slog.LevelDebug
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}
