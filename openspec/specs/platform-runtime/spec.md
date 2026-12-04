# platform-runtime Specification

## Purpose

Defines the observable runtime, persistence, background job processing, health reporting, and local/production deployment behavior for the core QueryForge backend services.

## Requirements

### Requirement: Separate API and worker processes backed by a shared database
The system SHALL run the HTTP API server and the background job worker as separate processes backed by the same relational database as the single source of truth.

#### Scenario: API and worker start cleanly against migrated database
- **WHEN** database migrations have been applied and both the API and worker processes are started with valid configuration
- **THEN** both processes connect to the database, initialize without error, and begin serving HTTP requests and processing queued jobs respectively

#### Scenario: Graceful shutdown on termination signal
- **WHEN** either the API server or the worker process receives `SIGINT` or `SIGTERM`
- **THEN** the process stops accepting new work, drains in-flight requests or active jobs within a bounded shutdown timeout, closes database connections cleanly, and exits with status 0

### Requirement: Health and readiness endpoints
The API process SHALL expose unauthenticated liveness and readiness endpoints so deployment orchestrators and developers can verify service health.

#### Scenario: Liveness check responds while process is running
- **WHEN** a client sends `GET /healthz` to the API server
- **THEN** the server responds with HTTP `200` and a JSON payload indicating the service is alive

#### Scenario: Readiness check verifies database connectivity
- **WHEN** a client sends `GET /readyz` while the database is reachable
- **THEN** the server responds with HTTP `200` and reports database readiness as healthy

#### Scenario: Readiness check fails when database is unreachable
- **WHEN** a client sends `GET /readyz` while the database connection is unavailable
- **THEN** the server responds with HTTP `503` and reports the failed dependency without exposing database credentials

### Requirement: Idempotent schema migrations and seed data
Database schema changes SHALL be managed via versioned, forward-and-rollback migrations, and initial pilot seed data SHALL be idempotent across repeated runs.

#### Scenario: Running migrations twice produces no error
- **WHEN** the migration command is executed against an already up-to-date database
- **THEN** the command succeeds with exit status 0 and makes no schema modifications

#### Scenario: Running seed command twice does not duplicate records
- **WHEN** the seed command is executed multiple times against the same database
- **THEN** the default site, pilot clusters, and baseline system settings exist exactly once without duplicate-key errors

### Requirement: Transactional durable background job execution
The system SHALL enqueue background jobs durably in the database so that jobs survive worker restarts, support bounded retries with backoff, and can be enqueued atomically alongside application state changes.

#### Scenario: Job persists across worker restart
- **WHEN** a job is enqueued while the worker process is stopped and the worker is subsequently started
- **THEN** the worker claims and executes the persisted job exactly once to completion

#### Scenario: Transactional enqueue rolls back with failed state change
- **WHEN** a database transaction attempts to persist an application record and enqueue a follow-up job, and the transaction rolls back
- **THEN** neither the application record nor the queued job is persisted

#### Scenario: Failed job retries up to configured limit
- **WHEN** a background job returns a retryable error
- **THEN** the job is retried with backoff up to its maximum attempt count and marked failed/discarded once retries are exhausted

### Requirement: Safe loopback development bindings and configuration validation
All local development services MUST bind to `127.0.0.1` on allowed non-production ports, and processes MUST fail fast on startup if required configuration is missing or invalid.

#### Scenario: Missing required configuration prevents startup
- **WHEN** the API or worker starts without a required `DATABASE_URL` or session signing secret
- **THEN** the process logs a clear structured error message and exits non-zero before binding a listening socket

#### Scenario: Local development stack binds only to loopback
- **WHEN** the local development database, API server, and web server are started using the documented default configuration
- **THEN** each service listens exclusively on `127.0.0.1` on free, non-reserved ports (such as `5432`, `8080`, and `8000`)
