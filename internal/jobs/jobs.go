package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

const DefaultQueue = river.QueueDefault

type PingArgs struct {
	Message        string `json:"message"`
	FailUntilTry   int    `json:"fail_until_try,omitempty"`
	AlwaysFail     bool   `json:"always_fail,omitempty"`
}

func (PingArgs) Kind() string { return "platform.ping" }

func (PingArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue:       DefaultQueue,
		MaxAttempts: 3,
	}
}

type PingWorker struct {
	river.WorkerDefaults[PingArgs]
	Logger    *slog.Logger
	OnSuccess func(args PingArgs)
	Processed atomic.Int64
}

func (w *PingWorker) Work(ctx context.Context, job *river.Job[PingArgs]) error {
	if job.Args.AlwaysFail || (job.Args.FailUntilTry > 0 && job.Attempt < job.Args.FailUntilTry) {
		return fmt.Errorf("simulated retryable error on attempt %d", job.Attempt)
	}
	w.Processed.Add(1)
	if w.Logger != nil {
		w.Logger.Info("river_ping_executed", "job_id", job.ID, "attempt", job.Attempt, "message", job.Args.Message)
	}
	if w.OnSuccess != nil {
		w.OnSuccess(job.Args)
	}
	return nil
}

func Migrate(ctx context.Context, pool *pgxpool.Pool, direction rivermigrate.Direction) error {
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return fmt.Errorf("create river migrator: %w", err)
	}
	_, err = migrator.Migrate(ctx, direction, &rivermigrate.MigrateOpts{})
	if err != nil {
		return fmt.Errorf("run river migration (%s): %w", direction, err)
	}
	return nil
}

func NewClient(pool *pgxpool.Pool, workers *river.Workers, concurrency int, logger *slog.Logger, periodicJobs ...*river.PeriodicJob) (*river.Client[pgx.Tx], error) {
	if pool == nil {
		return nil, errors.New("pool is required")
	}
	cfg := &river.Config{
		Logger:       logger,
		JobTimeout:   5 * time.Minute,
		PeriodicJobs: periodicJobs,
	}
	if workers != nil {
		if concurrency <= 0 {
			concurrency = 10
		}
		cfg.Workers = workers
		cfg.Queues = map[string]river.QueueConfig{
			DefaultQueue: {MaxWorkers: concurrency},
		}
	}
	client, err := river.NewClient(riverpgxv5.New(pool), cfg)
	if err != nil {
		return nil, fmt.Errorf("create river client: %w", err)
	}
	return client, nil
}
