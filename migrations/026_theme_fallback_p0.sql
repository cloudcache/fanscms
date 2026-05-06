-- 026_theme_fallback_p0.sql
-- ─────────────────────────────────────────────────────────────────────────────
-- Theme fallback architecture P0 — DB migration.
-- Reference: docs/theme-fallback-architecture.md
--
-- Adds:
--   1. contents.layout                          (Hugo front-matter layout slug)
--   2. contents.meta_json                       (theme-specific front matter)
--   3. build_jobs.diagnostics_json              (pre/post-build diagnostic report)
--   4. auto_generated_pages                     (lang-fallback stub tracking)
--   5. tenants.settings.navigation upgrade      (legacy [items] → {main:{<lang>:[items]}})
--
-- ─────────────────────────────────────────────────────────────────────────────
-- IDEMPOTENCY GUARANTEES
-- ─────────────────────────────────────────────────────────────────────────────
-- Every statement is safe to re-run.  Column adds use INFORMATION_SCHEMA
-- existence checks so re-running on an already-migrated database is a no-op
-- rather than an error.  CREATE TABLE uses IF NOT EXISTS.  The navigation
-- JSON upgrade only fires when the current value is still a JSON ARRAY
-- (legacy shape), so already-upgraded tenants are skipped.
--
-- ─────────────────────────────────────────────────────────────────────────────
-- COMPATIBILITY
-- ─────────────────────────────────────────────────────────────────────────────
-- Tested against MySQL 5.7+ and MySQL 8.0+.  The PREPARE/EXECUTE pattern
-- is portable and avoids relying on MySQL 8.0.29's `ADD COLUMN IF NOT
-- EXISTS` which is not available on older deployments.
--
-- ─────────────────────────────────────────────────────────────────────────────
-- ROLLBACK (manual, only if you really need it)
-- ─────────────────────────────────────────────────────────────────────────────
--   ALTER TABLE contents   DROP COLUMN layout, DROP COLUMN meta_json;
--   ALTER TABLE build_jobs DROP COLUMN diagnostics_json;
--   DROP TABLE IF EXISTS auto_generated_pages;
--   -- The settings.navigation upgrade is intentionally NOT reverted:
--   -- the new format is forwards-compatible and reverting would lose data
--   -- once any tenant has saved per-language menus.

SET @schema := DATABASE();

-- ─────────────────────────────────────────────────────────────────────────────
-- 1) contents.layout
-- ─────────────────────────────────────────────────────────────────────────────
SET @col_exists := (
  SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
  WHERE TABLE_SCHEMA = @schema
    AND TABLE_NAME = 'contents'
    AND COLUMN_NAME = 'layout'
);
SET @sql := IF(@col_exists = 0,
  'ALTER TABLE contents
     ADD COLUMN layout VARCHAR(64) NULL DEFAULT NULL
     COMMENT ''Hugo front matter layout (theme-specific slug, e.g. landing, docs, full-width)''
     AFTER type',
  'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- ─────────────────────────────────────────────────────────────────────────────
-- 2) contents.meta_json
-- ─────────────────────────────────────────────────────────────────────────────
SET @col_exists := (
  SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
  WHERE TABLE_SCHEMA = @schema
    AND TABLE_NAME = 'contents'
    AND COLUMN_NAME = 'meta_json'
);
SET @sql := IF(@col_exists = 0,
  'ALTER TABLE contents
     ADD COLUMN meta_json TEXT NULL DEFAULT NULL
     COMMENT ''主题特定 front matter (JSON object). 系统保留键在导出时被过滤''',
  'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- ─────────────────────────────────────────────────────────────────────────────
-- 3) build_jobs.diagnostics_json
-- ─────────────────────────────────────────────────────────────────────────────
SET @col_exists := (
  SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
  WHERE TABLE_SCHEMA = @schema
    AND TABLE_NAME = 'build_jobs'
    AND COLUMN_NAME = 'diagnostics_json'
);
SET @sql := IF(@col_exists = 0,
  'ALTER TABLE build_jobs
     ADD COLUMN diagnostics_json TEXT NULL DEFAULT NULL
     COMMENT ''构建诊断报告 JSON：兜底层使用记录、空白页、缺翻译、菜单不可达等''
     AFTER error_log',
  'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- ─────────────────────────────────────────────────────────────────────────────
-- 4) auto_generated_pages
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS auto_generated_pages (
  id              BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  tenant_id       BIGINT UNSIGNED NOT NULL,
  reason          ENUM('lang_fallback') NOT NULL COMMENT '兜底原因；P0 仅 lang_fallback',
  slug            VARCHAR(255) NOT NULL COMMENT '内容 slug',
  language        VARCHAR(16)  NOT NULL COMMENT '兜底页面所在语言',
  canonical_lang  VARCHAR(16)  NULL DEFAULT NULL COMMENT '可正常访问的语言',
  canonical_url   VARCHAR(512) NULL DEFAULT NULL COMMENT '可正常访问的 URL',
  build_id        BIGINT UNSIGNED NULL DEFAULT NULL COMMENT '生成此 stub 的构建 ID',
  created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX idx_tenant_reason (tenant_id, reason),
  INDEX idx_slug_lang     (slug, language),
  INDEX idx_build         (build_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4
  COMMENT='自动生成的兜底页面：多语言降级 stub 跟踪表';

-- ─────────────────────────────────────────────────────────────────────────────
-- 5) Upgrade legacy navigation
--
--    Old shape:  settings.navigation = [{name|label, url}, ...]
--    New shape:  settings.navigation = {"main": {"<primary_lang>": [items]}}
--
--    The build pipeline (build.BuildAllMenus) tolerates the legacy shape via
--    runtime upgrade, but persisting the new shape lets the editor reload
--    multi-language menus correctly.
--
--    Filter conditions:
--      * settings JSON valid           — skip rows with NULL or corrupted JSON
--      * settings.navigation is ARRAY  — skip already-upgraded rows
-- ─────────────────────────────────────────────────────────────────────────────
UPDATE tenants
SET settings = JSON_SET(
    settings,
    '$.navigation',
    JSON_OBJECT(
      'main',
      JSON_OBJECT(
        IFNULL(NULLIF(language, ''), 'zh'),
        JSON_EXTRACT(settings, '$.navigation')
      )
    )
  )
WHERE settings IS NOT NULL
  AND JSON_VALID(settings)
  AND JSON_EXTRACT(settings, '$.navigation') IS NOT NULL
  AND JSON_TYPE(JSON_EXTRACT(settings, '$.navigation')) = 'ARRAY';

-- ─────────────────────────────────────────────────────────────────────────────
-- Migration complete.
--
-- Verify on an upgraded database:
--
--   SELECT COLUMN_NAME, COLUMN_TYPE, COLUMN_COMMENT
--   FROM INFORMATION_SCHEMA.COLUMNS
--   WHERE TABLE_SCHEMA = DATABASE()
--     AND ((TABLE_NAME = 'contents' AND COLUMN_NAME IN ('layout','meta_json'))
--      OR  (TABLE_NAME = 'build_jobs' AND COLUMN_NAME = 'diagnostics_json'));
--
--   SHOW CREATE TABLE auto_generated_pages\G
--
--   SELECT id, JSON_TYPE(JSON_EXTRACT(settings,'$.navigation')) AS shape
--   FROM tenants
--   WHERE settings IS NOT NULL
--   LIMIT 5;
-- ─────────────────────────────────────────────────────────────────────────────
