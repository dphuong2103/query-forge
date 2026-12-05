package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/riverqueue/river"

	"github.com/orca/query-forge/internal/automation"
	"github.com/orca/query-forge/internal/clirunner"
	"github.com/orca/query-forge/internal/config"
	"github.com/orca/query-forge/internal/db"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/discovery"
	"github.com/orca/query-forge/internal/handoff"
	"github.com/orca/query-forge/internal/jobs"
	"github.com/orca/query-forge/internal/observability"
	"github.com/orca/query-forge/internal/pipeline"
	"github.com/orca/query-forge/internal/publishing"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "worker fatal error: %v\n", err)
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

	workers := river.NewWorkers()
	river.AddWorker(workers, &jobs.PingWorker{Logger: logger})

	queries := sqlc.New(pool)
	discoverySvc := discovery.NewService(pool, queries, nil, nil, logger)
	discoverySvc.RegisterWorkers(workers)
	pipelineSvc := pipeline.NewService(pool, queries, nil, nil, nil, logger)
	pipelineSvc.RegisterWorkers(workers)
	publishingSvc := publishing.NewService(pool, queries, logger)
	publishingSvc.RegisterWorkers(workers)
	handoffSvc := handoff.NewService(pool, queries, nil, nil, logger)
	cliRunnerSvc := clirunner.NewService(pool, handoffSvc, clirunner.CLIHomeDir(), logger)
	cliRunnerSvc.SetAutoPublisher(publishingSvc)
	automationSvc := automation.NewService(pool, queries, discoverySvc, cliRunnerSvc, publishingSvc, logger)
	automationSvc.RegisterWorkers(workers)

	periodicJobs := []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(1*time.Minute),
			func() (river.JobArgs, *river.InsertOpts) {
				return publishing.ProcessScheduledArgs{}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(1*time.Minute),
			func() (river.JobArgs, *river.InsertOpts) {
				return automation.ScheduleTickArgs{}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: false},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(1*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) {
				return discovery.PurgeExpiredRawArgs{}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: true},
		),
	}

	client, err := jobs.NewClient(pool, workers, cfg.WorkerConcurrency, logger, periodicJobs...)
	if err != nil {
		return err
	}

	if err := client.Start(ctx); err != nil {
		return fmt.Errorf("start river client: %w", err)
	}
	logger.Info("worker_started", "concurrency", cfg.WorkerConcurrency)

	<-ctx.Done()
	logger.Info("worker_shutting_down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := client.Stop(shutdownCtx); err != nil {
		return fmt.Errorf("stop river client: %w", err)
	}
	logger.Info("worker_stopped")
	return nil
}
