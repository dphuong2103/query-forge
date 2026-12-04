-- +goose Up
-- +goose StatementBegin
-- 1. Brand rename: Lời Giải -> Hỏi Đúng Chỗ (hoidungcho.com)
UPDATE sites
SET slug = 'hoi-dung-cho',
    name = 'Hỏi Đúng Chỗ',
    domain = 'hoidungcho.com',
    updated_at = now()
WHERE slug = 'loi-giai-vn';

UPDATE clusters
SET name = 'Tự động hoá',
    updated_at = now()
WHERE slug = 'tu-dong-hoa';

-- 2. Allow 'comment' as a discovery source platform so reader "Hỏi thêm" comments
--    enter the pipeline's question queue with source = 'comment'.
ALTER TABLE sources
    DROP CONSTRAINT IF EXISTS sources_platform_check;

ALTER TABLE sources
    ADD CONSTRAINT sources_platform_check
    CHECK (platform IN ('manual', 'dataforseo_vn', 'stackexchange', 'github', 'youtube', 'reddit', 'comment'));

-- 3. Add explicit author_name on articles for "Người viết: … · Người duyệt: …"
ALTER TABLE articles
    ADD COLUMN IF NOT EXISTS author_name TEXT NOT NULL DEFAULT 'Minh Hoàng';

-- 4. Self-built reader comments table (pending moderation by default, no third-party widgets)
CREATE TABLE IF NOT EXISTS article_comments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    article_id UUID NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
    parent_id UUID REFERENCES article_comments(id) ON DELETE CASCADE,
    comment_type TEXT NOT NULL DEFAULT 'question' CHECK (comment_type IN ('question', 'error_report')),
    is_editorial_reply BOOLEAN NOT NULL DEFAULT false,
    author_name TEXT NOT NULL,
    author_email TEXT NOT NULL DEFAULT '',
    body TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'spam')),
    updated_article BOOLEAN NOT NULL DEFAULT false,
    linked_topic_id UUID REFERENCES topics(id) ON DELETE SET NULL,
    linked_error_report_id UUID REFERENCES error_reports(id) ON DELETE SET NULL,
    ip_hash TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_article_comments_article_status
    ON article_comments(article_id, status, created_at ASC);

CREATE INDEX IF NOT EXISTS idx_article_comments_site_status
    ON article_comments(site_id, status, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_article_comments_ip_rate
    ON article_comments(ip_hash, created_at DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS article_comments;

ALTER TABLE articles
    DROP COLUMN IF EXISTS author_name;

ALTER TABLE sources
    DROP CONSTRAINT IF EXISTS sources_platform_check;

ALTER TABLE sources
    ADD CONSTRAINT sources_platform_check
    CHECK (platform IN ('manual', 'dataforseo_vn', 'stackexchange', 'github', 'youtube', 'reddit'));

UPDATE clusters
SET name = 'Tự động hóa văn phòng',
    updated_at = now()
WHERE slug = 'tu-dong-hoa';

UPDATE sites
SET slug = 'loi-giai-vn',
    name = 'Lời Giải',
    domain = '',
    updated_at = now()
WHERE slug = 'hoi-dung-cho';
-- +goose StatementEnd
