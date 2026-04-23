-- ─────────────────────────────────────────────────────────────────────────────
-- 023_cleanup_theme_engine_format.sql
-- Remove noise columns from theme_marketplace now that only Go templates are
-- supported. engine_type defaults to 'go' and is no longer surfaced in the API.
-- source_format (native/hugo/ghost distinction) is dropped entirely.
-- ─────────────────────────────────────────────────────────────────────────────

-- 1. Fix engine_type: default 'go', keep column for future-proofing but stop
--    exposing it in the API response.
ALTER TABLE theme_marketplace
    MODIFY COLUMN engine_type VARCHAR(20) NOT NULL DEFAULT 'go';

UPDATE theme_marketplace SET engine_type = 'go' WHERE engine_type != 'go';

-- 2. Drop source_format — the native/hugo/ghost distinction is no longer used.
ALTER TABLE theme_marketplace
    DROP COLUMN IF EXISTS source_format;
