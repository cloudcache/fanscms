-- ─────────────────────────────────────────────────────────────────────────────
-- 022_split_tenant_theme_git.sql
-- Split theme and git fields out of the tenants table into dedicated 1:1 tables.
--
-- tenant_theme_config  — active theme selection + custom CSS / params
-- tenant_git_config    — git integration (reserved, most rows won't exist)
-- ─────────────────────────────────────────────────────────────────────────────

-- ── 1. tenant_theme_config ──────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS tenant_theme_config (
    tenant_id    BIGINT UNSIGNED NOT NULL,
    theme_mode   ENUM('platform','marketplace','custom') NOT NULL DEFAULT 'platform',
    theme_engine VARCHAR(20)     NOT NULL DEFAULT 'go',
    theme_id     BIGINT UNSIGNED,
    theme_name   VARCHAR(128)    NOT NULL DEFAULT 'default',
    theme_params JSON,
    custom_css   TEXT,
    updated_at   DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
                                 ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (tenant_id),
    CONSTRAINT fk_ttc_tenant FOREIGN KEY (tenant_id) REFERENCES tenants (id)
);

-- Migrate existing data from tenants
INSERT INTO tenant_theme_config
    (tenant_id, theme_mode, theme_engine, theme_id, theme_name, theme_params, custom_css, updated_at)
SELECT
    id,
    COALESCE(theme_mode,   'platform'),
    COALESCE(theme_engine, 'go'),
    theme_id,
    COALESCE(theme_name,   'default'),
    theme_params,
    custom_css,
    updated_at
FROM tenants
WHERE deleted_at IS NULL
ON DUPLICATE KEY UPDATE
    theme_mode   = VALUES(theme_mode),
    theme_engine = VALUES(theme_engine),
    theme_id     = VALUES(theme_id),
    theme_name   = VALUES(theme_name),
    theme_params = VALUES(theme_params),
    custom_css   = VALUES(custom_css);

-- ── 2. tenant_git_config ────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS tenant_git_config (
    tenant_id        BIGINT UNSIGNED NOT NULL,
    repo_url         VARCHAR(512),
    branch           VARCHAR(128)    NOT NULL DEFAULT 'main',
    deploy_key_enc   TEXT,           -- AES-encrypted deploy private key
    webhook_secret   VARCHAR(128),
    sync_enabled     TINYINT(1)      NOT NULL DEFAULT 0,
    last_synced_at   DATETIME(3),
    last_commit      VARCHAR(40),
    created_at       DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at       DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
                                     ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (tenant_id),
    CONSTRAINT fk_tgc_tenant FOREIGN KEY (tenant_id) REFERENCES tenants (id)
);

-- Only migrate tenants that actually had git configured (repo_url IS NOT NULL)
INSERT IGNORE INTO tenant_git_config
    (tenant_id, repo_url, branch, deploy_key_enc, webhook_secret,
     sync_enabled, last_synced_at, last_commit, updated_at)
SELECT
    id,
    git_repo_url,
    COALESCE(git_branch, 'main'),
    git_deploy_key_enc,
    git_webhook_secret,
    git_sync_enabled,
    git_last_synced_at,
    git_last_commit,
    updated_at
FROM tenants
WHERE git_repo_url IS NOT NULL
  AND deleted_at IS NULL;

-- ── 3. Drop migrated columns from tenants ───────────────────────────────────
ALTER TABLE tenants
    DROP COLUMN IF EXISTS theme_mode,
    DROP COLUMN IF EXISTS theme_engine,
    DROP COLUMN IF EXISTS theme_id,
    DROP COLUMN IF EXISTS theme_name,
    DROP COLUMN IF EXISTS theme_params,
    DROP COLUMN IF EXISTS custom_css,
    DROP COLUMN IF EXISTS git_repo_url,
    DROP COLUMN IF EXISTS git_branch,
    DROP COLUMN IF EXISTS git_deploy_key_enc,
    DROP COLUMN IF EXISTS git_webhook_secret,
    DROP COLUMN IF EXISTS git_sync_enabled,
    DROP COLUMN IF EXISTS git_last_synced_at,
    DROP COLUMN IF EXISTS git_last_commit;
