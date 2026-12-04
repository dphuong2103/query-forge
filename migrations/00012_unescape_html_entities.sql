-- +goose Up
-- +goose StatementBegin

CREATE OR REPLACE FUNCTION pg_temp.unescape_html_entities(input TEXT) RETURNS TEXT AS $$
DECLARE
    res TEXT := COALESCE(input, '');
BEGIN
    IF res = '' THEN
        RETURN res;
    END IF;
    -- Run twice to catch rare double-encoded entities (e.g. &amp;quot;).
    FOR i IN 1..2 LOOP
        res := replace(res, '&quot;', '"');
        res := replace(res, '&#39;', '''');
        res := replace(res, '&#x27;', '''');
        res := replace(res, '&apos;', '''');
        res := replace(res, '&lt;', '<');
        res := replace(res, '&gt;', '>');
        res := replace(res, '&nbsp;', ' ');
        res := replace(res, '&amp;', '&');
    END LOOP;
    RETURN res;
END;
$$ LANGUAGE plpgsql;

UPDATE raw_items
SET title = pg_temp.unescape_html_entities(title),
    excerpt_sanitized = pg_temp.unescape_html_entities(excerpt_sanitized)
WHERE title ~ '&(amp|quot|#39|#x27|apos|lt|gt|nbsp);'
   OR excerpt_sanitized ~ '&(amp|quot|#39|#x27|apos|lt|gt|nbsp);';

UPDATE topics
SET original_question = pg_temp.unescape_html_entities(original_question),
    canonical_query_vi = pg_temp.unescape_html_entities(canonical_query_vi),
    updated_at = NOW()
WHERE original_question ~ '&(amp|quot|#39|#x27|apos|lt|gt|nbsp);'
   OR canonical_query_vi ~ '&(amp|quot|#39|#x27|apos|lt|gt|nbsp);';

UPDATE research_reports
SET summary = pg_temp.unescape_html_entities(summary),
    updated_at = NOW()
WHERE summary ~ '&(amp|quot|#39|#x27|apos|lt|gt|nbsp);';

UPDATE articles
SET title = pg_temp.unescape_html_entities(title),
    meta_title = pg_temp.unescape_html_entities(meta_title),
    meta_description = pg_temp.unescape_html_entities(meta_description),
    direct_answer = pg_temp.unescape_html_entities(direct_answer),
    updated_at = NOW()
WHERE title ~ '&(amp|quot|#39|#x27|apos|lt|gt|nbsp);'
   OR meta_title ~ '&(amp|quot|#39|#x27|apos|lt|gt|nbsp);'
   OR meta_description ~ '&(amp|quot|#39|#x27|apos|lt|gt|nbsp);'
   OR direct_answer ~ '&(amp|quot|#39|#x27|apos|lt|gt|nbsp);';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Data normalization migration; no-op on down.
SELECT 1;
-- +goose StatementEnd
