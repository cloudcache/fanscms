-- =========================================================
-- Migration 004: 创作者子站 + 主题市场
-- =========================================================

-- 租户表：每个创作者 = 一个租户
CREATE TABLE IF NOT EXISTS tenants (
    id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    uuid          VARCHAR(36)   NOT NULL UNIQUE,
    creator_id    BIGINT UNSIGNED NOT NULL UNIQUE,
    slug          VARCHAR(64)   NOT NULL UNIQUE,

    -- 品牌
    name          VARCHAR(255)  NOT NULL,
    tagline       VARCHAR(255)  NULL,
    description   TEXT          NULL,
    logo_url      VARCHAR(512)  NULL,
    favicon_url   VARCHAR(512)  NULL,
    cover_url     VARCHAR(512)  NULL,
    accent_color  VARCHAR(7)    DEFAULT '#15803d',

    -- 主题
    theme_mode    ENUM('platform','marketplace','custom') DEFAULT 'platform',
    theme_engine  VARCHAR(20)                              DEFAULT 'go',
    theme_id      BIGINT UNSIGNED NULL,
    theme_name    VARCHAR(128)  DEFAULT 'default',
    theme_params  JSON          NULL,
    custom_css    TEXT          NULL,

    -- Git（预留）
    git_repo_url        VARCHAR(512)  NULL,
    git_branch          VARCHAR(128)  DEFAULT 'main',
    git_deploy_key_enc  TEXT          NULL,
    git_webhook_secret  VARCHAR(128)  NULL,
    git_sync_enabled    BOOLEAN       DEFAULT FALSE,
    git_last_synced_at  DATETIME(3)   NULL,
    git_last_commit     VARCHAR(40)   NULL,

    -- 配置
    plan          VARCHAR(20)   NOT NULL DEFAULT 'free',
    status        VARCHAR(20)   NOT NULL DEFAULT 'active',
    language      VARCHAR(10)   NOT NULL DEFAULT 'zh',
    timezone      VARCHAR(64)   DEFAULT 'Asia/Shanghai',
    locale        VARCHAR(10)   DEFAULT 'zh-CN',
    per_page      INT UNSIGNED  DEFAULT 10,

    -- SEO & 社交 & 功能 (JSON 配置)
    settings      JSON          NULL,

    created_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    deleted_at    DATETIME(3)   NULL,

    INDEX idx_tenants_creator (creator_id),
    INDEX idx_tenants_status_plan (status, plan),
    INDEX idx_tenants_slug (slug)
);

-- 自定义域名
CREATE TABLE IF NOT EXISTS tenant_domains (
    id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id     BIGINT UNSIGNED NOT NULL,
    domain        VARCHAR(255)  NOT NULL UNIQUE,
    is_primary    TINYINT(1)    DEFAULT 0,
    verify_token  VARCHAR(64)   NOT NULL,
    ssl_status    ENUM('pending','verifying','provisioning','active','failed') DEFAULT 'pending',
    verified_at   DATETIME(3)   NULL,
    last_check_at DATETIME(3)   NULL,
    created_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    INDEX idx_td_tenant (tenant_id),
    CONSTRAINT fk_td_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
);

-- 主题市场
CREATE TABLE IF NOT EXISTS theme_marketplace (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    uuid            VARCHAR(36)   NOT NULL UNIQUE,

    name            VARCHAR(128)  NOT NULL,
    slug            VARCHAR(128)  NOT NULL UNIQUE,
    description     TEXT          NULL,
    long_description TEXT         NULL,
    author_id       BIGINT UNSIGNED NULL,
    author_name     VARCHAR(128)  NOT NULL,

    version         VARCHAR(20)   NOT NULL DEFAULT '1.0.0',
    changelog       TEXT          NULL,

    engine_type     VARCHAR(20)                    NOT NULL DEFAULT 'go',
    source_format   ENUM('native','hugo','ghost') NOT NULL DEFAULT 'native',
    min_cms_version VARCHAR(20)   NULL,

    category        VARCHAR(64)   DEFAULT 'blog',
    tags            JSON          NULL,

    pricing         ENUM('free','paid','freemium') DEFAULT 'free',
    price           DECIMAL(10,2) DEFAULT 0,
    currency        VARCHAR(8)    DEFAULT 'CNY',

    screenshots     JSON          NULL,
    preview_url     VARCHAR(512)  NULL,
    demo_url        VARCHAR(512)  NULL,
    package_path    VARCHAR(512)  NOT NULL,
    package_hash    VARCHAR(64)   NULL,

    features        JSON          NULL,

    install_count   INT UNSIGNED  DEFAULT 0,
    rating_avg      DECIMAL(3,2)  DEFAULT 0,
    rating_count    INT UNSIGNED  DEFAULT 0,

    status          ENUM('draft','review','published','rejected','suspended') DEFAULT 'draft',
    review_note     TEXT          NULL,
    published_at    DATETIME(3)   NULL,

    created_at      DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at      DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    INDEX idx_tm_category_status (category, status),
    INDEX idx_tm_source (source_format),
    INDEX idx_tm_engine (engine_type),
    INDEX idx_tm_pricing (pricing),
    INDEX idx_tm_author (author_id)
);

-- 主题评价
CREATE TABLE IF NOT EXISTS theme_reviews (
    id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    theme_id    BIGINT UNSIGNED NOT NULL,
    user_id     BIGINT UNSIGNED NOT NULL,
    rating      TINYINT UNSIGNED NOT NULL,
    title       VARCHAR(255)  NULL,
    body        TEXT          NULL,
    created_at  DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    UNIQUE KEY uk_theme_user (theme_id, user_id),
    CONSTRAINT fk_tr_theme FOREIGN KEY (theme_id) REFERENCES theme_marketplace(id)
);

-- 主题安装记录
CREATE TABLE IF NOT EXISTS theme_installations (
    id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id     BIGINT UNSIGNED NOT NULL,
    theme_id      BIGINT UNSIGNED NOT NULL,
    version       VARCHAR(20)   NOT NULL,
    order_id      BIGINT UNSIGNED NULL,
    installed_at  DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    uninstalled_at DATETIME(3)  NULL,

    UNIQUE KEY uk_tenant_theme (tenant_id, theme_id),
    CONSTRAINT fk_ti_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id),
    CONSTRAINT fk_ti_theme FOREIGN KEY (theme_id) REFERENCES theme_marketplace(id)
);

-- 主题版本历史
CREATE TABLE IF NOT EXISTS theme_versions (
    id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    theme_id      BIGINT UNSIGNED NOT NULL,
    version       VARCHAR(20)   NOT NULL,
    changelog     TEXT          NULL,
    package_path  VARCHAR(512)  NOT NULL,
    package_hash  VARCHAR(64)   NULL,
    created_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    UNIQUE KEY uk_theme_version (theme_id, version),
    CONSTRAINT fk_tv_theme FOREIGN KEY (theme_id) REFERENCES theme_marketplace(id)
);

-- =========================================================
-- 现有表改造：添加 tenant_id
-- 注意: MySQL 不支持 ADD COLUMN IF NOT EXISTS，使用存储过程安全执行
-- =========================================================

DELIMITER //
DROP PROCEDURE IF EXISTS add_tenant_id_columns//
CREATE PROCEDURE add_tenant_id_columns()
BEGIN
    -- contents
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='contents' AND column_name='tenant_id') THEN
        ALTER TABLE contents ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER uuid, ADD INDEX idx_contents_tenant (tenant_id);
    END IF;
    -- media
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='media' AND column_name='tenant_id') THEN
        ALTER TABLE media ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id, ADD INDEX idx_media_tenant (tenant_id);
    END IF;
    -- comments
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='comments' AND column_name='tenant_id') THEN
        ALTER TABLE comments ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id, ADD INDEX idx_comments_tenant (tenant_id);
    END IF;
    -- categories
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='categories' AND column_name='tenant_id') THEN
        ALTER TABLE categories ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id, ADD INDEX idx_categories_tenant (tenant_id);
    END IF;
    -- tags
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='tags' AND column_name='tenant_id') THEN
        ALTER TABLE tags ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id, ADD INDEX idx_tags_tenant (tenant_id);
    END IF;
END//
DELIMITER ;

CALL add_tenant_id_columns();
DROP PROCEDURE IF EXISTS add_tenant_id_columns;

-- =========================================================
-- 数据迁移：创建默认租户，现有数据归入
-- =========================================================

-- 为 admin 用户创建默认主站租户
INSERT IGNORE INTO tenants (uuid, creator_id, slug, name, plan, status)
VALUES (UUID(), 1, 'main', '主站', 'enterprise', 'active');

-- 将现有数据归属到默认租户 (tenant_id=1)
UPDATE contents SET tenant_id = 1 WHERE tenant_id = 0;
UPDATE media SET tenant_id = 1 WHERE tenant_id = 0;
UPDATE comments SET tenant_id = 1 WHERE tenant_id = 0;
UPDATE categories SET tenant_id = 1 WHERE tenant_id = 0;
UPDATE tags SET tenant_id = 1 WHERE tenant_id = 0;
