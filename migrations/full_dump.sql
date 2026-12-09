-- ============================================================
-- CMS Full Database Dump — Migrations 001–021
-- Engine: InnoDB | Charset: utf8mb4 | MySQL 8.0+
-- Generated: 2026-04-20
--
-- Usage:
--   mysql -u <user> -p <database> < full_dump.sql
--
-- This file is the canonical single-file equivalent of running
-- all numbered migration files in migrations/ order 001→021.
-- ============================================================


-- ============================================================
-- 001_init_schema.sql
-- ============================================================

-- ============================================================
-- Migration 001: Initial Schema
-- Engine: InnoDB | Charset: utf8mb4 | MySQL 8.0+
-- ============================================================

SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

-- -----------------------------------------------------------
-- 1. users
-- -----------------------------------------------------------
CREATE TABLE `users` (
    `id`                BIGINT          NOT NULL AUTO_INCREMENT,
    `uuid`              VARCHAR(36)     NOT NULL,
    `username`          VARCHAR(64)     NOT NULL,
    `email`             VARCHAR(255)    NOT NULL,
    `password`          VARCHAR(255)    NOT NULL COMMENT 'bcrypt hash',
    `display_name`      VARCHAR(128)    NULL DEFAULT NULL,
    `avatar_url`        VARCHAR(512)    NULL DEFAULT NULL,
    `status`            ENUM('active','disabled','banned') NOT NULL DEFAULT 'active',
    `email_verified_at` DATETIME        NULL DEFAULT NULL,
    `last_login_at`     DATETIME        NULL DEFAULT NULL,
    `login_fail_count`  TINYINT         NOT NULL DEFAULT 0,
    `locked_until`      DATETIME        NULL DEFAULT NULL,
    `created_at`        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at`        DATETIME        NULL DEFAULT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_users_uuid` (`uuid`),
    UNIQUE KEY `uk_users_username` (`username`),
    UNIQUE KEY `uk_users_email` (`email`),
    INDEX `idx_users_email` (`email`),
    INDEX `idx_users_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 2. roles
-- -----------------------------------------------------------
CREATE TABLE `roles` (
    `id`            INT             NOT NULL AUTO_INCREMENT,
    `name`          VARCHAR(64)     NOT NULL COMMENT 'super_admin|admin|editor|author|member',
    `display_name`  VARCHAR(128)    NULL DEFAULT NULL,
    `description`   TEXT            NULL,
    `created_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_roles_name` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 3. user_roles
-- -----------------------------------------------------------
CREATE TABLE `user_roles` (
    `user_id`   BIGINT  NOT NULL,
    `role_id`   INT     NOT NULL,
    PRIMARY KEY (`user_id`, `role_id`),
    CONSTRAINT `fk_user_roles_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_user_roles_role` FOREIGN KEY (`role_id`) REFERENCES `roles` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 4. contents
-- -----------------------------------------------------------
CREATE TABLE `contents` (
    `id`                BIGINT          NOT NULL AUTO_INCREMENT,
    `uuid`              VARCHAR(36)     NOT NULL,
    `title`             VARCHAR(512)    NOT NULL,
    `slug`              VARCHAR(255)    NOT NULL,
    `excerpt`           TEXT            NULL,
    `cover_image_url`   VARCHAR(512)    NULL DEFAULT NULL,
    `author_id`         BIGINT          NOT NULL,
    `type`              ENUM('post','page','article','creator_content','custom') NOT NULL DEFAULT 'post',
    `status`            ENUM('draft','review','scheduled','published','archived','hidden','deleted') NOT NULL DEFAULT 'draft',
    `render_mode`       ENUM('static','dynamic','hybrid') NOT NULL DEFAULT 'static',
    `visibility`        ENUM('public','login_required','subscribed','tier_required','purchased','hidden') NOT NULL DEFAULT 'public',
    `access_policy`     JSON            NULL,
    `pricing_rule`      JSON            NULL,
    `block_file_path`   VARCHAR(512)    NULL DEFAULT NULL,
    `content_hash`      VARCHAR(64)     NULL DEFAULT NULL,
    `language`          VARCHAR(16)     NOT NULL DEFAULT 'zh',
    `version`           INT UNSIGNED    NOT NULL DEFAULT 1,
    `seo_meta`          JSON            NULL,
    `published_at`      DATETIME        NULL DEFAULT NULL,
    `scheduled_at`      DATETIME        NULL DEFAULT NULL,
    `expired_at`        DATETIME        NULL DEFAULT NULL,
    `created_at`        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at`        DATETIME        NULL DEFAULT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_contents_uuid` (`uuid`),
    UNIQUE KEY `uk_contents_slug` (`slug`),
    INDEX `idx_contents_author_id` (`author_id`),
    INDEX `idx_contents_type` (`type`),
    INDEX `idx_contents_status` (`status`),
    INDEX `idx_contents_visibility` (`visibility`),
    INDEX `idx_contents_published_at` (`published_at`),
    INDEX `idx_contents_created_at` (`created_at`),
    CONSTRAINT `fk_contents_author` FOREIGN KEY (`author_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 5. content_versions
-- -----------------------------------------------------------
CREATE TABLE `content_versions` (
    `id`                BIGINT          NOT NULL AUTO_INCREMENT,
    `content_id`        BIGINT          NOT NULL,
    `version`           INT             NOT NULL,
    `title`             VARCHAR(512)    NOT NULL,
    `block_file_path`   VARCHAR(512)    NULL DEFAULT NULL,
    `content_hash`      VARCHAR(64)     NULL DEFAULT NULL,
    `editor_id`         BIGINT          NULL DEFAULT NULL,
    `change_note`       VARCHAR(256)    NULL DEFAULT NULL,
    `created_at`        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    INDEX `idx_content_versions_content` (`content_id`, `version`),
    CONSTRAINT `fk_content_versions_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_content_versions_editor` FOREIGN KEY (`editor_id`) REFERENCES `users` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 6. categories
-- -----------------------------------------------------------
CREATE TABLE `categories` (
    `id`            INT             NOT NULL AUTO_INCREMENT,
    `name`          VARCHAR(128)    NOT NULL,
    `slug`          VARCHAR(128)    NOT NULL,
    `parent_id`     INT             NULL DEFAULT NULL,
    `description`   TEXT            NULL,
    `sort_order`    INT             NOT NULL DEFAULT 0,
    `created_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_categories_slug` (`slug`),
    INDEX `idx_categories_parent_id` (`parent_id`),
    CONSTRAINT `fk_categories_parent` FOREIGN KEY (`parent_id`) REFERENCES `categories` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 7. tags
-- -----------------------------------------------------------
CREATE TABLE `tags` (
    `id`            INT             NOT NULL AUTO_INCREMENT,
    `name`          VARCHAR(128)    NOT NULL,
    `slug`          VARCHAR(128)    NOT NULL,
    `created_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_tags_name` (`name`),
    UNIQUE KEY `uk_tags_slug` (`slug`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 8. content_categories
-- -----------------------------------------------------------
CREATE TABLE `content_categories` (
    `content_id`    BIGINT  NOT NULL,
    `category_id`   INT     NOT NULL,
    PRIMARY KEY (`content_id`, `category_id`),
    CONSTRAINT `fk_content_categories_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_content_categories_category` FOREIGN KEY (`category_id`) REFERENCES `categories` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 9. content_tags
-- -----------------------------------------------------------
CREATE TABLE `content_tags` (
    `content_id`    BIGINT  NOT NULL,
    `tag_id`        INT     NOT NULL,
    PRIMARY KEY (`content_id`, `tag_id`),
    CONSTRAINT `fk_content_tags_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_content_tags_tag` FOREIGN KEY (`tag_id`) REFERENCES `tags` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 10. media
-- -----------------------------------------------------------
CREATE TABLE `media` (
    `id`            BIGINT          NOT NULL AUTO_INCREMENT,
    `uuid`          VARCHAR(36)     NOT NULL,
    `uploader_id`   BIGINT          NULL DEFAULT NULL,
    `filename`      VARCHAR(255)    NOT NULL,
    `storage_path`  VARCHAR(512)    NOT NULL,
    `public_url`    VARCHAR(512)    NULL DEFAULT NULL,
    `mime_type`     VARCHAR(128)    NOT NULL,
    `file_size`     BIGINT          NOT NULL DEFAULT 0,
    `width`         INT             NULL DEFAULT NULL,
    `height`        INT             NULL DEFAULT NULL,
    `alt_text`      VARCHAR(512)    NULL DEFAULT NULL,
    `access_level`  ENUM('public','login_required','subscribed','purchased') NOT NULL DEFAULT 'public',
    `created_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `deleted_at`    DATETIME        NULL DEFAULT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_media_uuid` (`uuid`),
    INDEX `idx_media_uploader_id` (`uploader_id`),
    CONSTRAINT `fk_media_uploader` FOREIGN KEY (`uploader_id`) REFERENCES `users` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 11. subscription_products
-- -----------------------------------------------------------
CREATE TABLE `subscription_products` (
    `id`                INT             NOT NULL AUTO_INCREMENT,
    `name`              VARCHAR(255)    NOT NULL,
    `description`       TEXT            NULL,
    `type`              ENUM('one_time','recurring') NOT NULL,
    `price`             DECIMAL(10,2)   NOT NULL,
    `currency`          VARCHAR(8)      NOT NULL DEFAULT 'CNY',
    `duration_days`     INT             NULL DEFAULT NULL,
    `billing_cycle`     ENUM('monthly','quarterly','yearly') NULL DEFAULT NULL,
    `auto_renew`        TINYINT         NOT NULL DEFAULT 0,
    `access_grant`      JSON            NULL,
    `status`            ENUM('active','inactive','archived') NOT NULL DEFAULT 'active',
    `created_at`        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 12. orders
-- -----------------------------------------------------------
CREATE TABLE `orders` (
    `id`                BIGINT          NOT NULL AUTO_INCREMENT,
    `order_no`          VARCHAR(64)     NOT NULL,
    `user_id`           BIGINT          NOT NULL,
    `product_id`        INT             NOT NULL,
    `amount`            DECIMAL(10,2)   NOT NULL,
    `currency`          VARCHAR(8)      NOT NULL DEFAULT 'CNY',
    `status`            ENUM('pending','paid','failed','refunded','cancelled') NOT NULL DEFAULT 'pending',
    `payment_channel`   VARCHAR(64)     NULL DEFAULT NULL,
    `payment_trade_no`  VARCHAR(128)    NULL DEFAULT NULL,
    `paid_at`           DATETIME        NULL DEFAULT NULL,
    `refunded_at`       DATETIME        NULL DEFAULT NULL,
    `idempotency_key`   VARCHAR(128)    NOT NULL,
    `extra`             JSON            NULL,
    `created_at`        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_orders_order_no` (`order_no`),
    UNIQUE KEY `uk_orders_idempotency_key` (`idempotency_key`),
    INDEX `idx_orders_user_id` (`user_id`),
    INDEX `idx_orders_status` (`status`),
    CONSTRAINT `fk_orders_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT `fk_orders_product` FOREIGN KEY (`product_id`) REFERENCES `subscription_products` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 13. subscriptions
-- -----------------------------------------------------------
CREATE TABLE `subscriptions` (
    `id`                BIGINT          NOT NULL AUTO_INCREMENT,
    `user_id`           BIGINT          NOT NULL,
    `product_id`        INT             NOT NULL,
    `order_id`          BIGINT          NOT NULL,
    `status`            ENUM('pending','active','trialing','grace_period','expired','canceled','past_due','refunded','suspended') NOT NULL DEFAULT 'pending',
    `started_at`        DATETIME        NULL DEFAULT NULL,
    `expires_at`        DATETIME        NULL DEFAULT NULL,
    `canceled_at`       DATETIME        NULL DEFAULT NULL,
    `external_sub_id`   VARCHAR(128)    NULL DEFAULT NULL,
    `created_at`        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    INDEX `idx_subscriptions_user_id` (`user_id`),
    INDEX `idx_subscriptions_status` (`status`),
    CONSTRAINT `fk_subscriptions_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT `fk_subscriptions_product` FOREIGN KEY (`product_id`) REFERENCES `subscription_products` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT `fk_subscriptions_order` FOREIGN KEY (`order_id`) REFERENCES `orders` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 14. comments
-- -----------------------------------------------------------
CREATE TABLE `comments` (
    `id`            BIGINT          NOT NULL AUTO_INCREMENT,
    `content_id`    BIGINT          NOT NULL,
    `user_id`       BIGINT          NULL DEFAULT NULL,
    `guest_name`    VARCHAR(128)    NULL DEFAULT NULL,
    `guest_email`   VARCHAR(255)    NULL DEFAULT NULL,
    `body`          TEXT            NOT NULL,
    `status`        ENUM('pending','approved','rejected','spam','deleted') NOT NULL DEFAULT 'pending',
    `parent_id`     BIGINT          NULL DEFAULT NULL,
    `ip_address`    VARCHAR(64)     NULL DEFAULT NULL,
    `created_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    INDEX `idx_comments_content_id` (`content_id`),
    INDEX `idx_comments_parent_id` (`parent_id`),
    CONSTRAINT `fk_comments_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_comments_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE SET NULL ON UPDATE CASCADE,
    CONSTRAINT `fk_comments_parent` FOREIGN KEY (`parent_id`) REFERENCES `comments` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 15. reactions
-- -----------------------------------------------------------
CREATE TABLE `reactions` (
    `id`            BIGINT          NOT NULL AUTO_INCREMENT,
    `content_id`    BIGINT          NOT NULL,
    `user_id`       BIGINT          NOT NULL,
    `type`          ENUM('like','dislike') NOT NULL,
    `created_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_reactions_user_content` (`user_id`, `content_id`),
    INDEX `idx_reactions_content_id` (`content_id`),
    CONSTRAINT `fk_reactions_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_reactions_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 16. reaction_counts
-- -----------------------------------------------------------
CREATE TABLE `reaction_counts` (
    `content_id`    BIGINT          NOT NULL,
    `like_count`    BIGINT          NOT NULL DEFAULT 0,
    `dislike_count` BIGINT          NOT NULL DEFAULT 0,
    `updated_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`content_id`),
    CONSTRAINT `fk_reaction_counts_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 17. audit_logs
-- -----------------------------------------------------------
CREATE TABLE `audit_logs` (
    `id`            BIGINT          NOT NULL AUTO_INCREMENT,
    `operator_id`   BIGINT          NULL DEFAULT NULL,
    `action`        VARCHAR(128)    NOT NULL,
    `resource_type` VARCHAR(64)     NOT NULL,
    `resource_id`   VARCHAR(64)     NULL DEFAULT NULL,
    `old_value`     JSON            NULL,
    `new_value`     JSON            NULL,
    `ip_address`    VARCHAR(64)     NULL DEFAULT NULL,
    `user_agent`    VARCHAR(512)    NULL DEFAULT NULL,
    `created_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    INDEX `idx_audit_logs_operator_id` (`operator_id`),
    INDEX `idx_audit_logs_action` (`action`),
    INDEX `idx_audit_logs_resource` (`resource_type`, `resource_id`),
    INDEX `idx_audit_logs_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- -----------------------------------------------------------
-- 18. site_configs
-- -----------------------------------------------------------
CREATE TABLE `site_configs` (
    `id`            INT             NOT NULL AUTO_INCREMENT,
    `config_key`    VARCHAR(128)    NOT NULL,
    `config_value`  TEXT            NULL,
    `value_type`    ENUM('string','int','bool','json') NOT NULL DEFAULT 'string',
    `description`   VARCHAR(256)    NULL DEFAULT NULL,
    `updated_by`    BIGINT          NULL DEFAULT NULL,
    `updated_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_site_configs_key` (`config_key`),
    CONSTRAINT `fk_site_configs_updated_by` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ============================================================
-- Seed: default roles
-- ============================================================
INSERT INTO `roles` (`name`, `display_name`, `description`) VALUES
    ('super_admin', 'Super Admin',  'Full system access with no restrictions'),
    ('admin',       'Admin',        'Site administration with most privileges'),
    ('editor',      'Editor',       'Can manage and publish all content'),
    ('author',      'Author',       'Can create and manage own content'),
    ('member',      'Member',       'Registered member with basic access');

SET FOREIGN_KEY_CHECKS = 1;


-- ============================================================
-- 002_add_tier_fields.sql
-- ============================================================

ALTER TABLE subscription_products ADD COLUMN tier VARCHAR(64) NOT NULL DEFAULT '' AFTER access_grant;
ALTER TABLE subscriptions ADD COLUMN tier VARCHAR(64) NOT NULL DEFAULT '' AFTER external_sub_id;


-- ============================================================
-- 003_creator_system.sql
-- ============================================================

-- ============================================================
-- Migration 003: Creator System
-- Engine: InnoDB | Charset: utf8mb4 | MySQL 8.0+
-- ============================================================

SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

-- Add creator fields to users
ALTER TABLE users ADD COLUMN is_creator BOOLEAN NOT NULL DEFAULT FALSE AFTER status;
ALTER TABLE users ADD COLUMN creator_verified_at TIMESTAMP NULL AFTER is_creator;

-- Add 'creator' role to roles seed (if not exists)
INSERT IGNORE INTO roles (name, description) VALUES ('creator', '创作者：可创建和管理自己的内容');

-- Creator applications
CREATE TABLE creator_applications (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  user_id BIGINT NOT NULL,
  status ENUM('pending','approved','rejected') DEFAULT 'pending',
  application_text TEXT,
  portfolio_urls JSON,
  reviewer_id BIGINT NULL,
  review_note TEXT,
  reviewed_at TIMESTAMP NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
  INDEX idx_status (status),
  INDEX idx_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Creator invitations
CREATE TABLE creator_invitations (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  code VARCHAR(32) NOT NULL UNIQUE,
  created_by BIGINT NOT NULL,
  used_by BIGINT NULL,
  max_uses INT DEFAULT 1,
  use_count INT DEFAULT 0,
  expires_at TIMESTAMP NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY (created_by) REFERENCES users(id),
  INDEX idx_code (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Follow system
CREATE TABLE follows (
  follower_id BIGINT NOT NULL,
  following_id BIGINT NOT NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (follower_id, following_id),
  FOREIGN KEY (follower_id) REFERENCES users(id) ON DELETE CASCADE,
  FOREIGN KEY (following_id) REFERENCES users(id) ON DELETE CASCADE,
  INDEX idx_following (following_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- User stats for auto-promotion
CREATE TABLE user_stats (
  user_id BIGINT PRIMARY KEY,
  follower_count INT DEFAULT 0,
  following_count INT DEFAULT 0,
  post_count INT DEFAULT 0,
  total_likes_received INT DEFAULT 0,
  total_views INT DEFAULT 0,
  updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Creator promotion config entries
INSERT INTO site_configs (config_key, config_value, value_type, description) VALUES
('creator_promotion_enabled', 'false', 'bool', '是否开启创作者自动晋升'),
('creator_promotion_mode', 'all', 'string', '晋升条件模式: any=满足任一, all=满足所有'),
('creator_promotion_min_followers', '10', 'int', '最低粉丝数'),
('creator_promotion_min_likes', '50', 'int', '最低获赞数'),
('creator_promotion_min_posts', '5', 'int', '最低发帖数'),
('creator_promotion_min_account_age_days', '30', 'int', '最低账号天数'),
('creator_promotion_auto_approve', 'false', 'bool', '满足条件后是否自动晋升(否则需审批)');

SET FOREIGN_KEY_CHECKS = 1;


-- ============================================================
-- 004_creator_subsite.sql
-- ============================================================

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


-- ============================================================
-- 005_seed_and_fixes.sql
-- ============================================================

-- 005_seed_and_fixes.sql: Fix visibility enum, per-tenant unique keys, seed default themes
-- Merged from 005_seed_marketplace_themes.sql + 005_seed_themes.sql

-- Add missing visibility enum values
ALTER TABLE contents MODIFY COLUMN visibility ENUM('public','login_required','subscribed','subscribers_only','subscription_required','tier_required','purchased','hidden') NOT NULL DEFAULT 'public';

-- Change slug uniqueness to per-tenant
ALTER TABLE contents DROP INDEX uk_contents_slug, ADD UNIQUE KEY uk_tenant_slug (tenant_id, slug);
ALTER TABLE categories DROP INDEX uk_categories_slug, ADD UNIQUE KEY uk_tenant_cat_slug (tenant_id, slug);
ALTER TABLE tags DROP INDEX uk_tags_slug, ADD UNIQUE KEY uk_tenant_tag_slug (tenant_id, slug);

-- Seed default themes in theme_marketplace
INSERT INTO theme_marketplace (
    uuid, name, slug, description, long_description,
    author_name, version, engine_type, source_format,
    category, tags, pricing, price,
    package_path, features, status, published_at,
    created_at, updated_at
) VALUES (
    UUID(), 'Blog', 'blog',
    'A clean Hugo-inspired technical blog theme with sidebar and table of contents',
    'Clean and professional blog theme inspired by Hugo. Features include:\n- Sticky sidebar with categories, tags, and about section\n- Technical blog optimized typography\n- Code block syntax highlighting support\n- Responsive two-column layout\n- Reading time and word count display\n- SEO-optimized meta tags\n- RSS feed support',
    'LookingGlass', '1.0.0', 'go', 'hugo',
    'blog', '["blog","hugo","tech","sidebar","minimal"]', 'free', 0,
    'themes/blog', '["sidebar","toc","code-highlight","responsive","seo","rss"]',
    'published', NOW(),
    NOW(), NOW()
), (
    UUID(), 'Magazine', 'magazine',
    'A bold Ghost-inspired magazine theme with featured posts and card grid layout',
    'Bold and modern magazine theme inspired by Ghost. Features include:\n- Featured hero post with full-width image\n- 3-column responsive card grid\n- Dark header and footer for dramatic contrast\n- Cover image hero on single articles\n- Tag pills and category badges\n- Inter font for clean, modern typography\n- Smooth hover animations',
    'LookingGlass', '1.0.0', 'go', 'ghost',
    'magazine', '["magazine","ghost","featured","cards","bold","modern"]', 'free', 0,
    'themes/magazine', '["featured-hero","card-grid","dark-header","cover-hero","responsive","animations"]',
    'published', NOW(),
    NOW(), NOW()
)
ON DUPLICATE KEY UPDATE updated_at = NOW();


-- ============================================================
-- 006_build_system.sql
-- ============================================================

-- =========================================================
-- Migration 006: Build System — 构建任务 + 通知
-- =========================================================

SET NAMES utf8mb4;

-- -----------------------------------------------------------
-- 1. build_jobs — 构建任务记录
-- -----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `build_jobs` (
    `id`              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`       BIGINT UNSIGNED NOT NULL,
    `status`          ENUM('queued','running','success','failed','cancelled','mq_failed')
                        NOT NULL DEFAULT 'queued',
    `priority`        TINYINT UNSIGNED NOT NULL DEFAULT 5
                        COMMENT '1=最高(rollback), 3=发布, 5=模板/主题, 8=全量重建',
    `reason`          VARCHAR(64)  NOT NULL
                        COMMENT 'publish|template_edit|theme_change|full_rebuild|rollback|git_push|manual_sync|scheduled_sync',
    `git_mode`        ENUM('local','remote') NOT NULL DEFAULT 'local',

    -- git 信息
    `commit_hash`     VARCHAR(40)  NULL COMMENT '要构建的 commit (local 模式)',
    `git_repo_url`    VARCHAR(512) NULL COMMENT 'clone 地址 (remote 模式)',
    `git_branch`      VARCHAR(128) NULL COMMENT '分支名 (remote 模式)',

    -- 构建参数
    `content_ids`     JSON         NULL COMMENT 'null=全量重建, [id,...]=增量',
    `full_rebuild`    TINYINT(1)   NOT NULL DEFAULT 0,
    `generation`      BIGINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '同 job 合并时递增，用于丢弃过期构建消息',

    -- Worker 信息
    `worker_id`       VARCHAR(128) NULL COMMENT 'hostname:pid',
    `started_at`      DATETIME(3)  NULL,
    `finished_at`     DATETIME(3)  NULL,
    `duration_ms`     INT UNSIGNED NULL,

    -- 构建结果
    `pages_built`     INT UNSIGNED DEFAULT 0,
    `output_commit`   VARCHAR(40)  NULL COMMENT '构建使用的实际 commit',
    `error_log`       TEXT         NULL COMMENT '错误详情',
    `error_file`      VARCHAR(255) NULL COMMENT '出错的文件路径',
    `error_line`      INT UNSIGNED NULL COMMENT '出错的行号',

    -- 重试
    `retry_count`     TINYINT UNSIGNED NOT NULL DEFAULT 0,
    `max_retry`       TINYINT UNSIGNED NOT NULL DEFAULT 3,

    `created_at`      DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at`      DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (`id`),
    INDEX `idx_bj_tenant_status` (`tenant_id`, `status`, `created_at` DESC),
    INDEX `idx_bj_tenant_success` (`tenant_id`, `status`, `finished_at` DESC),
    INDEX `idx_bj_status_created` (`status`, `created_at` ASC),
    CONSTRAINT `fk_bj_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


-- -----------------------------------------------------------
-- 2. build_notifications — 构建通知
-- -----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `build_notifications` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`   BIGINT UNSIGNED NOT NULL,
    `build_id`    BIGINT UNSIGNED NOT NULL,
    `type`        VARCHAR(20) NOT NULL,
    `title`       VARCHAR(255) NOT NULL,
    `detail`      TEXT         NULL COMMENT '含文件名、行号、错误描述',
    `is_read`     TINYINT(1)   NOT NULL DEFAULT 0,
    `created_at`  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    PRIMARY KEY (`id`),
    INDEX `idx_bn_tenant_unread` (`tenant_id`, `is_read`, `created_at` DESC),
    CONSTRAINT `fk_bn_build` FOREIGN KEY (`build_id`) REFERENCES `build_jobs` (`id`),
    CONSTRAINT `fk_bn_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


-- -----------------------------------------------------------
-- 3. content_versions 增加 commit_hash 字段
-- -----------------------------------------------------------
ALTER TABLE `content_versions`
    ADD COLUMN `commit_hash` VARCHAR(40) NULL AFTER `content_hash`;


-- ============================================================
-- 007_moderation.sql
-- ============================================================

-- =========================================================
-- Migration 007: 审核体系 + 站点管控
-- =========================================================

SET NAMES utf8mb4;

-- 1. tenants 表新增审核和管控字段
ALTER TABLE tenants
    ADD COLUMN content_moderation ENUM('inherit','required','off') NOT NULL DEFAULT 'inherit'
        COMMENT '内容审核: inherit=继承平台默认, required=强制审核, off=无需审核'
        AFTER per_page,
    ADD COLUMN comment_moderation ENUM('inherit','required','off') NOT NULL DEFAULT 'inherit'
        COMMENT '评论审核: 同上'
        AFTER content_moderation,
    ADD COLUMN suspend_reason TEXT NULL
        COMMENT '管理员关闭理由 (创作者可见)'
        AFTER comment_moderation,
    ADD COLUMN suspend_message TEXT NULL
        COMMENT '访客看到的友好提示'
        AFTER suspend_reason;

-- 2. contents 表新增管理员备注
ALTER TABLE contents
    ADD COLUMN admin_note TEXT NULL
        COMMENT '管理员隐藏/关闭理由 (创作者可见)'
        AFTER visibility;

-- 3. 平台全局配置 (种子数据)
-- 默认: 允许直接发布、允许直接评论
INSERT INTO site_configs (config_key, config_value, value_type, description) VALUES
    ('platform.content_moderation', 'false', 'bool', '主站内容发布是否需要审核'),
    ('platform.comment_moderation', 'false', 'bool', '主站评论是否需要审核'),
    ('creator.content_moderation_default', 'false', 'bool', '创作者站点内容默认是否需要审核'),
    ('creator.comment_moderation_default', 'false', 'bool', '创作者站点评论默认是否需要审核'),
    ('platform.registration_enabled', 'true', 'bool', '是否允许新用户注册')
ON DUPLICATE KEY UPDATE config_key = config_key;


-- ============================================================
-- 008_creator_plans.sql
-- ============================================================

-- 008_creator_plans.sql
-- Phase 1: Creator Plans & Visitor Subscription tables

-- 1. Creator Plans (admin-defined tiers for creators)
CREATE TABLE IF NOT EXISTS creator_plans (
    id              INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    name            VARCHAR(64) NOT NULL,
    slug            VARCHAR(64) NOT NULL UNIQUE,
    description     TEXT,

    -- Pricing
    price           DECIMAL(10,2) NOT NULL DEFAULT 0,
    currency        VARCHAR(8) NOT NULL DEFAULT 'CNY',
    billing_cycle   ENUM('monthly','quarterly','yearly','lifetime','free') NOT NULL DEFAULT 'free',
    trial_days      INT UNSIGNED NOT NULL DEFAULT 0,

    -- Feature limits (JSON)
    features        JSON NOT NULL,

    -- Display
    sort_order      INT UNSIGNED NOT NULL DEFAULT 0,
    is_default      TINYINT(1) NOT NULL DEFAULT 0,
    highlight       TINYINT(1) NOT NULL DEFAULT 0,
    status          ENUM('active','inactive','archived') NOT NULL DEFAULT 'active',

    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 2. Creator Plan Subscriptions (creator's subscription to a plan)
CREATE TABLE IF NOT EXISTS creator_plan_subscriptions (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id       BIGINT UNSIGNED NOT NULL,
    plan_id         INT UNSIGNED NOT NULL,
    order_id        BIGINT UNSIGNED,

    status          ENUM('active','trialing','grace_period','expired','canceled','past_due','suspended') NOT NULL DEFAULT 'active',
    started_at      TIMESTAMP NOT NULL,
    expires_at      TIMESTAMP NULL,
    canceled_at     TIMESTAMP NULL,
    trial_ends_at   TIMESTAMP NULL,

    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,

    INDEX idx_cps_tenant (tenant_id),
    INDEX idx_cps_plan (plan_id),
    FOREIGN KEY (tenant_id) REFERENCES tenants(id),
    FOREIGN KEY (plan_id) REFERENCES creator_plans(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 3. Visitor Plans (creator-defined plans for their readers)
CREATE TABLE IF NOT EXISTS visitor_plans (
    id              INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id       BIGINT UNSIGNED NOT NULL,

    name            VARCHAR(128) NOT NULL,
    slug            VARCHAR(128) NOT NULL,
    description     TEXT,

    -- Pricing
    price           DECIMAL(10,2) NOT NULL DEFAULT 0,
    currency        VARCHAR(8) NOT NULL DEFAULT 'CNY',
    billing_cycle   ENUM('monthly','quarterly','yearly','lifetime','free') NOT NULL DEFAULT 'monthly',
    trial_days      INT UNSIGNED NOT NULL DEFAULT 0,

    -- Access scope
    access_scope    ENUM('all','tagged') NOT NULL DEFAULT 'all',
    access_filter   JSON,

    -- Display
    sort_order      INT UNSIGNED NOT NULL DEFAULT 0,
    highlight       TINYINT(1) NOT NULL DEFAULT 0,
    status          ENUM('active','inactive','archived') NOT NULL DEFAULT 'active',

    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,

    UNIQUE KEY uk_vp_tenant_slug (tenant_id, slug),
    INDEX idx_vp_tenant_status (tenant_id, status),
    FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 4. Visitor Subscriptions (reader's subscription to a creator's plan)
CREATE TABLE IF NOT EXISTS visitor_subscriptions (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id       BIGINT UNSIGNED NOT NULL,
    user_id         BIGINT NOT NULL,
    plan_id         INT UNSIGNED NOT NULL,
    order_id        BIGINT UNSIGNED,

    status          ENUM('active','trialing','grace_period','expired','canceled','past_due') NOT NULL DEFAULT 'active',
    started_at      TIMESTAMP NOT NULL,
    expires_at      TIMESTAMP NULL,
    canceled_at     TIMESTAMP NULL,
    trial_ends_at   TIMESTAMP NULL,

    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,

    INDEX idx_vs_user_tenant (user_id, tenant_id),
    INDEX idx_vs_tenant_plan (tenant_id, plan_id),
    FOREIGN KEY (tenant_id) REFERENCES tenants(id),
    FOREIGN KEY (user_id) REFERENCES users(id),
    FOREIGN KEY (plan_id) REFERENCES visitor_plans(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 5. Add plan_id and plan_expires_at to tenants
ALTER TABLE tenants
    ADD COLUMN plan_id INT UNSIGNED DEFAULT NULL AFTER plan,
    ADD COLUMN plan_expires_at TIMESTAMP NULL AFTER plan_id;

-- 6. Seed default Free plan
INSERT INTO creator_plans (name, slug, description, price, currency, billing_cycle, trial_days, features, sort_order, is_default, highlight, status)
VALUES (
    'Free', 'free', '免费计划，适合新手创作者',
    0, 'CNY', 'free', 0,
    '{"storage_mb":500,"custom_domains":0,"visitor_plans":0,"custom_pages":0,"collaborators":0,"custom_payment":false,"custom_ads":false,"custom_branding":false,"paid_themes":false,"api_access":false,"priority_build":false}',
    0, 1, 0, 'active'
);


-- ============================================================
-- 009_payment_enhancements.sql
-- ============================================================

-- Add tenant_id to orders for tracking which tenant the payment belongs to
ALTER TABLE orders ADD COLUMN tenant_id BIGINT UNSIGNED DEFAULT NULL AFTER user_id;
ALTER TABLE orders ADD INDEX idx_orders_tenant (tenant_id);

-- Add source column to distinguish payment types
ALTER TABLE orders ADD COLUMN source VARCHAR(32) DEFAULT 'platform' AFTER extra;
-- source values: 'platform' (creator plan), 'creator' (visitor subscription)


-- ============================================================
-- 010_capability_rbac.sql
-- ============================================================

-- 010_capability_rbac.sql
-- RBAC capability catalog + role/plan capability mapping

CREATE TABLE IF NOT EXISTS capability_catalog (
    id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    code          VARCHAR(128) NOT NULL,
    name          VARCHAR(128) NOT NULL,
    layer         ENUM('menu','data','action') NOT NULL,
    resource      VARCHAR(64) NOT NULL,
    operation     VARCHAR(64) NOT NULL,
    scope         ENUM('self','tenant','global','all') NULL,
    quota_key     VARCHAR(64) NULL,
    description   TEXT NULL,
    status        ENUM('active','inactive') NOT NULL DEFAULT 'active',
    created_at    TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at    TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_capability_code (code),
    KEY idx_capability_layer_resource (layer, resource),
    KEY idx_capability_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS role_capabilities (
    id               BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    role_name        VARCHAR(64) NOT NULL,
    capability_code  VARCHAR(128) NOT NULL,
    effect           ENUM('allow','deny') NOT NULL DEFAULT 'allow',
    created_at       TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at       TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_role_capability (role_name, capability_code),
    KEY idx_role_capabilities_role (role_name),
    CONSTRAINT fk_role_capabilities_capability_code
        FOREIGN KEY (capability_code) REFERENCES capability_catalog(code)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS creator_plan_capabilities (
    id               BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    plan_id          INT UNSIGNED NOT NULL,
    capability_code  VARCHAR(128) NOT NULL,
    effect           ENUM('allow','deny') NOT NULL DEFAULT 'allow',
    created_at       TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at       TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_plan_capability (plan_id, capability_code),
    KEY idx_plan_capabilities_plan (plan_id),
    CONSTRAINT fk_plan_capabilities_plan
        FOREIGN KEY (plan_id) REFERENCES creator_plans(id)
        ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT fk_plan_capabilities_capability_code
        FOREIGN KEY (capability_code) REFERENCES capability_catalog(code)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Seed capability catalog (creator domain, initial set)
INSERT IGNORE INTO capability_catalog (code, name, layer, resource, operation, scope, quota_key, description, status) VALUES
('menu.creator.contents.list', '创作者内容列表菜单', 'menu', 'creator_menu', 'view', 'tenant', NULL, '显示内容管理入口', 'active'),
('menu.creator.taxonomy', '分类标签菜单', 'menu', 'creator_menu', 'view', 'tenant', NULL, '显示分类与标签入口', 'active'),
('menu.creator.settings.design', '外观设计菜单', 'menu', 'creator_menu', 'view', 'tenant', NULL, '显示外观设计入口', 'active'),
('menu.creator.settings.navigation', '导航菜单设置菜单', 'menu', 'creator_menu', 'view', 'tenant', NULL, '显示导航设置入口', 'active'),
('menu.creator.settings.domain', '域名管理菜单', 'menu', 'creator_menu', 'view', 'tenant', 'custom_domains', '显示域名管理入口', 'active'),
('menu.creator.settings.billing', '套餐管理菜单', 'menu', 'creator_menu', 'view', 'tenant', NULL, '显示套餐管理入口', 'active'),
('menu.creator.settings.payment', '支付设置菜单', 'menu', 'creator_menu', 'view', 'tenant', 'custom_payment', '显示支付设置入口', 'active'),
('menu.creator.templates', '模板编辑菜单', 'menu', 'creator_menu', 'view', 'tenant', NULL, '显示模板编辑入口', 'active'),
('menu.creator.themes.marketplace', '主题市场菜单', 'menu', 'creator_menu', 'view', 'tenant', 'paid_themes', '显示主题市场入口', 'active'),
('menu.creator.visitor_plans', '访客订阅菜单', 'menu', 'creator_menu', 'view', 'tenant', 'visitor_plans', '显示访客订阅入口', 'active'),
('action.domain.create', '创建域名', 'action', 'domain', 'create', 'tenant', 'custom_domains', '创建自定义域名', 'active'),
('action.domain.delete', '删除域名', 'action', 'domain', 'delete', 'tenant', 'custom_domains', '删除自定义域名', 'active'),
('action.domain.verify', '验证域名', 'action', 'domain', 'verify', 'tenant', 'custom_domains', '验证域名解析', 'active'),
('action.design.update', '更新外观设计', 'action', 'design', 'update', 'tenant', NULL, '更新主题参数与自定义样式', 'active'),
('action.navigation.update', '更新导航', 'action', 'navigation', 'update', 'tenant', NULL, '更新站点导航', 'active'),
('action.payment.custom_config', '配置自定义支付', 'action', 'payment', 'update', 'tenant', 'custom_payment', '配置 Stripe/PayPal/X402', 'active'),
('action.template.read', '读取模板', 'action', 'template', 'read', 'tenant', NULL, '读取主题模板文件', 'active'),
('action.template.write', '写入模板', 'action', 'template', 'write', 'tenant', NULL, '写入主题模板文件', 'active'),
('action.theme.install_paid', '安装付费主题', 'action', 'theme', 'install_paid', 'tenant', 'paid_themes', '安装付费主题', 'active'),
('action.visitor_plan.create', '创建访客订阅计划', 'action', 'visitor_plan', 'create', 'tenant', 'visitor_plans', '创建访客计划', 'active'),
('action.visitor_plan.update', '更新访客订阅计划', 'action', 'visitor_plan', 'update', 'tenant', 'visitor_plans', '更新访客计划', 'active'),
('action.visitor_plan.delete', '删除访客订阅计划', 'action', 'visitor_plan', 'delete', 'tenant', 'visitor_plans', '删除访客计划', 'active'),
('action.build.priority', '优先构建', 'action', 'build', 'priority', 'tenant', 'priority_build', '触发优先构建', 'active'),
('data.content.read.tenant', '读取租户内容数据', 'data', 'content', 'read', 'tenant', NULL, '访问租户内容数据', 'active'),
('data.domain.read.tenant', '读取租户域名数据', 'data', 'domain', 'read', 'tenant', NULL, '访问租户域名数据', 'active'),
('data.payment_settings.read.tenant', '读取租户支付设置', 'data', 'payment_settings', 'read', 'tenant', NULL, '访问租户支付设置', 'active');

-- Seed role baseline capabilities (creator baseline)
INSERT IGNORE INTO role_capabilities (role_name, capability_code, effect) VALUES
('creator', 'menu.creator.contents.list', 'allow'),
('creator', 'menu.creator.taxonomy', 'allow'),
('creator', 'menu.creator.settings.design', 'allow'),
('creator', 'menu.creator.settings.navigation', 'allow'),
('creator', 'menu.creator.settings.domain', 'allow'),
('creator', 'menu.creator.settings.billing', 'allow'),
('creator', 'menu.creator.settings.payment', 'allow'),
('creator', 'menu.creator.templates', 'allow'),
('creator', 'menu.creator.themes.marketplace', 'allow'),
('creator', 'menu.creator.visitor_plans', 'allow'),
('creator', 'action.domain.create', 'allow'),
('creator', 'action.domain.delete', 'allow'),
('creator', 'action.domain.verify', 'allow'),
('creator', 'action.design.update', 'allow'),
('creator', 'action.navigation.update', 'allow'),
('creator', 'action.payment.custom_config', 'allow'),
('creator', 'action.template.read', 'allow'),
('creator', 'action.template.write', 'allow'),
('creator', 'action.theme.install_paid', 'allow'),
('creator', 'action.visitor_plan.create', 'allow'),
('creator', 'action.visitor_plan.update', 'allow'),
('creator', 'action.visitor_plan.delete', 'allow'),
('creator', 'action.build.priority', 'allow'),
('creator', 'data.content.read.tenant', 'allow'),
('creator', 'data.domain.read.tenant', 'allow'),
('creator', 'data.payment_settings.read.tenant', 'allow'),
('editor', 'menu.creator.contents.list', 'allow'),
('editor', 'menu.creator.taxonomy', 'allow'),
('editor', 'menu.creator.templates', 'allow'),
('editor', 'action.navigation.update', 'allow'),
('editor', 'action.template.read', 'allow'),
('editor', 'action.template.write', 'allow'),
('editor', 'data.content.read.tenant', 'allow'),
('admin', 'menu.creator.contents.list', 'allow'),
('admin', 'menu.creator.settings.domain', 'allow'),
('admin', 'action.domain.create', 'allow'),
('admin', 'data.content.read.tenant', 'allow'),
('super_admin', 'menu.creator.contents.list', 'allow'),
('super_admin', 'menu.creator.settings.domain', 'allow'),
('super_admin', 'action.domain.create', 'allow'),
('super_admin', 'data.content.read.tenant', 'allow');


-- ============================================================
-- 011_capability_extension.sql
-- ============================================================

-- 011_capability_extension.sql
-- Capability extension for template editing and paid-theme install refinement.

-- Ensure action.design.update is not globally tied to a boolean feature;
-- custom_branding remains checked only when custom_css is actually provided.
UPDATE capability_catalog
SET quota_key = NULL
WHERE code = 'action.design.update';

-- Add new creator menu/action capabilities for template editing.
INSERT IGNORE INTO capability_catalog (code, name, layer, resource, operation, scope, quota_key, description, status) VALUES
('menu.creator.templates', '模板编辑菜单', 'menu', 'creator_menu', 'view', 'tenant', NULL, '显示模板编辑入口', 'active'),
('action.template.read', '读取模板', 'action', 'template', 'read', 'tenant', NULL, '读取主题模板文件', 'active'),
('action.template.write', '写入模板', 'action', 'template', 'write', 'tenant', NULL, '写入主题模板文件', 'active');

-- Add baseline role capabilities.
INSERT IGNORE INTO role_capabilities (role_name, capability_code, effect) VALUES
('creator', 'menu.creator.templates', 'allow'),
('creator', 'action.template.read', 'allow'),
('creator', 'action.template.write', 'allow'),
('editor', 'menu.creator.templates', 'allow'),
('editor', 'action.template.read', 'allow'),
('editor', 'action.template.write', 'allow');



-- ============================================================
-- 012_import_tool_core.sql
-- ============================================================

-- 012_import_tool_core.sql
-- Import tool core tables (job/artifact/mapping/checkpoint/warning)

CREATE TABLE IF NOT EXISTS import_jobs (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id       BIGINT UNSIGNED NOT NULL,
    source_type     ENUM('hugo','ghost','wordpress') NOT NULL,
    source_mode     ENUM('upload_file','remote_url','api_pull') NOT NULL DEFAULT 'upload_file',
    status          ENUM('draft','preflight_running','preflight_failed','ready','running','completed','failed','canceled','rolled_back') NOT NULL DEFAULT 'draft',
    artifact_id     BIGINT UNSIGNED NULL,
    options_json    JSON NULL,
    summary_json    JSON NULL,
    error_message   TEXT NULL,
    created_by      BIGINT NOT NULL,
    started_at      TIMESTAMP NULL,
    finished_at     TIMESTAMP NULL,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    deleted_at      TIMESTAMP NULL,
    KEY idx_import_jobs_tenant_status (tenant_id, status),
    KEY idx_import_jobs_creator (created_by, created_at),
    KEY idx_import_jobs_source (source_type, status),
    CONSTRAINT fk_import_jobs_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id),
    CONSTRAINT fk_import_jobs_creator FOREIGN KEY (created_by) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS import_artifacts (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    job_id          BIGINT UNSIGNED NULL,
    storage_path    VARCHAR(512) NOT NULL,
    original_name   VARCHAR(255) NOT NULL,
    mime_type       VARCHAR(128) NULL,
    size_bytes      BIGINT UNSIGNED NOT NULL,
    sha256          CHAR(64) NOT NULL,
    detected_type   ENUM('hugo','ghost','wordpress','unknown') NOT NULL DEFAULT 'unknown',
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    KEY idx_import_artifacts_job (job_id),
    KEY idx_import_artifacts_sha256 (sha256),
    CONSTRAINT fk_import_artifacts_job FOREIGN KEY (job_id) REFERENCES import_jobs(id)
        ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS import_mappings (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    job_id          BIGINT UNSIGNED NOT NULL,
    entity_type     ENUM('post','page','category','tag','menu','media','author','redirect') NOT NULL,
    source_id       VARCHAR(255) NULL,
    source_slug     VARCHAR(255) NULL,
    source_path     VARCHAR(512) NULL,
    target_table    VARCHAR(64) NOT NULL,
    target_id       BIGINT UNSIGNED NULL,
    target_slug     VARCHAR(255) NULL,
    action          ENUM('created','updated','skipped','failed') NOT NULL,
    message         TEXT NULL,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_import_mapping (job_id, entity_type, source_id, source_slug),
    KEY idx_import_mapping_target (target_table, target_id),
    CONSTRAINT fk_import_mappings_job FOREIGN KEY (job_id) REFERENCES import_jobs(id)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS import_checkpoints (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    job_id          BIGINT UNSIGNED NOT NULL,
    stage           ENUM('preflight','taxonomy','media','content','navigation','finalize') NOT NULL,
    checkpoint_cursor VARCHAR(255) NULL,
    payload_json    JSON NULL,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    KEY idx_import_ckpt_job_stage (job_id, stage, created_at),
    CONSTRAINT fk_import_checkpoints_job FOREIGN KEY (job_id) REFERENCES import_jobs(id)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS import_warnings (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    job_id          BIGINT UNSIGNED NOT NULL,
    severity        ENUM('info','warning','error') NOT NULL,
    code            VARCHAR(64) NOT NULL,
    message         TEXT NOT NULL,
    entity_type     VARCHAR(64) NULL,
    source_ref      VARCHAR(512) NULL,
    context_json    JSON NULL,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    KEY idx_import_warnings_job (job_id, severity),
    CONSTRAINT fk_import_warnings_job FOREIGN KEY (job_id) REFERENCES import_jobs(id)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Optional RBAC capability seeds for import tool.
INSERT IGNORE INTO capability_catalog (code, name, layer, resource, operation, scope, quota_key, description, status) VALUES
('menu.creator.imports', '导入工具菜单', 'menu', 'creator_menu', 'view', 'tenant', NULL, '显示导入工具入口', 'active'),
('action.import.create', '创建导入任务', 'action', 'import', 'create', 'tenant', NULL, '创建导入任务', 'active'),
('action.import.preflight', '导入预检', 'action', 'import', 'preflight', 'tenant', NULL, '执行导入预检', 'active'),
('action.import.execute', '执行导入', 'action', 'import', 'execute', 'tenant', NULL, '执行导入任务', 'active'),
('action.import.cancel', '取消导入', 'action', 'import', 'cancel', 'tenant', NULL, '取消导入任务', 'active'),
('action.import.rollback', '回滚导入', 'action', 'import', 'rollback', 'tenant', NULL, '回滚导入任务', 'active'),
('data.import.read.tenant', '读取导入任务', 'data', 'import', 'read', 'tenant', NULL, '读取导入任务数据', 'active');

INSERT IGNORE INTO role_capabilities (role_name, capability_code, effect) VALUES
('creator', 'menu.creator.imports', 'allow'),
('creator', 'action.import.create', 'allow'),
('creator', 'action.import.preflight', 'allow'),
('creator', 'action.import.execute', 'allow'),
('creator', 'action.import.cancel', 'allow'),
('creator', 'action.import.rollback', 'allow'),
('creator', 'data.import.read.tenant', 'allow'),
('editor', 'menu.creator.imports', 'allow'),
('editor', 'data.import.read.tenant', 'allow');


-- ============================================================
-- 013_multilang_localization_and_caddy.sql
-- ============================================================

-- 013_multilang_localization_and_caddy.sql
-- Add multi_language feature gate and localization capability seeds.

-- 1) Ensure all plans have a multi_language key in features JSON.
UPDATE creator_plans
SET features = JSON_SET(features, '$.multi_language', false)
WHERE JSON_EXTRACT(features, '$.multi_language') IS NULL;

-- 2) Enable multi_language for common paid plan slugs.
UPDATE creator_plans
SET features = JSON_SET(features, '$.multi_language', true)
WHERE slug IN ('pro', 'creator_pro', 'business', 'enterprise');

-- 3) Capability catalog extensions for localization setting.
INSERT IGNORE INTO capability_catalog (code, name, layer, resource, operation, scope, quota_key, description, status) VALUES
('menu.creator.settings.localization', '多语言设置菜单', 'menu', 'creator_menu', 'view', 'tenant', 'multi_language', '显示多语言设置入口', 'active'),
('action.site.localization.update', '更新站点多语言配置', 'action', 'site', 'update_localization', 'tenant', 'multi_language', '更新 default_language/auto_detect/home_slugs', 'active');

-- 4) Role baseline permissions.
INSERT IGNORE INTO role_capabilities (role_name, capability_code, effect) VALUES
('creator', 'menu.creator.settings.localization', 'allow'),
('creator', 'action.site.localization.update', 'allow'),
('editor', 'menu.creator.settings.localization', 'allow'),
('editor', 'action.site.localization.update', 'allow'),
('admin', 'menu.creator.settings.localization', 'allow'),
('admin', 'action.site.localization.update', 'allow'),
('super_admin', 'menu.creator.settings.localization', 'allow'),
('super_admin', 'action.site.localization.update', 'allow');


-- ============================================================
-- 014_platform_subdomain_and_caddy.sql
-- ============================================================

-- 014_platform_subdomain_and_caddy.sql
-- Add configurable platform subdomain per tenant.

DELIMITER //
DROP PROCEDURE IF EXISTS migrate_platform_subdomain//
CREATE PROCEDURE migrate_platform_subdomain()
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = DATABASE()
          AND table_name = 'tenants'
          AND column_name = 'platform_subdomain'
    ) THEN
        ALTER TABLE tenants
            ADD COLUMN platform_subdomain VARCHAR(64) NULL AFTER slug;
    END IF;

    UPDATE tenants
    SET platform_subdomain = slug
    WHERE (platform_subdomain IS NULL OR platform_subdomain = '')
      AND slug IS NOT NULL
      AND slug <> '';

    IF NOT EXISTS (
        SELECT 1
        FROM information_schema.statistics
        WHERE table_schema = DATABASE()
          AND table_name = 'tenants'
          AND index_name = 'idx_tenants_platform_subdomain'
    ) THEN
        CREATE UNIQUE INDEX idx_tenants_platform_subdomain
            ON tenants(platform_subdomain);
    END IF;
END//
DELIMITER ;

CALL migrate_platform_subdomain();
DROP PROCEDURE IF EXISTS migrate_platform_subdomain;


-- ============================================================
-- 015_caddy_control_plane_state.sql
-- ============================================================

-- =========================================================
-- Migration 015: Caddy Control Plane State (DEPRECATED)
--
-- 说明：
-- 本迁移原设计用于 Caddy 动态配置推送的控制面状态追踪。
-- 在 V2 架构中，cms-router 已替代 Caddy 的 per-domain 路由，
-- Caddy 仅负责 TLS termination，无需动态配置推送。
--
-- 保留表结构用于审计历史记录，但这些表不再被新代码写入。
--
-- 修复记录（2026-04-14）：
-- MySQL 9.x (ERROR 3192) 不允许在 GENERATED STORED 列的基础列上
-- 添加 FOREIGN KEY。解决方案：改用 VIRTUAL GENERATED 列，
-- 放弃 FK 约束改用 KEY 索引 + 应用层保障参照完整性。
-- =========================================================

SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS caddy_site_state (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    source_type ENUM('platform_subdomain','custom_domain') NOT NULL,
    tenant_id BIGINT UNSIGNED NULL,
    tenant_domain_id BIGINT UNSIGNED NULL,

    -- 渲染快照（由 controller 维护）
    rendered_domain VARCHAR(255) NULL,
    normalized_domain VARCHAR(255) NULL,
    root_path VARCHAR(1024) NULL,

    -- 期望/应用状态（控制面语义）
    desired_present TINYINT(1) NOT NULL DEFAULT 1,
    desired_hash CHAR(64) NULL,
    applied_hash CHAR(64) NULL,
    generation BIGINT UNSIGNED NOT NULL DEFAULT 0,
    last_applied_generation BIGINT UNSIGNED NOT NULL DEFAULT 0,
    last_apply_result ENUM('unknown','success','failed','rollback') NOT NULL DEFAULT 'unknown',
    last_error TEXT NULL,
    last_applied_at DATETIME(3) NULL,

    -- 条件唯一约束辅助列（VIRTUAL：不占磁盘空间，兼容 FK 限制）
    platform_tenant_id BIGINT UNSIGNED
        GENERATED ALWAYS AS (
            CASE WHEN source_type = 'platform_subdomain' THEN tenant_id ELSE NULL END
        ) VIRTUAL,
    custom_domain_ref BIGINT UNSIGNED
        GENERATED ALWAYS AS (
            CASE WHEN source_type = 'custom_domain' THEN tenant_domain_id ELSE NULL END
        ) VIRTUAL,

    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    -- 索引：VIRTUAL 列在 MySQL 8+ / 9.x 可创建 secondary index
    UNIQUE KEY uk_caddy_site_state_platform (platform_tenant_id),
    UNIQUE KEY uk_caddy_site_state_custom (custom_domain_ref),
    UNIQUE KEY uk_caddy_site_state_domain (normalized_domain),
    KEY idx_caddy_site_state_tenant (tenant_id),
    KEY idx_caddy_site_state_td (tenant_domain_id),
    KEY idx_caddy_site_state_desired (desired_present),
    KEY idx_caddy_site_state_apply_result (last_apply_result),

    -- 注意：不再使用 FOREIGN KEY，改用应用层保障参照完整性。
    -- 原因：MySQL 9.x ERROR 3192 禁止在 GENERATED 列基础列上建 FK。

    CONSTRAINT chk_caddy_site_state_source_ref CHECK (
        (source_type = 'platform_subdomain' AND tenant_id IS NOT NULL AND tenant_domain_id IS NULL) OR
        (source_type = 'custom_domain' AND tenant_id IS NOT NULL AND tenant_domain_id IS NOT NULL)
    )
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS caddy_apply_log (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    caddy_site_state_id BIGINT UNSIGNED NULL,
    action ENUM('create','update','delete','reconcile','startup') NOT NULL,
    result ENUM('success','failed','rollback') NOT NULL,
    caddy_validate_ok TINYINT(1) NOT NULL DEFAULT 0,
    caddy_reload_ok TINYINT(1) NOT NULL DEFAULT 0,
    detail_json JSON NULL,
    error_message TEXT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    KEY idx_caddy_apply_log_site (caddy_site_state_id),
    KEY idx_caddy_apply_log_created (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 初始化投影（仅写控制面状态，不改变业务状态）

-- platform_subdomain: 仅为 active tenant 初始化一条状态记录
INSERT INTO caddy_site_state (
    source_type, tenant_id, tenant_domain_id,
    rendered_domain, normalized_domain, root_path,
    desired_present, generation, last_apply_result
)
SELECT
    'platform_subdomain',
    t.id,
    NULL,
    NULL,
    NULL,
    NULL,
    1,
    1,
    'unknown'
FROM tenants t
WHERE t.deleted_at IS NULL
  AND t.status = 'active'
  AND COALESCE(NULLIF(t.platform_subdomain, ''), t.slug) <> ''
ON DUPLICATE KEY UPDATE
    desired_present = VALUES(desired_present),
    generation = GREATEST(generation, VALUES(generation)),
    updated_at = CURRENT_TIMESTAMP(3);

-- custom_domain: 初始化状态
INSERT INTO caddy_site_state (
    source_type, tenant_id, tenant_domain_id,
    rendered_domain, normalized_domain, root_path,
    desired_present, generation, last_apply_result
)
SELECT
    'custom_domain',
    td.tenant_id,
    td.id,
    td.domain,
    LOWER(TRIM(BOTH '.' FROM td.domain)),
    NULL,
    CASE
        WHEN td.ssl_status = 'active'
         AND td.verified_at IS NOT NULL
         AND t.deleted_at IS NULL
         AND t.status = 'active'
        THEN 1 ELSE 0
    END AS desired_present,
    1,
    'unknown'
FROM tenant_domains td
JOIN tenants t ON t.id = td.tenant_id
ON DUPLICATE KEY UPDATE
    rendered_domain = VALUES(rendered_domain),
    normalized_domain = VALUES(normalized_domain),
    desired_present = VALUES(desired_present),
    generation = GREATEST(generation, VALUES(generation)),
    updated_at = CURRENT_TIMESTAMP(3);


-- ============================================================
-- 016_remove_handlebars_enum.sql
-- ============================================================

-- =========================================================
-- Migration 016: 移除 Handlebars 引擎支持，统一为 VARCHAR
--
-- 背景:
--   1. raymond (Go Handlebars) 库已归档，仅支持 Handlebars 3.0
--   2. Ghost {{#get}} helper 需要运行时 DB 查询，与 SSG 不兼容
--   3. 已从代码中完全移除 Handlebars 引擎，仅保留 Go html/template
--   4. Ghost/WordPress 仅保留内容导入，不再导入主题
-- =========================================================

-- 1. tenants.theme_engine: ENUM('go','handlebars') → VARCHAR(20)
ALTER TABLE tenants
    MODIFY COLUMN theme_engine VARCHAR(20) NOT NULL DEFAULT 'go';

-- 2. theme_marketplace.engine_type: ENUM('go','handlebars','dual') → VARCHAR(20)
ALTER TABLE theme_marketplace
    MODIFY COLUMN engine_type VARCHAR(20) NOT NULL DEFAULT 'go';

-- 3. build_notifications.type: ENUM → VARCHAR(20) (与 Go model 一致)
ALTER TABLE build_notifications
    MODIFY COLUMN `type` VARCHAR(20) NOT NULL;

-- 4. 清理：将任何残留的 handlebars/dual 值更新为 go
UPDATE tenants SET theme_engine = 'go' WHERE theme_engine != 'go';
UPDATE theme_marketplace SET engine_type = 'go' WHERE engine_type NOT IN ('go');


-- ============================================================
-- 017_paid_content_v2.sql
-- ============================================================

-- =========================================================
-- Migration 017: 付费内容 V2 — 访客等级 + 单篇购买
-- =========================================================

-- 1. visitor_plans 新增 tier_level (等级体系, per-creator)
--    0 = 通用订阅(任意订阅可见), 1+ = 等级从低到高
ALTER TABLE visitor_plans
    ADD COLUMN tier_level INT UNSIGNED NOT NULL DEFAULT 0 AFTER access_filter;

-- 2. contents 新增单篇定价字段
ALTER TABLE contents
    ADD COLUMN single_price DECIMAL(10,2) DEFAULT NULL AFTER pricing_rule,
    ADD COLUMN single_currency VARCHAR(8) DEFAULT 'CNY' AFTER single_price;

-- 3. 内容购买记录表
CREATE TABLE IF NOT EXISTS content_purchases (
    id           BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id    BIGINT UNSIGNED NOT NULL,
    content_id   BIGINT UNSIGNED NOT NULL,
    user_id      BIGINT UNSIGNED NOT NULL,
    order_id     BIGINT UNSIGNED NULL,
    amount       DECIMAL(10,2)  NOT NULL,
    currency     VARCHAR(8)     DEFAULT 'CNY',
    status       VARCHAR(20)    DEFAULT 'completed',
    purchased_at DATETIME(3)    NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    created_at   DATETIME(3)    NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    UNIQUE KEY uk_content_user (tenant_id, content_id, user_id),
    INDEX idx_cp_user (user_id, tenant_id),
    CONSTRAINT fk_cp_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


-- ============================================================
-- 018_platform_payment_site_configs.sql
-- ============================================================

-- Migration 018: Seed site_configs with platform payment gateway keys
-- These keys are managed by admin via /admin/configs (UI: 后台 > 支付设置)
-- Values are empty by default; admin must fill in their credentials.
-- Creator payment gateways are stored separately in tenants.settings JSON
-- and managed via creator center (/creator/payment-settings).

INSERT INTO site_configs (config_key, config_value, value_type, description)
VALUES
    -- Active provider selector
    ('payment.provider',                    '',      'string', '平台支付网关提供商 (stripe | paypal | x402)'),

    -- Stripe
    ('payment.stripe.secret_key',           '',      'string', 'Stripe Secret Key (sk_live_xxx 或 sk_test_xxx)'),
    ('payment.stripe.publishable_key',      '',      'string', 'Stripe Publishable Key (pk_live_xxx 或 pk_test_xxx)'),
    ('payment.stripe.webhook_secret',       '',      'string', 'Stripe Webhook Signing Secret (whsec_xxx)'),

    -- PayPal
    ('payment.paypal.client_id',            '',      'string', 'PayPal App Client ID'),
    ('payment.paypal.client_secret',        '',      'string', 'PayPal App Client Secret'),
    ('payment.paypal.sandbox',              'false', 'bool',   'PayPal 沙箱模式 (true/false)'),
    ('payment.paypal.webhook_id',           '',      'string', 'PayPal Webhook ID'),

    -- x402 (blockchain)
    ('payment.x402.recipient_address',      '',      'string', 'x402 收款钱包地址 (0x...)'),
    ('payment.x402.chain',                  'base',  'string', 'x402 链名称 (base | ethereum | base-sepolia)'),
    ('payment.x402.facilitator_url',        '',      'string', 'x402 Facilitator URL (留空使用默认)')

ON DUPLICATE KEY UPDATE config_key = config_key;


-- ============================================================
-- 019_ling_wallet_system.sql
-- ============================================================

-- =========================================================
-- Migration 019: 灵（Líng）虚拟货币与钱包体系
-- =========================================================
-- 参考 docs/design-ling-wallet.md
-- 创建 6 张钱包/收益/提现相关表，为 creator_plans 新增差异化费率字段，
-- 并在 site_configs 表中种入平台级灵配置项。

-- ---------------------------------------------------------
-- 1. user_wallets — 每个用户的灵钱包
-- ---------------------------------------------------------
CREATE TABLE IF NOT EXISTS user_wallets (
    id               BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    user_id          BIGINT UNSIGNED  NOT NULL UNIQUE,
    balance          BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    frozen_balance   BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    total_recharged  BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    total_spent      BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    created_at       DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at       DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
                                       ON UPDATE CURRENT_TIMESTAMP(3),
    INDEX idx_uw_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------
-- 2. wallet_transactions — 钱包流水（不可变）
-- ---------------------------------------------------------
CREATE TABLE IF NOT EXISTS wallet_transactions (
    id            BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    user_id       BIGINT UNSIGNED  NOT NULL,
    type          VARCHAR(32)      NOT NULL,
    amount        BIGINT           NOT NULL,
    balance_after BIGINT UNSIGNED  NOT NULL,
    ref_type      VARCHAR(32)      NULL,
    ref_id        BIGINT UNSIGNED  NULL,
    remark        VARCHAR(256)     NULL,
    created_at    DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    INDEX idx_wt_user (user_id, created_at),
    INDEX idx_wt_ref  (ref_type, ref_id),
    INDEX idx_wt_type (type)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------
-- 3. recharge_orders — 充值订单
-- ---------------------------------------------------------
CREATE TABLE IF NOT EXISTS recharge_orders (
    id              BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    order_no        VARCHAR(64)      NOT NULL UNIQUE,
    user_id         BIGINT UNSIGNED  NOT NULL,
    fiat_amount     DECIMAL(10,2)    NOT NULL,
    fiat_currency   VARCHAR(8)       NOT NULL DEFAULT 'CNY',
    ling_amount     BIGINT UNSIGNED  NOT NULL,
    exchange_rate   DECIMAL(10,4)    NOT NULL DEFAULT 1.0000,
    payment_channel VARCHAR(32)      NULL,
    provider_ref    VARCHAR(128)     NULL,
    status          VARCHAR(20)      NOT NULL DEFAULT 'pending',
    paid_at         DATETIME(3)      NULL,
    created_at      DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at      DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
                                     ON UPDATE CURRENT_TIMESTAMP(3),
    INDEX idx_ro_user (user_id, status),
    INDEX idx_ro_status (status, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------
-- 4. creator_earnings — 创作者收益汇总
-- ---------------------------------------------------------
CREATE TABLE IF NOT EXISTS creator_earnings (
    id                    BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    tenant_id             BIGINT UNSIGNED  NOT NULL UNIQUE,
    creator_id            BIGINT UNSIGNED  NOT NULL,
    available_ling        BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    frozen_ling           BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    total_earned_ling     BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    total_platform_fee    BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    total_withdrawn_ling  BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    created_at            DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at            DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
                                           ON UPDATE CURRENT_TIMESTAMP(3),
    INDEX idx_ce_creator (creator_id),
    CONSTRAINT fk_ce_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------
-- 5. creator_earning_records — 创作者收益明细
-- ---------------------------------------------------------
CREATE TABLE IF NOT EXISTS creator_earning_records (
    id            BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    tenant_id     BIGINT UNSIGNED  NOT NULL,
    creator_id    BIGINT UNSIGNED  NOT NULL,
    type          VARCHAR(32)      NOT NULL,
    gross_ling    BIGINT UNSIGNED  NOT NULL,
    fee_ling      BIGINT UNSIGNED  NOT NULL,
    fee_rate      DECIMAL(5,4)     NOT NULL,
    net_ling      BIGINT UNSIGNED  NOT NULL,
    payer_user_id BIGINT UNSIGNED  NULL,
    ref_type      VARCHAR(32)      NULL,
    ref_id        BIGINT UNSIGNED  NULL,
    created_at    DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    INDEX idx_cer_tenant (tenant_id, created_at),
    INDEX idx_cer_creator (creator_id, created_at),
    INDEX idx_cer_payer  (payer_user_id),
    INDEX idx_cer_ref    (ref_type, ref_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------
-- 6. withdrawal_requests — 创作者提现申请
-- ---------------------------------------------------------
CREATE TABLE IF NOT EXISTS withdrawal_requests (
    id                   BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    creator_id           BIGINT UNSIGNED  NOT NULL,
    tenant_id            BIGINT UNSIGNED  NOT NULL,
    ling_amount          BIGINT UNSIGNED  NOT NULL,
    exchange_rate        DECIMAL(10,4)    NOT NULL,
    fiat_amount_gross    DECIMAL(10,2)    NOT NULL,
    withdrawal_fee_rate  DECIMAL(5,4)     NOT NULL,
    withdrawal_fee_fiat  DECIMAL(10,2)    NOT NULL,
    fiat_amount_net      DECIMAL(10,2)    NOT NULL,
    fiat_currency        VARCHAR(8)       NOT NULL DEFAULT 'CNY',
    payment_channel      VARCHAR(32)      NULL,
    payment_account      VARCHAR(512)     NULL,
    status               VARCHAR(20)      NOT NULL DEFAULT 'pending',
    auto_approved        TINYINT(1)       NOT NULL DEFAULT 0,
    admin_note           VARCHAR(512)     NULL,
    processed_by         BIGINT UNSIGNED  NULL,
    processed_at         DATETIME(3)      NULL,
    created_at           DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at           DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
                                          ON UPDATE CURRENT_TIMESTAMP(3),
    INDEX idx_wr_creator (creator_id, status),
    INDEX idx_wr_tenant  (tenant_id),
    INDEX idx_wr_status  (status, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------
-- 7. creator_plans 新增差异化手续费字段（决策 #2）
--    NULL 表示使用全局 platform.ling.creator_fee_rate
-- ---------------------------------------------------------
ALTER TABLE creator_plans
    ADD COLUMN earning_fee_rate DECIMAL(5,4) DEFAULT NULL
        COMMENT '平台手续费率覆盖：NULL 使用全局 platform.ling.creator_fee_rate'
        AFTER features;

-- ---------------------------------------------------------
-- 8. tenants 为访客付费通道新增 admin 可控字段（决策 #7）
--    disable_ling=1 时该创作者的访客订阅/单篇购买回退直连创作者自配网关；
--    仅 admin 可修改（业务层控制权限）。
-- ---------------------------------------------------------
ALTER TABLE tenants
    ADD COLUMN ling_disabled TINYINT(1) NOT NULL DEFAULT 0
        COMMENT '是否禁用灵支付（访客支付回退直连网关），仅 admin 可设'
        AFTER plan_expires_at;

-- ---------------------------------------------------------
-- 9. site_configs 种入平台级灵配置项
-- ---------------------------------------------------------
INSERT INTO site_configs (config_key, config_value, value_type, description)
VALUES
    ('platform.ling.name',                      '灵',      'string', '虚拟货币显示名称'),
    ('platform.ling.symbol',                    '✦',       'string', '虚拟货币界面符号'),
    ('platform.ling.exchange_rate',             '1.0000',  'string', '1 CNY = N 灵 汇率'),
    ('platform.ling.min_recharge',              '10',      'int',    '单次最低充值（灵）'),
    ('platform.ling.max_recharge',              '50000',   'int',    '单次最高充值（灵）'),
    ('platform.ling.creator_fee_rate',          '0.1000',  'string', '平台手续费率（0~1，创作者收入扣除）'),
    ('platform.ling.withdrawal_fee_rate',       '0.0100',  'string', '提现税务/手续费率（0~1）'),
    ('platform.ling.min_withdrawal',            '100',     'int',    '最低单次提现金额（灵）'),
    ('platform.ling.withdrawal_require_approval','true',   'bool',   '提现是否一律需要管理员审批'),
    ('platform.ling.withdrawal_auto_threshold', '0',       'int',    '自动审批阈值（灵），<= 此值且非 require_approval 时自动打款；0 表示关闭自动审批'),
    ('platform.ling.visitor_pay_with_ling',     'true',    'bool',   '访客付费是否走灵体系（false 全局回退到旧逻辑）')
ON DUPLICATE KEY UPDATE config_key = config_key;


-- ============================================================
-- 020_import_size_config.sql
-- ============================================================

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


-- ============================================================
-- 021_media_upload_size_config.sql
-- ============================================================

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

