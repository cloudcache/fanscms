-- Migration 039: Raise global media upload limit to 200 MB.
--
-- Applies to media library uploads, editor image uploads, and creator composer
-- media uploads when the creator plan inherits the platform default.

INSERT INTO site_configs (config_key, config_value, value_type, description)
VALUES (
  'platform.media.max_upload_size_mb',
  '200',
  'int',
  'Media library and editor upload max size in MB. Per-plan override via creator_plans.features.max_media_size_mb (-1 = unlimited, N = explicit MB cap, 0 = inherit this value).'
)
ON DUPLICATE KEY UPDATE
  config_value = VALUES(config_value),
  value_type = VALUES(value_type),
  description = VALUES(description);
