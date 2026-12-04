package jobs

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/riverqueue/river/rivertype"

	"github.com/orca/query-forge/internal/db"
)

func openTestPool(t *testing.T) *dbPoolWrapper {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.OpenPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	if err := Migrate(ctx, pool, rivermigrate.DirectionUp); err != nil {
		pool.Close()
		t.Fatalf("river migrate: %v", err)
	}
	t.Cleanup(pool.Close)
	return &dbPoolWrapper{pool: pool}
}

type dbPoolWrapper struct {
	pool interface {
		Begin(ctx context.Context) (pgx.Tx, error)
		Close()
	}
}

func TestRiverDurableExecutionRollbackAndRetries(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.OpenPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	if err := Migrate(ctx, pool, rivermigrate.DirectionUp); err != nil {
		t.Fatalf("river migrate: %v", err)
	}

	// 1. Insert-only client enqueues job while no worker is running (durable across worker start).
	insertClient, err := NewClient(pool, nil, 0, nil)
	if err != nil {
		t.Fatalf("new insert client: %v", err)
	}

	durableRes, err := insertClient.Insert(ctx, PingArgs{Message: "durable-job"}, nil)
	if err != nil {
		t.Fatalf("insert durable job: %v", err)
	}

	// 2. Transactional enqueue rollback leaves no job in river_job.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	rolledRes, err := insertClient.InsertTx(ctx, tx, PingArgs{Message: "rolled-back"}, nil)
	if err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("insert tx job: %v", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatalf("rollback tx: %v", err)
	}

	var count int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM river_job WHERE id = $1", rolledRes.Job.ID).Scan(&count); err != nil {
		t.Fatalf("check rolled-back job: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected rolled-back job not to exist, got count=%d", count)
	}

	// 3. Enqueue a job with MaxAttempts=1 that always fails -> discarded.
	failRes, err := insertClient.Insert(ctx, PingArgs{Message: "always-fail", AlwaysFail: true}, &river.InsertOpts{
		MaxAttempts: 1,
	})
	if err != nil {
		t.Fatalf("insert failing job: %v", err)
	}

	// Start worker after jobs were enqueued.
	workers := river.NewWorkers()
	pw := &PingWorker{}
	river.AddWorker(workers, pw)

	workerClient, err := NewClient(pool, workers, 4, nil)
	if err != nil {
		t.Fatalf("new worker client: %v", err)
	}
	if err := workerClient.Start(ctx); err != nil {
		t.Fatalf("start worker client: %v", err)
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = workerClient.Stop(stopCtx)
	}()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var durableState, failState rivertype.JobState
		err1 := pool.QueryRow(ctx, "SELECT state FROM river_job WHERE id = $1", durableRes.Job.ID).Scan(&durableState)
		err2 := pool.QueryRow(ctx, "SELECT state FROM river_job WHERE id = $1", failRes.Job.ID).Scan(&failState)
		if err1 == nil && err2 == nil && durableState == rivertype.JobStateCompleted && failState == rivertype.JobStateDiscarded {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for durable job completion and failing job discard")
}
