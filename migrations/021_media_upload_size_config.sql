-- Migration 021: Configurable media upload file size
-- Adds platform.media.max_upload_size_mb to site_configs (global default)
-- and max_media_size_mb feature key to creator_plans (per-plan override).
-- No schema changes — creator_plans.features is already a JSON column.
--
-- Resolution order (highest → lowest priority):
--   1. creator_plans.features.max_media_size_mb  (-1=unlimited, N=MB cap, 0=inherit)
--   2. site_configs key 'platform.media.max_upload_size_mb'
--   3. compile-time default (10 MB)
--
-- Applies to: media library uploads + markdown editor image uploads.

-- 1. Seed global default (10 MB, matching the previous hardcoded limit).
INSERT INTO site_configs (config_key, config_value, value_type, description)
VALUES (
  'platform.media.max_upload_size_mb',
  '10',
  'int',
  'Media library and editor image upload max size in MB. Per-plan override via creator_plans.features.max_media_size_mb (-1 = unlimited, N = explicit MB cap, 0 = inherit this value).'
)
ON DUPLICATE KEY UPDATE config_value = VALUES(config_value);

-- 2. Backfill all existing plans: add max_media_size_mb = 0 (inherit global default).
UPDATE creator_plans
SET features = JSON_SET(features, '$.max_media_size_mb', 0)
WHERE JSON_EXTRACT(features, '$.max_media_size_mb') IS NULL;
