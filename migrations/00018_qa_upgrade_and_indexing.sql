-- +goose Up
-- Upgrade QA pipeline (cross-vendor QA, claim-level verification, recommendation flags)
-- and honest indexing lifecycle (auto-publish as noindex; switch to index after 3-claim approval;
-- revert to noindex on reader error reports).

ALTER TABLE cli_loop_config
    ADD COLUMN IF NOT EXISTS qa_provider_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS qa_model TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS enforce_cross_vendor_qa BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS auto_publish_noindex BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE articles
    ADD COLUMN IF NOT EXISTS draft_provider TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS draft_model TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS qa_provider TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS qa_model TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS claim_map_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS qa_flags_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS human_claim_checks_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS index_status TEXT NOT NULL DEFAULT 'noindex'
        CHECK (index_status IN ('noindex', 'index'));

-- Remove fabricated personal author defaults in favor of honest editorial organization byline.
ALTER TABLE articles
    ALTER COLUMN author_name SET DEFAULT 'Ban biên tập Hỏi Đúng Chỗ';

UPDATE articles
SET author_name = 'Ban biên tập Hỏi Đúng Chỗ'
WHERE author_name IN ('', 'Minh Hoàng', 'Lan Anh');

-- +goose Down
ALTER TABLE articles
    DROP COLUMN IF EXISTS index_status,
    DROP COLUMN IF EXISTS human_claim_checks_json,
    DROP COLUMN IF EXISTS qa_flags_json,
    DROP COLUMN IF EXISTS claim_map_json,
    DROP COLUMN IF EXISTS qa_model,
    DROP COLUMN IF EXISTS qa_provider,
    DROP COLUMN IF EXISTS draft_model,
    DROP COLUMN IF EXISTS draft_provider;

ALTER TABLE cli_loop_config
    DROP COLUMN IF EXISTS auto_publish_noindex,
    DROP COLUMN IF EXISTS enforce_cross_vendor_qa,
    DROP COLUMN IF EXISTS qa_model,
    DROP COLUMN IF EXISTS qa_provider_id;
