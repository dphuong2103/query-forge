-- +goose Up
-- Daily automation pipeline: scheduler config, ramp/quota/backpressure, kill switch,
-- idempotent run logs, source content hashing for weekly refresh, topic triage & 410 reject mode.

CREATE TABLE IF NOT EXISTS automation_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    timezone TEXT NOT NULL DEFAULT 'Asia/Ho_Chi_Minh',
    launch_date DATE NOT NULL DEFAULT CURRENT_DATE,

    -- Daily schedule (HH:MM in Asia/Ho_Chi_Minh)
    collect_time TEXT NOT NULL DEFAULT '01:00',
    normalize_time TEXT NOT NULL DEFAULT '02:00',
    score_time TEXT NOT NULL DEFAULT '03:00',
    draft_time TEXT NOT NULL DEFAULT '04:00',
    refresh_weekday SMALLINT NOT NULL DEFAULT 0 CHECK (refresh_weekday BETWEEN 0 AND 6),
    refresh_time TEXT NOT NULL DEFAULT '05:00',

    -- Topic selection & dedupe thresholds
    score_daily_limit INTEGER NOT NULL DEFAULT 30,
    eligible_score_min INTEGER NOT NULL DEFAULT 75,
    backlog_score_min INTEGER NOT NULL DEFAULT 60,
    dedupe_similarity_threshold DOUBLE PRECISION NOT NULL DEFAULT 0.85,
    high_score_ratio_pct INTEGER NOT NULL DEFAULT 70,
    cluster_balance_until_day INTEGER NOT NULL DEFAULT 60,
    cluster_weekly_min_articles INTEGER NOT NULL DEFAULT 1,

    -- Quota, ramp & backpressure
    ramp_initial_days INTEGER NOT NULL DEFAULT 14,
    ramp_initial_quota INTEGER NOT NULL DEFAULT 1,
    ramp_step2_quota INTEGER NOT NULL DEFAULT 2,
    ramp_max_qa_flag_rate_pct DOUBLE PRECISION NOT NULL DEFAULT 20.0,
    ramp_max_pending_review INTEGER NOT NULL DEFAULT 3,
    hard_daily_cap INTEGER NOT NULL DEFAULT 3,
    backpressure_pending_limit INTEGER NOT NULL DEFAULT 5,
    stale_update_reserved_slots INTEGER NOT NULL DEFAULT 1,
    max_owner_rewrites INTEGER NOT NULL DEFAULT 2,

    -- Kill switch thresholds & state
    ks_qa_flag_rate_7d_pct DOUBLE PRECISION NOT NULL DEFAULT 30.0,
    ks_indexed_drop_wow_pct DOUBLE PRECISION NOT NULL DEFAULT 20.0,
    ks_monthly_ai_cap_usd DOUBLE PRECISION NOT NULL DEFAULT 50.0,
    ks_monthly_serp_cap_usd DOUBLE PRECISION NOT NULL DEFAULT 25.0,
    ks_source_fetch_fail_pct DOUBLE PRECISION NOT NULL DEFAULT 20.0,
    ks_error_reports_7d_max INTEGER NOT NULL DEFAULT 3,

    paused BOOLEAN NOT NULL DEFAULT FALSE,
    pause_reason TEXT NOT NULL DEFAULT '',
    paused_at TIMESTAMPTZ,
    paused_by TEXT NOT NULL DEFAULT '',

    gsc_manual_action BOOLEAN NOT NULL DEFAULT FALSE,
    gsc_manual_action_note TEXT NOT NULL DEFAULT '',
    gsc_indexed_curr_week INTEGER NOT NULL DEFAULT 0,
    gsc_indexed_prev_week INTEGER NOT NULL DEFAULT 0,

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO automation_settings (id) VALUES (1) ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS automation_settings_changelog (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    changed_by UUID REFERENCES admin_users(id) ON DELETE SET NULL,
    changed_by_name TEXT NOT NULL DEFAULT 'System',
    action TEXT NOT NULL DEFAULT 'update_settings',
    reason TEXT NOT NULL DEFAULT '',
    diff_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_automation_settings_changelog_created
    ON automation_settings_changelog (created_at DESC);

CREATE TABLE IF NOT EXISTS automation_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_date_vn TEXT NOT NULL, -- YYYY-MM-DD in Asia/Ho_Chi_Minh
    stage TEXT NOT NULL CHECK (stage IN ('collect', 'normalize', 'score', 'draft', 'refresh', 'full_dry_run')),
    dry_run BOOLEAN NOT NULL DEFAULT FALSE,
    status TEXT NOT NULL DEFAULT 'running'
        CHECK (status IN ('running', 'completed', 'skipped_paused', 'skipped_backpressure', 'failed')),
    attempts SMALLINT NOT NULL DEFAULT 1,
    items_processed INTEGER NOT NULL DEFAULT 0,
    items_succeeded INTEGER NOT NULL DEFAULT 0,
    items_failed INTEGER NOT NULL DEFAULT 0,
    cost_usd DOUBLE PRECISION NOT NULL DEFAULT 0,
    summary_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    log_output TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_automation_runs_created
    ON automation_runs (created_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS idx_automation_runs_idempotent
    ON automation_runs (run_date_vn, stage)
    WHERE dry_run = FALSE AND status = 'completed';

CREATE TABLE IF NOT EXISTS source_snapshots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    url TEXT NOT NULL UNIQUE,
    content_hash TEXT NOT NULL DEFAULT '',
    normalized_length INTEGER NOT NULL DEFAULT 0,
    last_status_code INTEGER NOT NULL DEFAULT 0,
    last_checked_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_changed_at TIMESTAMPTZ,
    last_error TEXT NOT NULL DEFAULT ''
);

ALTER TABLE topics
    ADD COLUMN IF NOT EXISTS pinned BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS skipped BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS blocked BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS update_target_article_id UUID REFERENCES articles(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS similarity_score DOUBLE PRECISION NOT NULL DEFAULT 0;

ALTER TABLE articles
    ADD COLUMN IF NOT EXISTS needs_refresh BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS refresh_reason TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS owner_rewrite_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS rejected_mode TEXT NOT NULL DEFAULT ''
        CHECK (rejected_mode IN ('', 'gone_410', 'keep_noindex'));

-- +goose Down
ALTER TABLE articles
    DROP COLUMN IF EXISTS rejected_mode,
    DROP COLUMN IF EXISTS owner_rewrite_count,
    DROP COLUMN IF EXISTS refresh_reason,
    DROP COLUMN IF EXISTS needs_refresh;

ALTER TABLE topics
    DROP COLUMN IF EXISTS similarity_score,
    DROP COLUMN IF EXISTS update_target_article_id,
    DROP COLUMN IF EXISTS blocked,
    DROP COLUMN IF EXISTS skipped,
    DROP COLUMN IF EXISTS pinned;

DROP TABLE IF EXISTS source_snapshots;
DROP TABLE IF EXISTS automation_runs;
DROP TABLE IF EXISTS automation_settings_changelog;
DROP TABLE IF EXISTS automation_settings;
