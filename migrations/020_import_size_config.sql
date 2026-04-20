-- Migration 020: Configurable import file size
-- Adds platform.import.max_file_size_mb to site_configs (global default).
-- Per-plan override is stored in creator_plans.features JSON as max_import_size_mb.
-- No schema changes needed — creator_plans.features is already a JSON column.

INSERT INTO site_configs (config_key, config_value, value_type, description)
VALUES (
  'platform.import.max_file_size_mb',
  '50',
  'int',
  'Import tool: max upload file size in MB. 0 = platform default. Per-plan override via creator_plans.features.max_import_size_mb (-1 = unlimited, N = MB cap).'
)
ON DUPLICATE KEY UPDATE config_value = VALUES(config_value);
