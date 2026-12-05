package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/orca/query-forge/internal/analytics"
	"github.com/orca/query-forge/internal/auth"
	"github.com/orca/query-forge/internal/automation"
	"github.com/orca/query-forge/internal/clirunner"
	"github.com/orca/query-forge/internal/config"
	"github.com/orca/query-forge/internal/db"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/discovery"
	"github.com/orca/query-forge/internal/handoff"
	"github.com/orca/query-forge/internal/httpserver"
	"github.com/orca/query-forge/internal/jobs"
	"github.com/orca/query-forge/internal/media"
	"github.com/orca/query-forge/internal/observability"
	"github.com/orca/query-forge/internal/pipeline"
	"github.com/orca/query-forge/internal/publishing"
	"github.com/orca/query-forge/internal/site"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "api fatal error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := observability.NewLogger(cfg.LogLevel, os.Stdout)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.OpenPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	queries := sqlc.New(pool)
	riverClient, err := jobs.NewClient(pool, nil, 0, logger)
	if err != nil {
		return err
	}
	authSvc := auth.NewService(queries, cfg.SessionCookieName, cfg.CookieSecure, cfg.SessionTTL, logger)
	siteHandler := site.NewHandler(queries)
	discoverySvc := discovery.NewService(pool, queries, riverClient, nil, logger)
	pipelineSvc := pipeline.NewService(pool, queries, riverClient, nil, nil, logger)
	handoffSvc := handoff.NewService(pool, queries, nil, nil, logger)
	pipelineSvc.SetHandoffCreator(handoffSvc)
	publishingSvc := publishing.NewService(pool, queries, logger)
	analyticsSvc := analytics.NewService(pool, queries)
	mediaStore, err := media.NewStorage(media.ConfigFromEnv())
	if err != nil {
		return fmt.Errorf("init media storage: %w", err)
	}
	mediaSvc := media.NewService(queries, mediaStore, logger)
	cliRunnerSvc := clirunner.NewService(pool, handoffSvc, clirunner.CLIHomeDir(), logger)
	cliRunnerSvc.SetMediaService(mediaSvc)
	cliRunnerSvc.SetAutoPublisher(publishingSvc)
	pipelineSvc.SetRevalidator(publishingSvc)
	discoverySvc.SetClusterClassifier(cliRunnerSvc)
	pipelineSvc.SetAutoCLIRunner(cliRunnerSvc)
	handoffSvc.SetAutoCLIRunner(cliRunnerSvc)
	automationSvc := automation.NewService(pool, queries, discoverySvc, cliRunnerSvc, publishingSvc, logger)

	router := httpserver.NewRouter(httpserver.Dependencies{
		Logger:            logger,
		DB:                pool,
		AuthService:       authSvc,
		SiteHandler:       siteHandler,
		DiscoveryService:  discoverySvc,
		PipelineService:   pipelineSvc,
		HandoffService:    handoffSvc,
		PublishingService: publishingSvc,
		AnalyticsService:  analyticsSvc,
		MediaService:      mediaSvc,
		CLIRunnerService:  cliRunnerSvc,
		AutomationService: automationSvc,
	})

	srv := &http.Server{
		Addr:              cfg.APIAddr,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api_listening", "addr", cfg.APIAddr, "env", cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Info("api_shutting_down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown api server: %w", err)
		}
		logger.Info("api_stopped")
		return nil
	}
}
