-- ─────────────────────────────────────────────────────────────────────────────
-- CMS Init Schema — represents final state after all migrations (001–023)
-- Date: 2026-04-23
-- Engine: InnoDB | Charset: utf8mb4 | MySQL 8.0+
--
-- Usage:
--   mysql -u <user> -p <database> < init.sql
--
-- Tables in dependency order (no FK violations on fresh install).
-- ─────────────────────────────────────────────────────────────────────────────

SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

-- ─────────────────────────────────────────────────────────────────────────────
-- 1. users
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `users` (
    `id`                  BIGINT          NOT NULL AUTO_INCREMENT,
    `uuid`                VARCHAR(36)     NOT NULL,
    `username`            VARCHAR(64)     NOT NULL,
    `email`               VARCHAR(255)    NOT NULL,
    `password`            VARCHAR(255)    NOT NULL COMMENT 'bcrypt hash',
    `display_name`        VARCHAR(128)    NULL DEFAULT NULL,
    `avatar_url`          VARCHAR(512)    NULL DEFAULT NULL,
    `status`              ENUM('active','disabled','banned','deactivated') NOT NULL DEFAULT 'active',
    `is_creator`          BOOLEAN         NOT NULL DEFAULT FALSE,
    `creator_verified_at` TIMESTAMP       NULL DEFAULT NULL,
    `email_verified_at`   DATETIME        NULL DEFAULT NULL,
    `deactivated_at`      DATETIME        NULL DEFAULT NULL COMMENT 'self-service closure time; erased after retention (report 12 §P1)',
    `last_login_at`       DATETIME        NULL DEFAULT NULL,
    `login_fail_count`    TINYINT         NOT NULL DEFAULT 0,
    `locked_until`        DATETIME        NULL DEFAULT NULL,
    `token_version`       INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT 'bumped on password change/reset to revoke refresh tokens',
    `created_at`          DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`          DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at`          DATETIME        NULL DEFAULT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_users_uuid` (`uuid`),
    UNIQUE KEY `uk_users_username` (`username`),
    UNIQUE KEY `uk_users_email` (`email`),
    INDEX `idx_users_email` (`email`),
    INDEX `idx_users_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 1b. password_reset_tokens (forgot-password flow)
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `password_reset_tokens` (
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `user_id`    BIGINT          NOT NULL,
    `token_hash` CHAR(64)        NOT NULL COMMENT 'sha256 hex of the emailed token',
    `expires_at` DATETIME        NOT NULL,
    `used_at`    DATETIME        NULL DEFAULT NULL,
    `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_prt_token` (`token_hash`),
    INDEX `idx_prt_user` (`user_id`),
    CONSTRAINT `fk_prt_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 1c. email_verification_tokens (report 12 §P1 — hard-gate email verification)
CREATE TABLE IF NOT EXISTS `email_verification_tokens` (
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `user_id`    BIGINT          NOT NULL,
    `token_hash` CHAR(64)        NOT NULL COMMENT 'sha256 hex of the emailed token',
    `expires_at` DATETIME        NOT NULL,
    `used_at`    DATETIME        NULL DEFAULT NULL,
    `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_evt_token` (`token_hash`),
    INDEX `idx_evt_user` (`user_id`),
    CONSTRAINT `fk_evt_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 1d. magic_link_tokens (passwordless login)
CREATE TABLE IF NOT EXISTS `magic_link_tokens` (
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `user_id`    BIGINT          NOT NULL,
    `token_hash` CHAR(64)        NOT NULL COMMENT 'sha256 hex of the emailed token',
    `expires_at` DATETIME        NOT NULL,
    `used_at`    DATETIME        NULL DEFAULT NULL,
    `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_mlt_token` (`token_hash`),
    INDEX `idx_mlt_user` (`user_id`),
    CONSTRAINT `fk_mlt_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 2. roles
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `roles` (
    `id`           INT             NOT NULL AUTO_INCREMENT,
    `name`         VARCHAR(64)     NOT NULL COMMENT 'super_admin|admin|editor|author|member|creator',
    `display_name` VARCHAR(128)    NULL DEFAULT NULL,
    `description`  TEXT            NULL,
    `created_at`   DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_roles_name` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 3. user_roles
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `user_roles` (
    `user_id`   BIGINT  NOT NULL,
    `role_id`   INT     NOT NULL,
    PRIMARY KEY (`user_id`, `role_id`),
    CONSTRAINT `fk_user_roles_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_user_roles_role` FOREIGN KEY (`role_id`) REFERENCES `roles` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 4. site_configs
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `site_configs` (
    `id`           INT             NOT NULL AUTO_INCREMENT,
    `config_key`   VARCHAR(128)    NOT NULL,
    `config_value` TEXT            NULL,
    `value_type`   ENUM('string','int','bool','json') NOT NULL DEFAULT 'string',
    `description`  VARCHAR(256)    NULL DEFAULT NULL,
    `updated_by`   BIGINT          NULL DEFAULT NULL,
    `updated_at`   DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_site_configs_key` (`config_key`),
    CONSTRAINT `fk_site_configs_updated_by` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 5. audit_logs
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `audit_logs` (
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

-- ─────────────────────────────────────────────────────────────────────────────
-- 6. subscription_products
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `subscription_products` (
    `id`            INT             NOT NULL AUTO_INCREMENT,
    `name`          VARCHAR(255)    NOT NULL,
    `description`   TEXT            NULL,
    `type`          ENUM('one_time','recurring') NOT NULL,
    `price`         BIGINT          NOT NULL,
    `currency`      VARCHAR(8)      NOT NULL DEFAULT 'CNY',
    `duration_days` INT             NULL DEFAULT NULL,
    `billing_cycle` ENUM('monthly','quarterly','yearly') NULL DEFAULT NULL,
    `auto_renew`    TINYINT         NOT NULL DEFAULT 0,
    `access_grant`  JSON            NULL,
    `tier`          VARCHAR(64)     NOT NULL DEFAULT '',
    `status`        ENUM('active','inactive','archived') NOT NULL DEFAULT 'active',
    `created_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 7. orders
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `orders` (
    `id`               BIGINT          NOT NULL AUTO_INCREMENT,
    `order_no`         VARCHAR(64)     NOT NULL,
    `user_id`          BIGINT          NOT NULL,
    `tenant_id`        BIGINT UNSIGNED NULL DEFAULT NULL,
    `product_id`       INT             NOT NULL,
    `amount`           BIGINT          NOT NULL,
    `currency`         VARCHAR(8)      NOT NULL DEFAULT 'CNY',
    `status`           ENUM('pending','paid','failed','refunded','cancelled') NOT NULL DEFAULT 'pending',
    `payment_channel`  VARCHAR(64)     NULL DEFAULT NULL,
    `payment_trade_no` VARCHAR(128)    NULL DEFAULT NULL,
    `paid_at`          DATETIME        NULL DEFAULT NULL,
    `refunded_at`      DATETIME        NULL DEFAULT NULL,
    `idempotency_key`  VARCHAR(128)    NOT NULL,
    `extra`            JSON            NULL,
    `source`           VARCHAR(32)     DEFAULT 'platform',
    `created_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_orders_order_no` (`order_no`),
    UNIQUE KEY `uk_orders_idempotency_key` (`idempotency_key`),
    INDEX `idx_orders_user_id` (`user_id`),
    INDEX `idx_orders_tenant` (`tenant_id`),
    INDEX `idx_orders_status` (`status`),
    CONSTRAINT `fk_orders_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT `fk_orders_product` FOREIGN KEY (`product_id`) REFERENCES `subscription_products` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 8. subscriptions
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `subscriptions` (
    `id`              BIGINT          NOT NULL AUTO_INCREMENT,
    `user_id`         BIGINT          NOT NULL,
    `product_id`      INT             NOT NULL,
    `order_id`        BIGINT          NOT NULL,
    `status`          ENUM('pending','active','trialing','grace_period','expired','canceled','past_due','refunded','suspended') NOT NULL DEFAULT 'pending',
    `tier`            VARCHAR(64)     NOT NULL DEFAULT '',
    `started_at`      DATETIME        NULL DEFAULT NULL,
    `expires_at`      DATETIME        NULL DEFAULT NULL,
    `canceled_at`     DATETIME        NULL DEFAULT NULL,
    `external_sub_id` VARCHAR(128)    NULL DEFAULT NULL,
    `created_at`      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    INDEX `idx_subscriptions_user_id` (`user_id`),
    INDEX `idx_subscriptions_status` (`status`),
    CONSTRAINT `fk_subscriptions_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT `fk_subscriptions_product` FOREIGN KEY (`product_id`) REFERENCES `subscription_products` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT `fk_subscriptions_order` FOREIGN KEY (`order_id`) REFERENCES `orders` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 9. categories
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `categories` (
    `id`          INT             NOT NULL AUTO_INCREMENT,
    `tenant_id`   BIGINT UNSIGNED NOT NULL DEFAULT 0,
    `name`        VARCHAR(128)    NOT NULL,
    `slug`        VARCHAR(128)    NOT NULL,
    `parent_id`   INT             NULL DEFAULT NULL,
    `description` TEXT            NULL,
    `sort_order`  INT             NOT NULL DEFAULT 0,
    `created_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_tenant_cat_slug` (`tenant_id`, `slug`),
    INDEX `idx_categories_parent_id` (`parent_id`),
    INDEX `idx_categories_tenant` (`tenant_id`),
    CONSTRAINT `fk_categories_parent` FOREIGN KEY (`parent_id`) REFERENCES `categories` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 10. tags
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `tags` (
    `id`         INT             NOT NULL AUTO_INCREMENT,
    `tenant_id`  BIGINT UNSIGNED NOT NULL DEFAULT 0,
    `name`       VARCHAR(128)    NOT NULL,
    `slug`       VARCHAR(128)    NOT NULL,
    `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_tags_name` (`name`),
    UNIQUE KEY `uk_tenant_tag_slug` (`tenant_id`, `slug`),
    INDEX `idx_tags_tenant` (`tenant_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 11. media
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `media` (
    `id`           BIGINT          NOT NULL AUTO_INCREMENT,
    `tenant_id`    BIGINT UNSIGNED NOT NULL DEFAULT 0,
    `uuid`         VARCHAR(36)     NOT NULL,
    `uploader_id`  BIGINT          NULL DEFAULT NULL,
    `filename`     VARCHAR(255)    NOT NULL,
    `storage_path` VARCHAR(512)    NOT NULL,
    `public_url`   VARCHAR(512)    NULL DEFAULT NULL,
    `mime_type`    VARCHAR(128)    NOT NULL,
    `file_size`    BIGINT          NOT NULL DEFAULT 0,
    `width`        INT             NULL DEFAULT NULL,
    `height`       INT             NULL DEFAULT NULL,
    `duration_ms`  BIGINT          NULL DEFAULT NULL,
    `metadata_json` JSON           NULL,
    `alt_text`     VARCHAR(512)    NULL DEFAULT NULL,
    `access_level` ENUM('public','login_required','subscribed','purchased') NOT NULL DEFAULT 'public',
    `created_at`   DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `deleted_at`   DATETIME        NULL DEFAULT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_media_uuid` (`uuid`),
    INDEX `idx_media_tenant` (`tenant_id`),
    INDEX `idx_media_tenant_mime` (`tenant_id`, `mime_type`),
    INDEX `idx_media_uploader_id` (`uploader_id`),
    CONSTRAINT `fk_media_uploader` FOREIGN KEY (`uploader_id`) REFERENCES `users` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 12. contents
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `contents` (
    `id`              BIGINT          NOT NULL AUTO_INCREMENT,
    `uuid`            VARCHAR(36)     NOT NULL,
    `tenant_id`       BIGINT UNSIGNED NOT NULL DEFAULT 0,
    `title`           VARCHAR(512)    NOT NULL,
    `slug`            VARCHAR(255)    NOT NULL,
    `excerpt`         TEXT            NULL,
    `cover_image_url` VARCHAR(512)    NULL DEFAULT NULL,
    `author_id`       BIGINT          NOT NULL,
    `type`            ENUM('post','page','article','creator_content','custom') NOT NULL DEFAULT 'post',
    `content_kind`    VARCHAR(32)     NOT NULL DEFAULT 'article',
    `status`          ENUM('draft','review','scheduled','published','archived','hidden','deleted') NOT NULL DEFAULT 'draft',
    `render_mode`     ENUM('static','dynamic','hybrid') NOT NULL DEFAULT 'static',
    `visibility`      ENUM('public','login_required','subscribed','subscribers_only','subscription_required','tier_required','purchased','hidden') NOT NULL DEFAULT 'public',
    `admin_note`      TEXT            NULL COMMENT '管理员隐藏/关闭理由 (创作者可见)',
    `access_policy`   JSON            NULL,
    `pricing_rule`    JSON            NULL,
    `single_price`    BIGINT          DEFAULT NULL,
    `single_currency` VARCHAR(8)      DEFAULT 'CNY',
    `block_file_path` VARCHAR(512)    NULL DEFAULT NULL,
    `content_hash`    VARCHAR(64)     NULL DEFAULT NULL,
    `language`        VARCHAR(16)     NOT NULL DEFAULT 'zh',
    `version`         INT UNSIGNED    NOT NULL DEFAULT 1,
    `seo_meta`        JSON            NULL,
    -- Theme fallback architecture P0 (migration 026):
    `layout`          VARCHAR(64)     NULL DEFAULT NULL COMMENT 'Hugo front matter layout',
    `meta_json`       TEXT            NULL DEFAULT NULL COMMENT '主题特定 front matter (JSON)',
    `source_path`     VARCHAR(1024)   NULL DEFAULT NULL,
    `logical_path`    VARCHAR(1024)   NULL DEFAULT NULL,
    `bundle_kind`     VARCHAR(32)     NULL DEFAULT NULL,
    `section_path`    VARCHAR(512)    NULL DEFAULT NULL,
    `source_front_matter` JSON        NULL,
    `source_format`   VARCHAR(32)     NULL DEFAULT NULL,
    `workspace_revision_id` BIGINT UNSIGNED NULL DEFAULT NULL,
    `published_at`    DATETIME        NULL DEFAULT NULL,
    `scheduled_at`    DATETIME        NULL DEFAULT NULL,
    `expired_at`      DATETIME        NULL DEFAULT NULL,
    `created_at`      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at`      DATETIME        NULL DEFAULT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_contents_uuid` (`uuid`),
    UNIQUE KEY `uk_tenant_slug` (`tenant_id`, `slug`),
    INDEX `idx_contents_tenant` (`tenant_id`),
    INDEX `idx_contents_author_id` (`author_id`),
    INDEX `idx_contents_type` (`type`),
    INDEX `idx_contents_status` (`status`),
    INDEX `idx_contents_tenant_kind_status` (`tenant_id`, `content_kind`, `status`),
    INDEX `idx_contents_tenant_type_kind` (`tenant_id`, `type`, `content_kind`),
    INDEX `idx_contents_visibility` (`visibility`),
    INDEX `idx_contents_published_at` (`published_at`),
    INDEX `idx_contents_created_at` (`created_at`),
    INDEX `idx_contents_revision` (`workspace_revision_id`),
    INDEX `idx_contents_bundle_kind` (`bundle_kind`),
    INDEX `idx_contents_tenant_logical` (`tenant_id`, `logical_path`(255)),
    CONSTRAINT `fk_contents_author` FOREIGN KEY (`author_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 13. content_versions
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `content_versions` (
    `id`              BIGINT          NOT NULL AUTO_INCREMENT,
    `content_id`      BIGINT          NOT NULL,
    `version`         INT             NOT NULL,
    `title`           VARCHAR(512)    NOT NULL,
    `block_file_path` VARCHAR(512)    NULL DEFAULT NULL,
    `content_hash`    VARCHAR(64)     NULL DEFAULT NULL,
    `snapshot_json`   JSON            NULL,
    `commit_hash`     VARCHAR(40)     NULL DEFAULT NULL,
    `editor_id`       BIGINT          NULL DEFAULT NULL,
    `change_note`     VARCHAR(256)    NULL DEFAULT NULL,
    `created_at`      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_content_versions_content_version` (`content_id`, `version`),
    CONSTRAINT `fk_content_versions_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_content_versions_editor` FOREIGN KEY (`editor_id`) REFERENCES `users` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 14. content_categories
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `content_categories` (
    `content_id`  BIGINT  NOT NULL,
    `category_id` INT     NOT NULL,
    PRIMARY KEY (`content_id`, `category_id`),
    CONSTRAINT `fk_content_categories_content`  FOREIGN KEY (`content_id`)  REFERENCES `contents` (`id`)    ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_content_categories_category` FOREIGN KEY (`category_id`) REFERENCES `categories` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 15. content_tags
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `content_tags` (
    `content_id` BIGINT  NOT NULL,
    `tag_id`     INT     NOT NULL,
    PRIMARY KEY (`content_id`, `tag_id`),
    CONSTRAINT `fk_content_tags_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_content_tags_tag`     FOREIGN KEY (`tag_id`)     REFERENCES `tags` (`id`)     ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 15a. content_media — media bindings for article/post/photo/video composers
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `content_media` (
    `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`     BIGINT UNSIGNED NOT NULL,
    `content_id`    BIGINT UNSIGNED NOT NULL,
    `media_id`      BIGINT UNSIGNED NOT NULL,
    `role`          VARCHAR(32)     NOT NULL DEFAULT 'body',
    `sort_order`    INT             NOT NULL DEFAULT 0,
    `metadata_json` JSON            NULL,
    `created_at`    TIMESTAMP       DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_content_media_role_order` (`content_id`, `role`, `sort_order`),
    KEY `idx_content_media_content` (`content_id`),
    KEY `idx_content_media_media` (`media_id`),
    KEY `idx_content_media_tenant_role` (`tenant_id`, `role`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 15b. content_curations — editorial featured/recommended/pinned (see report 11 §C)
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `content_curations` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `content_id`  BIGINT          NOT NULL,
    `owner_type`  VARCHAR(16)     NOT NULL COMMENT 'creator | platform',
    `tenant_id`   BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT 'creator: site; platform: 0',
    `kind`        VARCHAR(16)     NOT NULL COMMENT 'featured | recommended | pinned',
    `scope_type`  VARCHAR(16)     NOT NULL COMMENT 'global | category | tag',
    `scope_id`    INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT 'creator: local category/tag id; 0 for global',
    `scope_key`   VARCHAR(128)    NOT NULL DEFAULT '' COMMENT 'slug for the scope term; platform matches across tenants by slug',
    `sort_order`  INT             NOT NULL DEFAULT 0,
    `starts_at`   DATETIME        NULL DEFAULT NULL,
    `ends_at`     DATETIME        NULL DEFAULT NULL,
    `created_by`  BIGINT          NOT NULL DEFAULT 0,
    `created_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_curation` (`content_id`, `owner_type`, `tenant_id`, `kind`, `scope_type`, `scope_id`, `scope_key`),
    INDEX `idx_curation_lookup` (`owner_type`, `tenant_id`, `kind`, `scope_type`, `scope_id`, `sort_order`),
    INDEX `idx_curation_scope_key` (`owner_type`, `kind`, `scope_type`, `scope_key`, `sort_order`),
    INDEX `idx_curation_content` (`content_id`),
    CONSTRAINT `fk_curation_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 15c. tenant_members / tenant_member_invites — collaborators (report 11 §B)
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `tenant_members` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`   BIGINT UNSIGNED NOT NULL,
    `user_id`     BIGINT          NOT NULL,  -- matches users.id (signed)
    `role`        ENUM('admin','editor','author') NOT NULL DEFAULT 'author',
    `status`      ENUM('active','suspended','revoked') NOT NULL DEFAULT 'active',
    `invited_by`  BIGINT          NOT NULL DEFAULT 0,
    `created_at`  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_tenant_user` (`tenant_id`, `user_id`),
    INDEX `idx_member_user` (`user_id`),
    INDEX `idx_member_tenant` (`tenant_id`),
    CONSTRAINT `fk_member_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE CASCADE,
    CONSTRAINT `fk_member_user`   FOREIGN KEY (`user_id`)   REFERENCES `users` (`id`)   ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `tenant_member_invites` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`   BIGINT UNSIGNED NOT NULL,
    `email`       VARCHAR(255) NOT NULL,
    `role`        ENUM('admin','editor','author') NOT NULL DEFAULT 'author',
    `token`       VARCHAR(64) NOT NULL,
    `status`      ENUM('pending','accepted','revoked','expired') NOT NULL DEFAULT 'pending',
    `expires_at`  DATETIME NOT NULL,
    `accepted_at` DATETIME NULL DEFAULT NULL,
    `accepted_by` BIGINT       NULL DEFAULT NULL,  -- matches users.id (signed)
    `invited_by`  BIGINT       NOT NULL DEFAULT 0,
    `created_at`  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_invite_token` (`token`),
    INDEX `idx_invite_tenant` (`tenant_id`),
    INDEX `idx_invite_email` (`email`),
    CONSTRAINT `fk_invite_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 16. comments
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `comments` (
    `id`          BIGINT          NOT NULL AUTO_INCREMENT,
    `tenant_id`   BIGINT UNSIGNED NOT NULL DEFAULT 0,
    `content_id`  BIGINT          NOT NULL,
    `user_id`     BIGINT          NULL DEFAULT NULL,
    `guest_name`  VARCHAR(128)    NULL DEFAULT NULL,
    `guest_email` VARCHAR(255)    NULL DEFAULT NULL,
    `body`        TEXT            NOT NULL,
    `status`      ENUM('pending','approved','rejected','spam','deleted') NOT NULL DEFAULT 'pending',
    `parent_id`   BIGINT          NULL DEFAULT NULL,
    `ip_address`  VARCHAR(64)     NULL DEFAULT NULL,
    `created_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    INDEX `idx_comments_tenant` (`tenant_id`),
    INDEX `idx_comments_content_id` (`content_id`),
    INDEX `idx_comments_parent_id` (`parent_id`),
    CONSTRAINT `fk_comments_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_comments_user`    FOREIGN KEY (`user_id`)    REFERENCES `users` (`id`)    ON DELETE SET NULL ON UPDATE CASCADE,
    CONSTRAINT `fk_comments_parent`  FOREIGN KEY (`parent_id`)  REFERENCES `comments` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 17. reactions
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `reactions` (
    `id`         BIGINT          NOT NULL AUTO_INCREMENT,
    `content_id` BIGINT          NOT NULL,
    `user_id`    BIGINT          NOT NULL,
    `type`       ENUM('like','dislike') NOT NULL,
    `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_reactions_user_content` (`user_id`, `content_id`),
    INDEX `idx_reactions_content_id` (`content_id`),
    CONSTRAINT `fk_reactions_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_reactions_user`    FOREIGN KEY (`user_id`)    REFERENCES `users` (`id`)    ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 18. reaction_counts
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `reaction_counts` (
    `content_id`    BIGINT  NOT NULL,
    `like_count`    BIGINT  NOT NULL DEFAULT 0,
    `dislike_count` BIGINT  NOT NULL DEFAULT 0,
    `updated_at`    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`content_id`),
    CONSTRAINT `fk_reaction_counts_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 19. creator_applications
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `creator_applications` (
    `id`               BIGINT AUTO_INCREMENT PRIMARY KEY,
    `user_id`          BIGINT          NOT NULL,
    `status`           ENUM('pending','approved','rejected') DEFAULT 'pending',
    `application_text` TEXT            NULL,
    `portfolio_urls`   JSON            NULL,
    `reviewer_id`      BIGINT          NULL,
    `review_note`      TEXT            NULL,
    `reviewed_at`      TIMESTAMP       NULL,
    `created_at`       TIMESTAMP       DEFAULT CURRENT_TIMESTAMP,
    INDEX `idx_status` (`status`),
    INDEX `idx_user` (`user_id`),
    CONSTRAINT `fk_creator_applications_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 20. creator_invitations
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `creator_invitations` (
    `id`         BIGINT AUTO_INCREMENT PRIMARY KEY,
    `code`       VARCHAR(32)  NOT NULL UNIQUE,
    `created_by` BIGINT       NOT NULL,
    `used_by`    BIGINT       NULL,
    `max_uses`   INT          DEFAULT 1,
    `use_count`  INT          DEFAULT 0,
    `expires_at` TIMESTAMP    NULL,
    `created_at` TIMESTAMP    DEFAULT CURRENT_TIMESTAMP,
    INDEX `idx_code` (`code`),
    CONSTRAINT `fk_creator_invitations_created_by` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 21. follows
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `follows` (
    `follower_id`  BIGINT    NOT NULL,
    `following_id` BIGINT    NOT NULL,
    `created_at`   TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`follower_id`, `following_id`),
    INDEX `idx_following` (`following_id`),
    CONSTRAINT `fk_follows_follower`  FOREIGN KEY (`follower_id`)  REFERENCES `users` (`id`) ON DELETE CASCADE,
    CONSTRAINT `fk_follows_following` FOREIGN KEY (`following_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 22. user_stats
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `user_stats` (
    `user_id`              BIGINT  PRIMARY KEY,
    `follower_count`       INT     DEFAULT 0,
    `following_count`      INT     DEFAULT 0,
    `post_count`           INT     DEFAULT 0,
    `total_likes_received` INT     DEFAULT 0,
    `total_views`          INT     DEFAULT 0,
    `updated_at`           TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT `fk_user_stats_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 23. creator_plans
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `creator_plans` (
    `id`               INT UNSIGNED    AUTO_INCREMENT PRIMARY KEY,
    `name`             VARCHAR(64)     NOT NULL,
    `slug`             VARCHAR(64)     NOT NULL UNIQUE,
    `description`      TEXT            NULL,
    `price`            BIGINT          NOT NULL DEFAULT 0,
    `currency`         VARCHAR(8)      NOT NULL DEFAULT 'CNY',
    `billing_cycle`    ENUM('monthly','quarterly','yearly','lifetime','free') NOT NULL DEFAULT 'free',
    `trial_days`       INT UNSIGNED    NOT NULL DEFAULT 0,
    `features`         JSON            NOT NULL,
    `earning_fee_rate` DECIMAL(5,4)    DEFAULT NULL COMMENT '平台手续费率覆盖：NULL 使用全局 platform.ling.creator_fee_rate',
    `sort_order`       INT UNSIGNED    NOT NULL DEFAULT 0,
    `is_default`       TINYINT(1)      NOT NULL DEFAULT 0,
    `highlight`        TINYINT(1)      NOT NULL DEFAULT 0,
    `status`           ENUM('active','inactive','archived') NOT NULL DEFAULT 'active',
    `created_at`       TIMESTAMP       DEFAULT CURRENT_TIMESTAMP,
    `updated_at`       TIMESTAMP       DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ─────────────────────────────────────────────────────────────────────────────
-- 24. tenants  (theme_* and git_* columns removed in migration 022)
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `tenants` (
    `id`                  BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `uuid`                VARCHAR(36)     NOT NULL UNIQUE,
    `creator_id`          BIGINT UNSIGNED NOT NULL UNIQUE,
    `slug`                VARCHAR(64)     NOT NULL UNIQUE,
    `platform_subdomain`  VARCHAR(64)     NULL,

    -- 品牌
    `name`                VARCHAR(255)    NOT NULL,
    `tagline`             VARCHAR(255)    NULL,
    `description`         TEXT            NULL,
    `logo_url`            VARCHAR(512)    NULL,
    `favicon_url`         VARCHAR(512)    NULL,
    `cover_url`           VARCHAR(512)    NULL,
    `accent_color`        VARCHAR(7)      DEFAULT '#15803d',

    -- 配置
    `plan`                VARCHAR(20)     NOT NULL DEFAULT 'free',
    `plan_id`             INT UNSIGNED    DEFAULT NULL,
    `plan_expires_at`     TIMESTAMP       NULL,
    `ling_disabled`       TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '是否禁用灵支付（访客支付回退直连网关），仅 admin 可设',
    `status`              VARCHAR(20)     NOT NULL DEFAULT 'active',
    `language`            VARCHAR(10)     NOT NULL DEFAULT 'zh',
    `timezone`            VARCHAR(64)     DEFAULT 'Asia/Shanghai',
    `locale`              VARCHAR(10)     DEFAULT 'zh-CN',
    `per_page`            INT UNSIGNED    DEFAULT 10,

    -- 审核与管控 (migration 007)
    `content_moderation`  ENUM('inherit','required','off') NOT NULL DEFAULT 'inherit' COMMENT '内容审核: inherit=继承平台默认, required=强制审核, off=无需审核',
    `comment_moderation`  ENUM('inherit','required','off') NOT NULL DEFAULT 'inherit' COMMENT '评论审核: 同上',
    `suspend_reason`      TEXT            NULL COMMENT '管理员关闭理由 (创作者可见)',
    `suspend_message`     TEXT            NULL COMMENT '访客看到的友好提示',

    -- SEO & 社交 & 功能 (JSON 配置)
    `settings`            JSON            NULL,

    `created_at`          DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at`          DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    `deleted_at`          DATETIME(3)     NULL,

    UNIQUE KEY `idx_tenants_platform_subdomain` (`platform_subdomain`),
    INDEX `idx_tenants_creator` (`creator_id`),
    INDEX `idx_tenants_status_plan` (`status`, `plan`),
    INDEX `idx_tenants_slug` (`slug`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 25. tenant_domains
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `tenant_domains` (
    `id`           BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `tenant_id`    BIGINT UNSIGNED NOT NULL,
    `domain`       VARCHAR(255)    NOT NULL UNIQUE,
    `is_primary`   TINYINT(1)      DEFAULT 0,
    `verify_token` VARCHAR(64)     NOT NULL,
    `ssl_status`   ENUM('pending','verifying','provisioning','active','failed') DEFAULT 'pending',
    `verified_at`  DATETIME(3)     NULL,
    `last_check_at` DATETIME(3)    NULL,
    `created_at`   DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at`   DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    INDEX `idx_td_tenant` (`tenant_id`),
    CONSTRAINT `fk_td_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 26. tenant_theme_config  (split from tenants in migration 022)
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `tenant_theme_config` (
    `tenant_id`    BIGINT UNSIGNED NOT NULL,
    `theme_mode`   ENUM('platform','marketplace','custom') NOT NULL DEFAULT 'platform',
    `theme_engine` VARCHAR(20)     NOT NULL DEFAULT 'go',
    `theme_id`     BIGINT UNSIGNED NULL,
    `theme_name`   VARCHAR(128)    NOT NULL DEFAULT 'default',
    `theme_params` JSON            NULL,
    `custom_css`   TEXT            NULL,
    `updated_at`   DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`tenant_id`),
    CONSTRAINT `fk_ttc_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 27. tenant_git_config  (split from tenants in migration 022)
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `tenant_git_config` (
    `tenant_id`      BIGINT UNSIGNED NOT NULL,
    `repo_url`       VARCHAR(512)    NULL,
    `branch`         VARCHAR(128)    NOT NULL DEFAULT 'main',
    `deploy_key_enc` TEXT            NULL COMMENT 'AES-encrypted deploy private key',
    `webhook_secret` VARCHAR(128)    NULL,
    `sync_enabled`   TINYINT(1)      NOT NULL DEFAULT 0,
    `last_synced_at` DATETIME(3)     NULL,
    `last_commit`    VARCHAR(40)     NULL,
    `created_at`     DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at`     DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`tenant_id`),
    CONSTRAINT `fk_tgc_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 27b. tenant_site_workspaces
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `tenant_site_workspaces` (
    `id`                 BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`          BIGINT UNSIGNED NOT NULL,
    `mode`               VARCHAR(32)     NOT NULL DEFAULT 'managed_theme',
    `source_type`        VARCHAR(32)     NOT NULL DEFAULT 'platform_theme',
    `active_revision_id` BIGINT UNSIGNED NULL DEFAULT NULL,
    `base_theme_id`      BIGINT UNSIGNED NULL DEFAULT NULL,
    `base_theme_name`    VARCHAR(128)    NULL DEFAULT NULL,
    `import_artifact_id` BIGINT UNSIGNED NULL DEFAULT NULL,
    `repo_url`           VARCHAR(512)    NULL DEFAULT NULL,
    `repo_branch`        VARCHAR(128)    NULL DEFAULT NULL,
    `workspace_status`   VARCHAR(32)     NOT NULL DEFAULT 'active',
    `capabilities_json`  JSON            NULL,
    `settings_json`      JSON            NULL,
    `created_at`         DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at`         DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_workspace_tenant` (`tenant_id`),
    KEY `idx_workspace_mode` (`mode`),
    KEY `idx_workspace_status` (`workspace_status`),
    KEY `idx_workspace_artifact` (`import_artifact_id`),
    CONSTRAINT `fk_workspace_tenant`
        FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 27c. tenant_workspace_revisions
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `tenant_workspace_revisions` (
    `id`                 BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `workspace_id`       BIGINT UNSIGNED NOT NULL,
    `tenant_id`          BIGINT UNSIGNED NOT NULL,
    `revision_no`        BIGINT UNSIGNED NOT NULL,
    `parent_revision_id` BIGINT UNSIGNED NULL DEFAULT NULL,
    `source`             VARCHAR(32)     NOT NULL DEFAULT 'bootstrap',
    `storage_path`       VARCHAR(1024)   NOT NULL,
    `workspace_hash`     VARCHAR(128)    NULL DEFAULT NULL,
    `summary_json`       JSON            NULL,
    `manifest_json`      JSON            NULL,
    `status`             VARCHAR(32)     NOT NULL DEFAULT 'draft',
    `created_by`         BIGINT          NULL DEFAULT NULL,  -- matches users.id (signed); FK fails on MySQL 8.x if UNSIGNED
    `created_at`         DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_workspace_revision_no` (`workspace_id`, `revision_no`),
    KEY `idx_revision_tenant_status` (`tenant_id`, `status`),
    KEY `idx_revision_parent` (`parent_revision_id`),
    CONSTRAINT `fk_revision_workspace`
        FOREIGN KEY (`workspace_id`) REFERENCES `tenant_site_workspaces` (`id`)
        ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_revision_parent`
        FOREIGN KEY (`parent_revision_id`) REFERENCES `tenant_workspace_revisions` (`id`)
        ON DELETE SET NULL ON UPDATE CASCADE,
    CONSTRAINT `fk_revision_tenant`
        FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
        ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_revision_creator`
        FOREIGN KEY (`created_by`) REFERENCES `users` (`id`)
        ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 27d. tenant_workspace_layers
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `tenant_workspace_layers` (
    `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `revision_id`  BIGINT UNSIGNED NOT NULL,
    `tenant_id`    BIGINT UNSIGNED NOT NULL,
    `layer_type`   VARCHAR(32)     NOT NULL,
    `source_ref`   VARCHAR(512)    NULL DEFAULT NULL,
    `mount_target` VARCHAR(255)    NOT NULL DEFAULT '/',
    `priority`     INT             NOT NULL,
    `read_only`    TINYINT(1)      NOT NULL DEFAULT 0,
    `checksum`     VARCHAR(128)    NULL DEFAULT NULL,
    `meta_json`    JSON            NULL,
    `created_at`   DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`id`),
    KEY `idx_layer_revision_priority` (`revision_id`, `priority`),
    KEY `idx_layer_tenant_type` (`tenant_id`, `layer_type`),
    CONSTRAINT `fk_layer_revision`
        FOREIGN KEY (`revision_id`) REFERENCES `tenant_workspace_revisions` (`id`)
        ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_layer_tenant`
        FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 28. theme_marketplace  (source_format dropped in migration 023)
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `theme_marketplace` (
    `id`               BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `uuid`             VARCHAR(36)     NOT NULL UNIQUE,
    `name`             VARCHAR(128)    NOT NULL,
    `slug`             VARCHAR(128)    NOT NULL UNIQUE,
    `description`      TEXT            NULL,
    `long_description` TEXT            NULL,
    `author_id`        BIGINT UNSIGNED NULL,
    `author_name`      VARCHAR(128)    NOT NULL,
    `version`          VARCHAR(20)     NOT NULL DEFAULT '1.0.0',
    `changelog`        TEXT            NULL,
    `engine_type`      VARCHAR(20)     NOT NULL DEFAULT 'go',
    `min_cms_version`  VARCHAR(20)     NULL,
    `category`         VARCHAR(64)     DEFAULT 'blog',
    `tags`             JSON            NULL,
    `pricing`          ENUM('free','paid','freemium') DEFAULT 'free',
    `price`            BIGINT          DEFAULT 0,
    `currency`         VARCHAR(8)      DEFAULT 'CNY',
    `screenshots`      JSON            NULL,
    `preview_url`      VARCHAR(512)    NULL,
    `demo_url`         VARCHAR(512)    NULL,
    `package_path`     VARCHAR(512)    NOT NULL,
    `package_hash`     VARCHAR(64)     NULL,
    `features`         JSON            NULL,
    `install_count`    INT UNSIGNED    DEFAULT 0,
    `rating_avg`       DECIMAL(3,2)    DEFAULT 0,
    `rating_count`     INT UNSIGNED    DEFAULT 0,
    `status`           ENUM('draft','review','published','rejected','suspended') DEFAULT 'draft',
    `review_note`      TEXT            NULL,
    `published_at`     DATETIME(3)     NULL,
    `created_at`       DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at`       DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    INDEX `idx_tm_category_status` (`category`, `status`),
    INDEX `idx_tm_engine` (`engine_type`),
    INDEX `idx_tm_pricing` (`pricing`),
    INDEX `idx_tm_author` (`author_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 29. theme_reviews
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `theme_reviews` (
    `id`         BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `theme_id`   BIGINT UNSIGNED NOT NULL,
    `user_id`    BIGINT UNSIGNED NOT NULL,
    `rating`     TINYINT UNSIGNED NOT NULL,
    `title`      VARCHAR(255)    NULL,
    `body`       TEXT            NULL,
    `created_at` DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    UNIQUE KEY `uk_theme_user` (`theme_id`, `user_id`),
    CONSTRAINT `fk_tr_theme` FOREIGN KEY (`theme_id`) REFERENCES `theme_marketplace` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 30. theme_installations
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `theme_installations` (
    `id`             BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `tenant_id`      BIGINT UNSIGNED NOT NULL,
    `theme_id`       BIGINT UNSIGNED NOT NULL,
    `version`        VARCHAR(20)     NOT NULL,
    `order_id`       BIGINT UNSIGNED NULL,
    `installed_at`   DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `uninstalled_at` DATETIME(3)     NULL,
    UNIQUE KEY `uk_tenant_theme` (`tenant_id`, `theme_id`),
    CONSTRAINT `fk_ti_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
    CONSTRAINT `fk_ti_theme`  FOREIGN KEY (`theme_id`)  REFERENCES `theme_marketplace` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 31. theme_versions
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `theme_versions` (
    `id`           BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `theme_id`     BIGINT UNSIGNED NOT NULL,
    `version`      VARCHAR(20)     NOT NULL,
    `changelog`    TEXT            NULL,
    `package_path` VARCHAR(512)    NOT NULL,
    `package_hash` VARCHAR(64)     NULL,
    `created_at`   DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    UNIQUE KEY `uk_theme_version` (`theme_id`, `version`),
    CONSTRAINT `fk_tv_theme` FOREIGN KEY (`theme_id`) REFERENCES `theme_marketplace` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 32. creator_plan_subscriptions
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `creator_plan_subscriptions` (
    `id`            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `tenant_id`     BIGINT UNSIGNED NOT NULL,
    `plan_id`       INT UNSIGNED    NOT NULL,
    `order_id`      BIGINT UNSIGNED NULL,
    `status`        ENUM('active','trialing','grace_period','expired','canceled','past_due','suspended') NOT NULL DEFAULT 'active',
    `started_at`    TIMESTAMP       NOT NULL,
    `expires_at`    TIMESTAMP       NULL,
    `canceled_at`   TIMESTAMP       NULL,
    `trial_ends_at` TIMESTAMP       NULL,
    `cancel_at_period_end` BOOLEAN  NOT NULL DEFAULT FALSE,
    `source`               VARCHAR(32) NULL,
    `auto_renew`           BOOLEAN  NOT NULL DEFAULT FALSE,
    `renewal_reminder_sent_at` DATETIME NULL,
    `created_at`    TIMESTAMP       DEFAULT CURRENT_TIMESTAMP,
    `updated_at`    TIMESTAMP       DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX `idx_cps_tenant` (`tenant_id`),
    INDEX `idx_cps_plan` (`plan_id`),
    UNIQUE KEY `uk_cps_order` (`order_id`),
    CONSTRAINT `fk_cps_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
    CONSTRAINT `fk_cps_plan`   FOREIGN KEY (`plan_id`)   REFERENCES `creator_plans` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ─────────────────────────────────────────────────────────────────────────────
-- 33. visitor_plans
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `visitor_plans` (
    `id`            INT UNSIGNED    AUTO_INCREMENT PRIMARY KEY,
    `tenant_id`     BIGINT UNSIGNED NOT NULL,
    `name`          VARCHAR(128)    NOT NULL,
    `slug`          VARCHAR(128)    NOT NULL,
    `description`   TEXT            NULL,
    `price`         BIGINT          NOT NULL DEFAULT 0,
    `currency`      VARCHAR(8)      NOT NULL DEFAULT 'CNY',
    `billing_cycle` ENUM('monthly','quarterly','yearly','lifetime','free') NOT NULL DEFAULT 'monthly',
    `trial_days`    INT UNSIGNED    NOT NULL DEFAULT 0,
    `access_scope`  ENUM('all','tagged') NOT NULL DEFAULT 'all',
    `access_filter` JSON            NULL,
    `tier_level`    INT UNSIGNED    NOT NULL DEFAULT 0,
    `sort_order`    INT UNSIGNED    NOT NULL DEFAULT 0,
    `highlight`     TINYINT(1)      NOT NULL DEFAULT 0,
    `status`        ENUM('active','inactive','archived') NOT NULL DEFAULT 'active',
    `created_at`    TIMESTAMP       DEFAULT CURRENT_TIMESTAMP,
    `updated_at`    TIMESTAMP       DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY `uk_vp_tenant_slug` (`tenant_id`, `slug`),
    INDEX `idx_vp_tenant_status` (`tenant_id`, `status`),
    CONSTRAINT `fk_vp_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ─────────────────────────────────────────────────────────────────────────────
-- 34. visitor_subscriptions
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `visitor_subscriptions` (
    `id`            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `tenant_id`     BIGINT UNSIGNED NOT NULL,
    `user_id`       BIGINT          NOT NULL,
    `plan_id`       INT UNSIGNED    NOT NULL,
    `order_id`      BIGINT UNSIGNED NULL,
    `status`        ENUM('active','trialing','grace_period','expired','canceled','past_due') NOT NULL DEFAULT 'active',
    `started_at`    TIMESTAMP       NOT NULL,
    `expires_at`    TIMESTAMP       NULL,
    `canceled_at`   TIMESTAMP       NULL,
    `trial_ends_at` TIMESTAMP       NULL,
    `created_at`    TIMESTAMP       DEFAULT CURRENT_TIMESTAMP,
    `updated_at`    TIMESTAMP       DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX `idx_vs_user_tenant` (`user_id`, `tenant_id`),
    INDEX `idx_vs_tenant_plan` (`tenant_id`, `plan_id`),
    UNIQUE KEY `uk_vs_order` (`order_id`),
    CONSTRAINT `fk_vs_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
    CONSTRAINT `fk_vs_user`   FOREIGN KEY (`user_id`)   REFERENCES `users` (`id`),
    CONSTRAINT `fk_vs_plan`   FOREIGN KEY (`plan_id`)   REFERENCES `visitor_plans` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ─────────────────────────────────────────────────────────────────────────────
-- 35. content_purchases  (migration 017)
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `content_purchases` (
    `id`           BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `tenant_id`    BIGINT UNSIGNED NOT NULL,
    `content_id`   BIGINT UNSIGNED NOT NULL,
    `user_id`      BIGINT UNSIGNED NOT NULL,
    `order_id`     BIGINT UNSIGNED NULL,
    `amount`       BIGINT          NOT NULL,
    `currency`     VARCHAR(8)      DEFAULT 'CNY',
    `status`       VARCHAR(20)     DEFAULT 'completed',
    `purchased_at` DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `created_at`   DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    UNIQUE KEY `uk_content_user` (`tenant_id`, `content_id`, `user_id`),
    INDEX `idx_cp_user` (`user_id`, `tenant_id`),
    CONSTRAINT `fk_cp_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 35b. member_billing_customers (hosted billing portal mapping)
CREATE TABLE IF NOT EXISTS `member_billing_customers` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`   BIGINT UNSIGNED NOT NULL,
    `user_id`     BIGINT          NOT NULL,
    `provider`    VARCHAR(32)     NOT NULL,
    `customer_id` VARCHAR(128)    NOT NULL,
    `created_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_mbc` (`tenant_id`, `user_id`, `provider`),
    INDEX `idx_mbc_customer` (`provider`, `customer_id`),
    CONSTRAINT `fk_mbc_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE CASCADE,
    CONSTRAINT `fk_mbc_user`   FOREIGN KEY (`user_id`)   REFERENCES `users` (`id`)   ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 35c. member labels / newsletter prefs / campaigns (newsletter + segmentation)
CREATE TABLE IF NOT EXISTS `member_labels` (
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`  BIGINT UNSIGNED NOT NULL,
    `name`       VARCHAR(128)    NOT NULL,
    `slug`       VARCHAR(128)    NOT NULL,
    `color`      VARCHAR(16)     NULL,
    `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_member_labels_slug` (`tenant_id`, `slug`),
    INDEX `idx_member_labels_tenant` (`tenant_id`),
    CONSTRAINT `fk_member_labels_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `member_label_assignments` (
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`  BIGINT UNSIGNED NOT NULL,
    `user_id`    BIGINT          NOT NULL,
    `label_id`   BIGINT UNSIGNED NOT NULL,
    `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_mla` (`tenant_id`, `user_id`, `label_id`),
    INDEX `idx_mla_label` (`tenant_id`, `label_id`),
    INDEX `idx_mla_user` (`tenant_id`, `user_id`),
    CONSTRAINT `fk_mla_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE CASCADE,
    CONSTRAINT `fk_mla_user`   FOREIGN KEY (`user_id`)   REFERENCES `users` (`id`)   ON DELETE CASCADE,
    CONSTRAINT `fk_mla_label`  FOREIGN KEY (`label_id`)  REFERENCES `member_labels` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `member_newsletter_prefs` (
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`  BIGINT UNSIGNED NOT NULL,
    `user_id`    BIGINT          NOT NULL,
    `opted_out`  BOOLEAN         NOT NULL DEFAULT FALSE,
    `updated_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_mnp` (`tenant_id`, `user_id`),
    CONSTRAINT `fk_mnp_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE CASCADE,
    CONSTRAINT `fk_mnp_user`   FOREIGN KEY (`user_id`)   REFERENCES `users` (`id`)   ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `newsletter_campaigns` (
    `id`              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`       BIGINT UNSIGNED NOT NULL,
    `subject`         VARCHAR(255)    NOT NULL,
    `body_html`       MEDIUMTEXT      NOT NULL,
    `audience_type`   VARCHAR(20)     NOT NULL DEFAULT 'all',
    `label_id`        BIGINT UNSIGNED NULL,
    `segment_id`      BIGINT UNSIGNED NULL,
    `status`          VARCHAR(20)     NOT NULL DEFAULT 'draft',
    `recipient_count` INT             NOT NULL DEFAULT 0,
    `sent_count`      INT             NOT NULL DEFAULT 0,
    `failed_count`    INT             NOT NULL DEFAULT 0,
    `created_by`      BIGINT          NULL,
    `queued_at`       DATETIME        NULL,
    `sent_at`         DATETIME        NULL,
    `created_at`      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    INDEX `idx_newsletter_tenant_status` (`tenant_id`, `status`),
    INDEX `idx_newsletter_tenant_created` (`tenant_id`, `created_at`),
    CONSTRAINT `fk_newsletter_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `newsletter_deliveries` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `campaign_id` BIGINT UNSIGNED NOT NULL,
    `tenant_id`   BIGINT UNSIGNED NOT NULL,
    `user_id`     BIGINT          NOT NULL,
    `email`       VARCHAR(255)    NOT NULL,
    `status`      VARCHAR(20)     NOT NULL DEFAULT 'pending',
    `attempts`    INT             NOT NULL DEFAULT 0,
    `error`       VARCHAR(512)    NULL,
    `sent_at`     DATETIME        NULL,
    `opened_at`   DATETIME        NULL,
    `open_count`  INT             NOT NULL DEFAULT 0,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_nd` (`campaign_id`, `user_id`),
    INDEX `idx_nd_campaign_status` (`campaign_id`, `status`),
    CONSTRAINT `fk_nd_campaign` FOREIGN KEY (`campaign_id`) REFERENCES `newsletter_campaigns` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `member_webhooks` (
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`  BIGINT UNSIGNED NOT NULL,
    `url`        VARCHAR(1024)   NOT NULL,
    `secret`     VARCHAR(255)    NOT NULL,
    `events`     VARCHAR(512)    NOT NULL DEFAULT '' COMMENT 'comma-separated; empty = all',
    `active`     BOOLEAN         NOT NULL DEFAULT TRUE,
    `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    INDEX `idx_member_webhooks_tenant` (`tenant_id`, `active`),
    CONSTRAINT `fk_member_webhooks_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `gateway_subscriptions` (
    `id`                      BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `provider`                VARCHAR(32)     NOT NULL,
    `subscription_id`         VARCHAR(128)    NOT NULL,
    `tenant_id`               BIGINT UNSIGNED NOT NULL,
    `user_id`                 BIGINT          NOT NULL,
    `order_id`                BIGINT UNSIGNED NULL,
    `plan_id`                 INT UNSIGNED    NOT NULL,
    `visitor_subscription_id` BIGINT UNSIGNED NULL,
    `gateway_scope`           VARCHAR(16)     NOT NULL DEFAULT 'platform',
    `status`                  VARCHAR(32)     NOT NULL DEFAULT 'active',
    `current_period_end`      DATETIME        NULL,
    `cancel_at_period_end`    BOOLEAN         NOT NULL DEFAULT FALSE,
    `created_at`              DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`              DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_gateway_subscription` (`provider`, `subscription_id`),
    INDEX `idx_gateway_sub_tenant` (`tenant_id`, `user_id`),
    INDEX `idx_gateway_sub_local` (`visitor_subscription_id`),
    CONSTRAINT `fk_gateway_sub_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `member_webhook_deliveries` (
    `id`              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `webhook_id`      BIGINT UNSIGNED NOT NULL,
    `tenant_id`       BIGINT UNSIGNED NOT NULL,
    `event`           VARCHAR(64)     NOT NULL,
    `payload`         MEDIUMTEXT      NOT NULL,
    `status`          VARCHAR(16)     NOT NULL DEFAULT 'pending',
    `attempts`        INT             NOT NULL DEFAULT 0,
    `last_error`      VARCHAR(512)    NULL,
    `next_attempt_at` DATETIME        NULL,
    `delivered_at`    DATETIME        NULL,
    `created_at`      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    INDEX `idx_mwd_retry` (`status`, `next_attempt_at`),
    INDEX `idx_mwd_webhook` (`webhook_id`, `created_at`),
    CONSTRAINT `fk_mwd_webhook` FOREIGN KEY (`webhook_id`) REFERENCES `member_webhooks` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `member_segments` (
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`  BIGINT UNSIGNED NOT NULL,
    `name`       VARCHAR(128)    NOT NULL,
    `slug`       VARCHAR(128)    NOT NULL,
    `rules_json` MEDIUMTEXT      NOT NULL,
    `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_member_segments_slug` (`tenant_id`, `slug`),
    INDEX `idx_member_segments_tenant` (`tenant_id`),
    CONSTRAINT `fk_member_segments_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 36. build_jobs
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `build_jobs` (
    `id`             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`      BIGINT UNSIGNED NOT NULL,
    `status`         ENUM('queued','running','success','failed','cancelled','mq_failed') NOT NULL DEFAULT 'queued',
    `priority`       TINYINT UNSIGNED NOT NULL DEFAULT 5
                       COMMENT '1=最高(rollback), 3=发布, 5=模板/主题, 8=全量重建',
    `reason`         VARCHAR(64) NOT NULL
                       COMMENT 'publish|template_edit|theme_change|full_rebuild|rollback|git_push|manual_sync|scheduled_sync',
    `git_mode`       ENUM('local','remote') NOT NULL DEFAULT 'local',
    `commit_hash`    VARCHAR(40)  NULL COMMENT '要构建的 commit (local 模式)',
    `git_repo_url`   VARCHAR(512) NULL COMMENT 'clone 地址 (remote 模式)',
    `git_branch`     VARCHAR(128) NULL COMMENT '分支名 (remote 模式)',
    `workspace_revision_id` BIGINT UNSIGNED NULL COMMENT '工作区 revision',
    `build_input_mode` VARCHAR(32) NULL COMMENT 'legacy/db_export/workspace_overlay',
    `manifest_version` INT NULL COMMENT 'manifest schema version',
    `workspace_hash` VARCHAR(128) NULL COMMENT 'materialized workspace hash',
    `content_ids`    JSON         NULL COMMENT 'null=全量重建, [id,...]=增量',
    `full_rebuild`   TINYINT(1)   NOT NULL DEFAULT 0,
    `generation`     BIGINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '同 job 合并时递增，用于丢弃过期构建消息',
    `worker_id`      VARCHAR(128) NULL COMMENT 'hostname:pid',
    `started_at`     DATETIME(3)  NULL,
    `finished_at`    DATETIME(3)  NULL,
    `duration_ms`    INT UNSIGNED NULL,
    `pages_built`    INT UNSIGNED DEFAULT 0,
    `output_commit`  VARCHAR(40)  NULL COMMENT '构建使用的实际 commit',
    `error_log`      TEXT         NULL COMMENT '错误详情',
    -- Theme fallback architecture P0 (migration 026):
    `diagnostics_json` TEXT       NULL COMMENT '构建诊断报告（兜底层、空白页、缺翻译等）',
    `render_summary_json` JSON    NULL COMMENT '构建结果摘要（route/template/fallback 命中）',
    `error_file`     VARCHAR(255) NULL COMMENT '出错的文件路径',
    `error_line`     INT UNSIGNED NULL COMMENT '出错的行号',
    `retry_count`    TINYINT UNSIGNED NOT NULL DEFAULT 0,
    `max_retry`      TINYINT UNSIGNED NOT NULL DEFAULT 3,
    `created_at`     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at`     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`id`),
    INDEX `idx_bj_tenant_status`  (`tenant_id`, `status`, `created_at` DESC),
    INDEX `idx_bj_tenant_success` (`tenant_id`, `status`, `finished_at` DESC),
    INDEX `idx_bj_status_created` (`status`, `created_at` ASC),
    INDEX `idx_bj_workspace_revision` (`workspace_revision_id`),
    INDEX `idx_bj_input_mode` (`tenant_id`, `build_input_mode`, `status`),
    CONSTRAINT `fk_bj_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 37. build_notifications
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `build_notifications` (
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`  BIGINT UNSIGNED NOT NULL,
    `build_id`   BIGINT UNSIGNED NOT NULL,
    `type`       VARCHAR(20)     NOT NULL,
    `title`      VARCHAR(255)    NOT NULL,
    `detail`     TEXT            NULL COMMENT '含文件名、行号、错误描述',
    `is_read`    TINYINT(1)      NOT NULL DEFAULT 0,
    `created_at` DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`id`),
    INDEX `idx_bn_tenant_unread` (`tenant_id`, `is_read`, `created_at` DESC),
    CONSTRAINT `fk_bn_build`  FOREIGN KEY (`build_id`)  REFERENCES `build_jobs` (`id`),
    CONSTRAINT `fk_bn_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 38. capability_catalog
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `capability_catalog` (
    `id`          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `code`        VARCHAR(128)    NOT NULL,
    `name`        VARCHAR(128)    NOT NULL,
    `layer`       ENUM('menu','data','action') NOT NULL,
    `resource`    VARCHAR(64)     NOT NULL,
    `operation`   VARCHAR(64)     NOT NULL,
    `scope`       ENUM('self','tenant','global','all') NULL,
    `quota_key`   VARCHAR(64)     NULL,
    `description` TEXT            NULL,
    `status`      ENUM('active','inactive') NOT NULL DEFAULT 'active',
    `created_at`  TIMESTAMP       DEFAULT CURRENT_TIMESTAMP,
    `updated_at`  TIMESTAMP       DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY `uk_capability_code` (`code`),
    KEY `idx_capability_layer_resource` (`layer`, `resource`),
    KEY `idx_capability_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ─────────────────────────────────────────────────────────────────────────────
-- 39. role_capabilities
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `role_capabilities` (
    `id`              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `role_name`       VARCHAR(64)     NOT NULL,
    `capability_code` VARCHAR(128)    NOT NULL,
    `effect`          ENUM('allow','deny') NOT NULL DEFAULT 'allow',
    `created_at`      TIMESTAMP       DEFAULT CURRENT_TIMESTAMP,
    `updated_at`      TIMESTAMP       DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY `uk_role_capability` (`role_name`, `capability_code`),
    KEY `idx_role_capabilities_role` (`role_name`),
    CONSTRAINT `fk_role_capabilities_capability_code`
        FOREIGN KEY (`capability_code`) REFERENCES `capability_catalog` (`code`)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ─────────────────────────────────────────────────────────────────────────────
-- 40. creator_plan_capabilities
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `creator_plan_capabilities` (
    `id`              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `plan_id`         INT UNSIGNED    NOT NULL,
    `capability_code` VARCHAR(128)    NOT NULL,
    `effect`          ENUM('allow','deny') NOT NULL DEFAULT 'allow',
    `created_at`      TIMESTAMP       DEFAULT CURRENT_TIMESTAMP,
    `updated_at`      TIMESTAMP       DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY `uk_plan_capability` (`plan_id`, `capability_code`),
    KEY `idx_plan_capabilities_plan` (`plan_id`),
    CONSTRAINT `fk_plan_capabilities_plan`
        FOREIGN KEY (`plan_id`) REFERENCES `creator_plans` (`id`)
        ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_plan_capabilities_capability_code`
        FOREIGN KEY (`capability_code`) REFERENCES `capability_catalog` (`code`)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ─────────────────────────────────────────────────────────────────────────────
-- 41. import_jobs
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `import_jobs` (
    `id`            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `tenant_id`     BIGINT UNSIGNED NOT NULL,
    `source_type`   ENUM('hugo','ghost','wordpress') NOT NULL,
    `source_mode`   ENUM('upload_file','remote_url','api_pull') NOT NULL DEFAULT 'upload_file',
    `status`        ENUM('draft','preflight_running','preflight_failed','ready','running','completed','failed','canceled','rolled_back') NOT NULL DEFAULT 'draft',
    `artifact_id`   BIGINT UNSIGNED NULL,
    `import_mode`   VARCHAR(32)     NULL,
    `target_mode`   VARCHAR(32)     NULL,
    `workspace_revision_id` BIGINT UNSIGNED NULL,
    `options_json`  JSON            NULL,
    `summary_json`  JSON            NULL,
    `preflight_report_json` JSON    NULL,
    `error_message` TEXT            NULL,
    `created_by`    BIGINT          NOT NULL,
    `started_at`    TIMESTAMP       NULL,
    `finished_at`   TIMESTAMP       NULL,
    `created_at`    TIMESTAMP       DEFAULT CURRENT_TIMESTAMP,
    `updated_at`    TIMESTAMP       DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at`    TIMESTAMP       NULL,
    KEY `idx_import_jobs_tenant_status` (`tenant_id`, `status`),
    KEY `idx_import_jobs_creator` (`created_by`, `created_at`),
    KEY `idx_import_jobs_source` (`source_type`, `status`),
    KEY `idx_import_jobs_mode` (`tenant_id`, `import_mode`, `status`),
    KEY `idx_import_jobs_revision` (`workspace_revision_id`),
    CONSTRAINT `fk_import_jobs_tenant`  FOREIGN KEY (`tenant_id`)  REFERENCES `tenants` (`id`),
    CONSTRAINT `fk_import_jobs_creator` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ─────────────────────────────────────────────────────────────────────────────
-- 42. import_artifacts
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `import_artifacts` (
    `id`            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `job_id`        BIGINT UNSIGNED NULL,
    `storage_path`  VARCHAR(512)    NOT NULL,
    `original_name` VARCHAR(255)    NOT NULL,
    `mime_type`     VARCHAR(128)    NULL,
    `size_bytes`    BIGINT UNSIGNED NOT NULL,
    `sha256`        CHAR(64)        NOT NULL,
    `detected_type` ENUM('hugo','ghost','wordpress','unknown') NOT NULL DEFAULT 'unknown',
    `artifact_role` VARCHAR(32)     NULL,
    `created_at`    TIMESTAMP       DEFAULT CURRENT_TIMESTAMP,
    KEY `idx_import_artifacts_job` (`job_id`),
    KEY `idx_import_artifacts_sha256` (`sha256`),
    KEY `idx_import_artifacts_role` (`artifact_role`),
    CONSTRAINT `fk_import_artifacts_job` FOREIGN KEY (`job_id`) REFERENCES `import_jobs` (`id`)
        ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

ALTER TABLE `tenant_site_workspaces`
    ADD CONSTRAINT `fk_workspace_active_revision`
        FOREIGN KEY (`active_revision_id`) REFERENCES `tenant_workspace_revisions` (`id`)
        ON DELETE SET NULL ON UPDATE CASCADE,
    ADD CONSTRAINT `fk_workspace_artifact`
        FOREIGN KEY (`import_artifact_id`) REFERENCES `import_artifacts` (`id`)
        ON DELETE SET NULL ON UPDATE CASCADE;

ALTER TABLE `contents`
    ADD CONSTRAINT `fk_contents_workspace_revision`
        FOREIGN KEY (`workspace_revision_id`) REFERENCES `tenant_workspace_revisions` (`id`)
        ON DELETE SET NULL ON UPDATE CASCADE;

ALTER TABLE `build_jobs`
    ADD CONSTRAINT `fk_bj_workspace_revision`
        FOREIGN KEY (`workspace_revision_id`) REFERENCES `tenant_workspace_revisions` (`id`)
        ON DELETE SET NULL ON UPDATE CASCADE;

ALTER TABLE `import_jobs`
    ADD CONSTRAINT `fk_import_jobs_workspace_revision`
        FOREIGN KEY (`workspace_revision_id`) REFERENCES `tenant_workspace_revisions` (`id`)
        ON DELETE SET NULL ON UPDATE CASCADE;

-- ─────────────────────────────────────────────────────────────────────────────
-- 43. import_mappings
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `import_mappings` (
    `id`           BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `job_id`       BIGINT UNSIGNED NOT NULL,
    `entity_type`  ENUM('post','page','category','tag','menu','media','author','redirect') NOT NULL,
    `source_id`    VARCHAR(255)    NULL,
    `source_slug`  VARCHAR(255)    NULL,
    `source_path`  VARCHAR(512)    NULL,
    `target_table` VARCHAR(64)     NOT NULL,
    `target_id`    BIGINT UNSIGNED NULL,
    `target_slug`  VARCHAR(255)    NULL,
    `action`       ENUM('created','updated','skipped','failed') NOT NULL,
    `message`      TEXT            NULL,
    `created_at`   TIMESTAMP       DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY `uk_import_mapping` (`job_id`, `entity_type`, `source_id`, `source_slug`),
    KEY `idx_import_mapping_target` (`target_table`, `target_id`),
    CONSTRAINT `fk_import_mappings_job` FOREIGN KEY (`job_id`) REFERENCES `import_jobs` (`id`)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ─────────────────────────────────────────────────────────────────────────────
-- 44. import_checkpoints
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `import_checkpoints` (
    `id`                  BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `job_id`              BIGINT UNSIGNED NOT NULL,
    `stage`               ENUM('preflight','taxonomy','media','content','navigation','finalize') NOT NULL,
    `checkpoint_cursor`   VARCHAR(255)    NULL,
    `payload_json`        JSON            NULL,
    `created_at`          TIMESTAMP       DEFAULT CURRENT_TIMESTAMP,
    KEY `idx_import_ckpt_job_stage` (`job_id`, `stage`, `created_at`),
    CONSTRAINT `fk_import_checkpoints_job` FOREIGN KEY (`job_id`) REFERENCES `import_jobs` (`id`)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ─────────────────────────────────────────────────────────────────────────────
-- 45. import_warnings
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `import_warnings` (
    `id`           BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `job_id`       BIGINT UNSIGNED NOT NULL,
    `severity`     ENUM('info','warning','error') NOT NULL,
    `code`         VARCHAR(64)     NOT NULL,
    `message`      TEXT            NOT NULL,
    `entity_type`  VARCHAR(64)     NULL,
    `source_ref`   VARCHAR(512)    NULL,
    `context_json` JSON            NULL,
    `created_at`   TIMESTAMP       DEFAULT CURRENT_TIMESTAMP,
    KEY `idx_import_warnings_job` (`job_id`, `severity`),
    CONSTRAINT `fk_import_warnings_job` FOREIGN KEY (`job_id`) REFERENCES `import_jobs` (`id`)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ─────────────────────────────────────────────────────────────────────────────
-- 46. user_wallets
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `user_wallets` (
    `id`              BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    -- user_id is signed BIGINT to match users.id (the schema-wide id convention),
    -- which lets us enforce a foreign key against it.
    `user_id`         BIGINT           NOT NULL UNIQUE,
    `balance`         BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    `frozen_balance`  BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    `total_recharged` BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    `total_spent`     BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    `created_at`      DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at`      DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    INDEX `idx_uw_user` (`user_id`),
    CONSTRAINT `fk_uw_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 47. wallet_transactions
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `wallet_transactions` (
    `id`            BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    `user_id`       BIGINT           NOT NULL,
    `type`          VARCHAR(32)      NOT NULL,
    `amount`        BIGINT           NOT NULL,
    `balance_after` BIGINT UNSIGNED  NOT NULL,
    `ref_type`      VARCHAR(32)      NULL,
    `ref_id`        BIGINT UNSIGNED  NULL,
    `remark`        VARCHAR(256)     NULL,
    `created_at`    DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    INDEX `idx_wt_user` (`user_id`, `created_at`),
    -- Enforce ledger idempotency at the DB level: app code dedupes on
    -- (ref_type, ref_id, type); NULL refs are allowed multiple times (manual adjustments).
    UNIQUE KEY `uk_wt_ref` (`ref_type`, `ref_id`, `type`),
    INDEX `idx_wt_type` (`type`),
    CONSTRAINT `fk_wt_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 48. recharge_orders
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `recharge_orders` (
    `id`               BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    `order_no`         VARCHAR(64)      NOT NULL UNIQUE,
    `user_id`          BIGINT           NOT NULL,
    `fiat_amount`      BIGINT           NOT NULL,
    `fiat_currency`    VARCHAR(8)       NOT NULL DEFAULT 'CNY',
    `ling_amount`      BIGINT UNSIGNED  NOT NULL,
    `exchange_rate`    DECIMAL(10,4)    NOT NULL DEFAULT 1.0000,
    `payment_channel`  VARCHAR(32)      NULL,
    `provider_ref`     VARCHAR(128)     NULL,
    `status`           VARCHAR(20)      NOT NULL DEFAULT 'pending',
    `paid_at`          DATETIME(3)      NULL,
    `created_at`       DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at`       DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    INDEX `idx_ro_user`   (`user_id`, `status`),
    INDEX `idx_ro_status` (`status`, `created_at`),
    CONSTRAINT `fk_ro_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 49. creator_earnings
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `creator_earnings` (
    `id`                   BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    `tenant_id`            BIGINT UNSIGNED  NOT NULL UNIQUE,
    `creator_id`           BIGINT           NOT NULL,
    `available_ling`       BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    `frozen_ling`          BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    `total_earned_ling`    BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    `total_platform_fee`   BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    `total_withdrawn_ling` BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    `created_at`           DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at`           DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    INDEX `idx_ce_creator` (`creator_id`),
    CONSTRAINT `fk_ce_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
    CONSTRAINT `fk_ce_creator` FOREIGN KEY (`creator_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 50. creator_earning_records
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `creator_earning_records` (
    `id`            BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    `tenant_id`     BIGINT UNSIGNED  NOT NULL,
    `creator_id`    BIGINT           NOT NULL,
    `type`          VARCHAR(32)      NOT NULL,
    `gross_ling`    BIGINT UNSIGNED  NOT NULL,
    `fee_ling`      BIGINT UNSIGNED  NOT NULL,
    `fee_rate`      DECIMAL(5,4)     NOT NULL,
    `net_ling`      BIGINT UNSIGNED  NOT NULL,
    `payer_user_id` BIGINT           NULL,
    `ref_type`      VARCHAR(32)      NULL,
    `ref_id`        BIGINT UNSIGNED  NULL,
    `created_at`    DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    INDEX `idx_cer_tenant`  (`tenant_id`, `created_at`),
    INDEX `idx_cer_creator` (`creator_id`, `created_at`),
    INDEX `idx_cer_payer`   (`payer_user_id`),
    -- Enforce earnings idempotency at the DB level: app code dedupes on (ref_type, ref_id).
    UNIQUE KEY `uk_cer_ref`  (`ref_type`, `ref_id`),
    CONSTRAINT `fk_cer_tenant`  FOREIGN KEY (`tenant_id`)     REFERENCES `tenants` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT `fk_cer_creator` FOREIGN KEY (`creator_id`)    REFERENCES `users` (`id`)   ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT `fk_cer_payer`   FOREIGN KEY (`payer_user_id`) REFERENCES `users` (`id`)   ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 51. withdrawal_requests
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `withdrawal_requests` (
    `id`                  BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    `creator_id`          BIGINT           NOT NULL,
    `tenant_id`           BIGINT UNSIGNED  NOT NULL,
    `ling_amount`         BIGINT UNSIGNED  NOT NULL,
    `exchange_rate`       DECIMAL(10,4)    NOT NULL,
    `fiat_amount_gross`   BIGINT           NOT NULL,
    `withdrawal_fee_rate` DECIMAL(5,4)     NOT NULL,
    `withdrawal_fee_fiat` BIGINT           NOT NULL,
    `fiat_amount_net`     BIGINT           NOT NULL,
    `fiat_currency`       VARCHAR(8)       NOT NULL DEFAULT 'CNY',
    `payment_channel`     VARCHAR(32)      NULL,
    `payment_account`     VARCHAR(512)     NULL,
    `status`              VARCHAR(20)      NOT NULL DEFAULT 'pending',
    `auto_approved`       TINYINT(1)       NOT NULL DEFAULT 0,
    `admin_note`          VARCHAR(512)     NULL,
    `processed_by`        BIGINT           NULL,
    `processed_at`        DATETIME(3)      NULL,
    `payout_reference`    VARCHAR(255)     NULL,
    `payout_proof`        VARCHAR(1024)    NULL,
    `paid_at`             DATETIME(3)      NULL,
    `created_at`          DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at`          DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    INDEX `idx_wr_creator` (`creator_id`, `status`),
    INDEX `idx_wr_tenant`  (`tenant_id`),
    INDEX `idx_wr_status`  (`status`, `created_at`),
    CONSTRAINT `fk_wr_creator`      FOREIGN KEY (`creator_id`)   REFERENCES `users` (`id`)   ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT `fk_wr_tenant`       FOREIGN KEY (`tenant_id`)    REFERENCES `tenants` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT `fk_wr_processed_by` FOREIGN KEY (`processed_by`) REFERENCES `users` (`id`)   ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 52. caddy_site_state  (DEPRECATED — retained for audit history, no longer written)
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `caddy_site_state` (
    `id`                       BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `source_type`              ENUM('platform_subdomain','custom_domain') NOT NULL,
    `tenant_id`                BIGINT UNSIGNED NULL,
    `tenant_domain_id`         BIGINT UNSIGNED NULL,

    -- 渲染快照（由 controller 维护）
    `rendered_domain`          VARCHAR(255)    NULL,
    `normalized_domain`        VARCHAR(255)    NULL,
    `root_path`                VARCHAR(1024)   NULL,

    -- 期望/应用状态（控制面语义）
    `desired_present`          TINYINT(1)      NOT NULL DEFAULT 1,
    `desired_hash`             CHAR(64)        NULL,
    `applied_hash`             CHAR(64)        NULL,
    `generation`               BIGINT UNSIGNED NOT NULL DEFAULT 0,
    `last_applied_generation`  BIGINT UNSIGNED NOT NULL DEFAULT 0,
    `last_apply_result`        ENUM('unknown','success','failed','rollback') NOT NULL DEFAULT 'unknown',
    `last_error`               TEXT            NULL,
    `last_applied_at`          DATETIME(3)     NULL,

    -- 条件唯一约束辅助列（VIRTUAL：不占磁盘空间，兼容 FK 限制）
    `platform_tenant_id` BIGINT UNSIGNED
        GENERATED ALWAYS AS (
            CASE WHEN source_type = 'platform_subdomain' THEN tenant_id ELSE NULL END
        ) VIRTUAL,
    `custom_domain_ref` BIGINT UNSIGNED
        GENERATED ALWAYS AS (
            CASE WHEN source_type = 'custom_domain' THEN tenant_domain_id ELSE NULL END
        ) VIRTUAL,

    `created_at` DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at` DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    UNIQUE KEY `uk_caddy_site_state_platform` (`platform_tenant_id`),
    UNIQUE KEY `uk_caddy_site_state_custom`   (`custom_domain_ref`),
    UNIQUE KEY `uk_caddy_site_state_domain`   (`normalized_domain`),
    KEY `idx_caddy_site_state_tenant`        (`tenant_id`),
    KEY `idx_caddy_site_state_td`            (`tenant_domain_id`),
    KEY `idx_caddy_site_state_desired`       (`desired_present`),
    KEY `idx_caddy_site_state_apply_result`  (`last_apply_result`),

    -- 注意：不再使用 FOREIGN KEY，改用应用层保障参照完整性。
    -- 原因：MySQL 9.x ERROR 3192 禁止在 GENERATED 列基础列上建 FK。

    CONSTRAINT `chk_caddy_site_state_source_ref` CHECK (
        (source_type = 'platform_subdomain' AND tenant_id IS NOT NULL AND tenant_domain_id IS NULL) OR
        (source_type = 'custom_domain' AND tenant_id IS NOT NULL AND tenant_domain_id IS NOT NULL)
    )
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ─────────────────────────────────────────────────────────────────────────────
-- 53. caddy_apply_log  (DEPRECATED — retained for audit history)
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `caddy_apply_log` (
    `id`                   BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `caddy_site_state_id`  BIGINT UNSIGNED NULL,
    `action`               ENUM('create','update','delete','reconcile','startup') NOT NULL,
    `result`               ENUM('success','failed','rollback') NOT NULL,
    `caddy_validate_ok`    TINYINT(1)      NOT NULL DEFAULT 0,
    `caddy_reload_ok`      TINYINT(1)      NOT NULL DEFAULT 0,
    `detail_json`          JSON            NULL,
    `error_message`        TEXT            NULL,
    `created_at`           DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    KEY `idx_caddy_apply_log_site`    (`caddy_site_state_id`),
    KEY `idx_caddy_apply_log_created` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


-- ─────────────────────────────────────────────────────────────────────────────
-- auto_generated_pages  (Theme fallback architecture P0 — migration 026)
-- Tracks pages auto-created by the build pipeline as fallbacks. Currently
-- only multi-language stub pages — when site declares language X but a
-- content lacks an X translation, the exporter emits a noindex placeholder
-- pointing readers to the canonical version.
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS `auto_generated_pages` (
    `id`              BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
    `tenant_id`       BIGINT UNSIGNED NOT NULL,
    `reason`          ENUM('lang_fallback') NOT NULL COMMENT '兜底原因；P0 仅 lang_fallback',
    `slug`            VARCHAR(255) NOT NULL,
    `language`        VARCHAR(16) NOT NULL,
    `canonical_lang`  VARCHAR(16) NULL DEFAULT NULL,
    `canonical_url`   VARCHAR(512) NULL DEFAULT NULL,
    `build_id`        BIGINT UNSIGNED NULL DEFAULT NULL,
    `created_at`      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX `idx_tenant_reason` (`tenant_id`, `reason`),
    INDEX `idx_slug_lang`     (`slug`, `language`),
    INDEX `idx_build`         (`build_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='自动生成的兜底页面：多语言降级 stub 跟踪表';


-- ═════════════════════════════════════════════════════════════════════════════
-- SEED DATA
-- ═════════════════════════════════════════════════════════════════════════════

-- ─────────────────────────────────────────────────────────────────────────────
-- roles
-- ─────────────────────────────────────────────────────────────────────────────
INSERT IGNORE INTO `roles` (`name`, `display_name`, `description`) VALUES
    ('super_admin', 'Super Admin', 'Full system access with no restrictions'),
    ('admin',       'Admin',       'Site administration with most privileges'),
    ('editor',      'Editor',      'Can manage and publish all content'),
    ('author',      'Author',      'Can create and manage own content'),
    ('member',      'Member',      'Registered member with basic access'),
    ('creator',     'Creator',     '创作者：可创建和管理自己的内容'),
    ('finance',     'Finance',     '财务：查看资金/订单/收益、审批提现，不可改内容与权限');

-- ─────────────────────────────────────────────────────────────────────────────
-- creator_plans  (creator identity plans)
-- ─────────────────────────────────────────────────────────────────────────────
INSERT IGNORE INTO `creator_plans`
    (`name`, `slug`, `description`, `price`, `currency`, `billing_cycle`, `trial_days`,
     `features`, `sort_order`, `is_default`, `highlight`, `status`)
VALUES (
    '普通', 'free', '普通创作者，拥有子域名和基础发布能力',
    0, 'CNY', 'free', 0,
    '{"storage_mb":500,"custom_domains":0,"visitor_plans":0,"custom_pages":0,"collaborators":0,"custom_payment":false,"custom_ads":false,"custom_branding":false,"paid_themes":false,"api_access":false,"priority_build":false,"multi_language":false,"max_import_size_mb":0,"max_media_size_mb":0}',
    0, 1, 0, 'active'
);

INSERT IGNORE INTO `creator_plans`
    (`name`, `slug`, `description`, `price`, `currency`, `billing_cycle`, `trial_days`,
     `features`, `sort_order`, `is_default`, `highlight`, `status`)
VALUES (
    '认证', 'verified', '认证创作者，解锁域名绑定、订阅计划和内容变现能力',
    0, 'CNY', 'monthly', 0,
    '{"storage_mb":5120,"custom_domains":1,"visitor_plans":-1,"custom_pages":-1,"collaborators":0,"custom_payment":true,"custom_ads":false,"custom_branding":true,"paid_themes":true,"api_access":false,"priority_build":false,"multi_language":false,"max_import_size_mb":0,"max_media_size_mb":0}',
    20, 0, 1, 'active'
);

-- ─────────────────────────────────────────────────────────────────────────────
-- capability_catalog  (migrations 010, 011, 012, 013)
-- ─────────────────────────────────────────────────────────────────────────────
INSERT IGNORE INTO `capability_catalog`
    (`code`, `name`, `layer`, `resource`, `operation`, `scope`, `quota_key`, `description`, `status`)
VALUES
-- migration 010: creator domain
('menu.creator.contents.list',        '创作者内容列表菜单',   'menu',   'creator_menu', 'view',               'tenant', NULL,             '显示内容管理入口',          'active'),
('menu.creator.taxonomy',             '分类标签菜单',         'menu',   'creator_menu', 'view',               'tenant', NULL,             '显示分类与标签入口',        'active'),
('menu.creator.settings.design',      '外观设计菜单',         'menu',   'creator_menu', 'view',               'tenant', NULL,             '显示外观设计入口',          'active'),
('menu.creator.settings.navigation',  '导航菜单设置菜单',     'menu',   'creator_menu', 'view',               'tenant', NULL,             '显示导航设置入口',          'active'),
('menu.creator.settings.domain',      '域名管理菜单',         'menu',   'creator_menu', 'view',               'tenant', 'custom_domains', '显示域名管理入口',          'active'),
('menu.creator.settings.billing',     '套餐管理菜单',         'menu',   'creator_menu', 'view',               'tenant', NULL,             '显示套餐管理入口',          'active'),
('menu.creator.settings.payment',     '支付设置菜单',         'menu',   'creator_menu', 'view',               'tenant', 'custom_payment', '显示支付设置入口',          'active'),
('menu.creator.templates',            '模板编辑菜单',         'menu',   'creator_menu', 'view',               'tenant', NULL,             '显示模板编辑入口',          'active'),
('menu.creator.themes.marketplace',   '主题市场菜单',         'menu',   'creator_menu', 'view',               'tenant', 'paid_themes',    '显示主题市场入口',          'active'),
('menu.creator.visitor_plans',        '访客订阅菜单',         'menu',   'creator_menu', 'view',               'tenant', 'visitor_plans',  '显示访客订阅入口',          'active'),
('action.domain.create',              '创建域名',             'action', 'domain',       'create',             'tenant', 'custom_domains', '创建自定义域名',            'active'),
('action.domain.delete',              '删除域名',             'action', 'domain',       'delete',             'tenant', 'custom_domains', '删除自定义域名',            'active'),
('action.domain.verify',              '验证域名',             'action', 'domain',       'verify',             'tenant', 'custom_domains', '验证域名解析',              'active'),
('action.design.update',              '更新外观设计',         'action', 'design',       'update',             'tenant', NULL,             '更新主题参数与自定义样式',  'active'),
('action.navigation.update',          '更新导航',             'action', 'navigation',   'update',             'tenant', NULL,             '更新站点导航',              'active'),
('action.payment.custom_config',      '配置自定义支付',       'action', 'payment',      'update',             'tenant', 'custom_payment', '配置 Stripe/PayPal/X402',  'active'),
('action.template.read',              '读取模板',             'action', 'template',     'read',               'tenant', NULL,             '读取主题模板文件',          'active'),
('action.template.write',             '写入模板',             'action', 'template',     'write',              'tenant', NULL,             '写入主题模板文件',          'active'),
('action.theme.install_paid',         '安装付费主题',         'action', 'theme',        'install_paid',       'tenant', 'paid_themes',    '安装付费主题',              'active'),
('action.visitor_plan.create',        '创建访客订阅计划',     'action', 'visitor_plan', 'create',             'tenant', 'visitor_plans',  '创建访客计划',              'active'),
('action.visitor_plan.update',        '更新访客订阅计划',     'action', 'visitor_plan', 'update',             'tenant', 'visitor_plans',  '更新访客计划',              'active'),
('action.visitor_plan.delete',        '删除访客订阅计划',     'action', 'visitor_plan', 'delete',             'tenant', 'visitor_plans',  '删除访客计划',              'active'),
('action.build.priority',             '优先构建',             'action', 'build',        'priority',           'tenant', 'priority_build', '触发优先构建',              'active'),
('data.content.read.tenant',          '读取租户内容数据',     'data',   'content',      'read',               'tenant', NULL,             '访问租户内容数据',          'active'),
('data.domain.read.tenant',           '读取租户域名数据',     'data',   'domain',       'read',               'tenant', NULL,             '访问租户域名数据',          'active'),
('data.payment_settings.read.tenant', '读取租户支付设置',     'data',   'payment_settings', 'read',           'tenant', NULL,             '访问租户支付设置',          'active'),
-- migration 012: import tool
('menu.creator.imports',              '导入工具菜单',         'menu',   'creator_menu', 'view',               'tenant', NULL,             '显示导入工具入口',          'active'),
('action.import.create',              '创建导入任务',         'action', 'import',       'create',             'tenant', NULL,             '创建导入任务',              'active'),
('action.import.preflight',           '导入预检',             'action', 'import',       'preflight',          'tenant', NULL,             '执行导入预检',              'active'),
('action.import.execute',             '执行导入',             'action', 'import',       'execute',            'tenant', NULL,             '执行导入任务',              'active'),
('action.import.cancel',              '取消导入',             'action', 'import',       'cancel',             'tenant', NULL,             '取消导入任务',              'active'),
('action.import.rollback',            '回滚导入',             'action', 'import',       'rollback',           'tenant', NULL,             '回滚导入任务',              'active'),
('data.import.read.tenant',           '读取导入任务',         'data',   'import',       'read',               'tenant', NULL,             '读取导入任务数据',          'active'),
-- migration 013: localization
('menu.creator.settings.localization','多语言设置菜单',       'menu',   'creator_menu', 'view',               'tenant', 'multi_language', '显示多语言设置入口',        'active'),
('action.site.localization.update',   '更新站点多语言配置',   'action', 'site',         'update_localization','tenant', 'multi_language', '更新 default_language/auto_detect/home_slugs', 'active');

-- report 11 §C: content curation (featured/recommended/pinned)
INSERT IGNORE INTO `capability_catalog`
    (`code`, `name`, `layer`, `resource`, `operation`, `scope`, `quota_key`, `description`, `status`)
VALUES
('action.curation.manage',            '内容运营(精华/推荐/置顶)', 'action', 'curation',     'manage',             'tenant', NULL,             '创作者站内运营标记与排序',  'active');

-- report 11 §A: admin-domain capabilities (finance role + RBAC 职能化)
INSERT IGNORE INTO `capability_catalog`
    (`code`, `name`, `layer`, `resource`, `operation`, `scope`, `quota_key`, `description`, `status`)
VALUES
('admin.action.finance.read',         '查看资金数据',  'action', 'finance',    'read',     'global', NULL, '钱包/订单/充值/收益列表与详情', 'active'),
('admin.action.finance.export',       '导出资金数据',  'action', 'finance',    'export',   'global', NULL, '导出对账/报表',                'active'),
('admin.action.withdrawal.review',    '审批提现',      'action', 'withdrawal', 'review',   'global', NULL, '提现批准/拒绝',                'active'),
('admin.action.content.moderate',     '内容审核/运营', 'action', 'content',    'moderate', 'global', NULL, '隐藏/恢复/审核/精选等',         'active'),
('admin.action.content.write',        '后台编辑内容',  'action', 'content',    'write',    'global', NULL, '后台代编辑/发布',              'active');

-- report 11 §B: collaborator management capabilities
INSERT IGNORE INTO `capability_catalog`
    (`code`, `name`, `layer`, `resource`, `operation`, `scope`, `quota_key`, `description`, `status`)
VALUES
('menu.creator.members',       '团队/协作者菜单', 'menu',   'creator_menu', 'view',   'tenant', 'collaborators', '显示团队管理入口', 'active'),
('action.collaborator.read',   '查看协作者',      'action', 'collaborator', 'read',   'tenant', NULL,            '查看成员与邀请',   'active'),
('action.collaborator.manage', '管理协作者',      'action', 'collaborator', 'manage', 'tenant', 'collaborators', '邀请/移除/改角色', 'active');

-- report 11 §Git binding: creator Git-sync configuration capabilities
INSERT IGNORE INTO `capability_catalog`
    (`code`, `name`, `layer`, `resource`, `operation`, `scope`, `quota_key`, `description`, `status`)
VALUES
('menu.creator.settings.git', 'Git 同步菜单',  'menu',   'creator_menu', 'view',   'tenant', NULL, '显示 Git 同步设置入口', 'active'),
('action.git.config',         '配置 Git 同步', 'action', 'git',          'config', 'tenant', NULL, '绑定仓库/分支、生成 Webhook 密钥、开关同步', 'active');

-- ─────────────────────────────────────────────────────────────────────────────
-- role_capabilities  (migrations 010, 011, 012, 013)
-- ─────────────────────────────────────────────────────────────────────────────
INSERT IGNORE INTO `role_capabilities` (`role_name`, `capability_code`, `effect`) VALUES
-- creator baseline (migration 010)
('creator', 'menu.creator.contents.list',        'allow'),
('creator', 'menu.creator.taxonomy',             'allow'),
('creator', 'menu.creator.settings.design',      'allow'),
('creator', 'menu.creator.settings.navigation',  'allow'),
('creator', 'menu.creator.settings.domain',      'allow'),
('creator', 'menu.creator.settings.billing',     'allow'),
('creator', 'menu.creator.settings.payment',     'allow'),
('creator', 'menu.creator.templates',            'allow'),
('creator', 'menu.creator.themes.marketplace',   'allow'),
('creator', 'menu.creator.visitor_plans',        'allow'),
('creator', 'action.domain.create',              'allow'),
('creator', 'action.domain.delete',              'allow'),
('creator', 'action.domain.verify',              'allow'),
('creator', 'action.design.update',              'allow'),
('creator', 'action.navigation.update',          'allow'),
('creator', 'action.payment.custom_config',      'allow'),
('creator', 'action.template.read',              'allow'),
('creator', 'action.template.write',             'allow'),
('creator', 'action.theme.install_paid',         'allow'),
('creator', 'action.visitor_plan.create',        'allow'),
('creator', 'action.visitor_plan.update',        'allow'),
('creator', 'action.visitor_plan.delete',        'allow'),
('creator', 'action.build.priority',             'allow'),
('creator', 'data.content.read.tenant',          'allow'),
('creator', 'data.domain.read.tenant',           'allow'),
('creator', 'data.payment_settings.read.tenant', 'allow'),
-- editor baseline (migration 010)
('editor',  'menu.creator.contents.list',        'allow'),
('editor',  'menu.creator.taxonomy',             'allow'),
('editor',  'menu.creator.templates',            'allow'),
('editor',  'action.navigation.update',          'allow'),
('editor',  'action.template.read',              'allow'),
('editor',  'action.template.write',             'allow'),
('editor',  'data.content.read.tenant',          'allow'),
-- admin baseline (migration 010)
('admin',   'menu.creator.contents.list',        'allow'),
('admin',   'menu.creator.settings.domain',      'allow'),
('admin',   'action.domain.create',              'allow'),
('admin',   'data.content.read.tenant',          'allow'),
-- super_admin baseline (migration 010)
('super_admin', 'menu.creator.contents.list',    'allow'),
('super_admin', 'menu.creator.settings.domain',  'allow'),
('super_admin', 'action.domain.create',          'allow'),
('super_admin', 'data.content.read.tenant',      'allow'),
-- migration 012: import tool
('creator', 'menu.creator.imports',              'allow'),
('creator', 'action.import.create',              'allow'),
('creator', 'action.import.preflight',           'allow'),
('creator', 'action.import.execute',             'allow'),
('creator', 'action.import.cancel',              'allow'),
('creator', 'action.import.rollback',            'allow'),
('creator', 'data.import.read.tenant',           'allow'),
('editor',  'menu.creator.imports',              'allow'),
('editor',  'data.import.read.tenant',           'allow'),
-- migration 013: localization
('creator',     'menu.creator.settings.localization', 'allow'),
('creator',     'action.site.localization.update',    'allow'),
('editor',      'menu.creator.settings.localization', 'allow'),
('editor',      'action.site.localization.update',    'allow'),
('admin',       'menu.creator.settings.localization', 'allow'),
('admin',       'action.site.localization.update',    'allow'),
('super_admin', 'menu.creator.settings.localization', 'allow'),
('super_admin', 'action.site.localization.update',    'allow');

-- report 11 §C: content curation capability
INSERT IGNORE INTO `role_capabilities` (`role_name`, `capability_code`, `effect`) VALUES
('creator', 'action.curation.manage', 'allow'),
('editor',  'action.curation.manage', 'allow');

-- report 11 §A: finance + editor admin-domain capabilities
INSERT IGNORE INTO `role_capabilities` (`role_name`, `capability_code`, `effect`) VALUES
('finance', 'admin.action.finance.read',      'allow'),
('finance', 'admin.action.finance.export',    'allow'),
('finance', 'admin.action.withdrawal.review', 'allow'),
('editor',  'admin.action.content.moderate',  'allow'),
('editor',  'admin.action.content.write',     'allow');

-- report 11 §B: collaborator management (site owner)
INSERT IGNORE INTO `role_capabilities` (`role_name`, `capability_code`, `effect`) VALUES
('creator', 'menu.creator.members',       'allow'),
('creator', 'action.collaborator.read',   'allow'),
('creator', 'action.collaborator.manage', 'allow');

-- report 11 §Git binding: Git-sync config (site owner)
INSERT IGNORE INTO `role_capabilities` (`role_name`, `capability_code`, `effect`) VALUES
('creator', 'menu.creator.settings.git', 'allow'),
('creator', 'action.git.config',         'allow');

-- ─────────────────────────────────────────────────────────────────────────────
-- site_configs  (migrations 003, 007, 018, 019, 020, 021)
-- ─────────────────────────────────────────────────────────────────────────────
INSERT IGNORE INTO `site_configs` (`config_key`, `config_value`, `value_type`, `description`) VALUES
-- migration 003: creator promotion
('creator_promotion_enabled',              'false', 'bool',   '是否开启创作者自动晋升'),
('creator_promotion_mode',                 'all',   'string', '晋升条件模式: any=满足任一, all=满足所有'),
('creator_promotion_min_followers',        '10',    'int',    '最低粉丝数'),
('creator_promotion_min_likes',            '50',    'int',    '最低获赞数'),
('creator_promotion_min_posts',            '5',     'int',    '最低发帖数'),
('creator_promotion_min_account_age_days', '30',    'int',    '最低账号天数'),
('creator_promotion_auto_approve',         'false', 'bool',   '满足条件后是否自动晋升(否则需审批)'),
-- migration 007: moderation
('platform.content_moderation',           'false', 'bool',   '主站内容发布是否需要审核'),
('platform.comment_moderation',           'false', 'bool',   '主站评论是否需要审核'),
('creator.content_moderation_default',    'false', 'bool',   '创作者站点内容默认是否需要审核'),
('creator.comment_moderation_default',    'false', 'bool',   '创作者站点评论默认是否需要审核'),
('platform.registration_enabled',         'true',  'bool',   '是否允许新用户注册'),
-- migration 018: platform payment gateways
('payment.provider',                    '',      'string', '平台支付网关提供商 (stripe | paypal | x402)'),
('payment.stripe.secret_key',           '',      'string', 'Stripe Secret Key (sk_live_xxx 或 sk_test_xxx)'),
('payment.stripe.publishable_key',      '',      'string', 'Stripe Publishable Key (pk_live_xxx 或 pk_test_xxx)'),
('payment.stripe.webhook_secret',       '',      'string', 'Stripe Webhook Signing Secret (whsec_xxx)'),
('payment.paypal.client_id',            '',      'string', 'PayPal App Client ID'),
('payment.paypal.client_secret',        '',      'string', 'PayPal App Client Secret'),
('payment.paypal.sandbox',              'false', 'bool',   'PayPal 沙箱模式 (true/false)'),
('payment.paypal.webhook_id',           '',      'string', 'PayPal Webhook ID'),
('payment.x402.recipient_address',      '',      'string', 'x402 收款钱包地址 (0x...)'),
('payment.x402.chain',                  'base',  'string', 'x402 链名称 (base | ethereum | base-sepolia)'),
('payment.x402.facilitator_url',        '',      'string', 'x402 Facilitator URL (留空使用默认)'),
-- migration 019: ling wallet system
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
('platform.ling.visitor_pay_with_ling',     'true',    'bool',   '访客付费是否走灵体系（false 全局回退到旧逻辑）'),
-- migration 020: import file size
('platform.import.max_file_size_mb',        '50',      'int',    'Import tool: max upload file size in MB. 0 = platform default. Per-plan override via creator_plans.features.max_import_size_mb (-1 = unlimited, N = MB cap).'),
-- migration 021: media upload size
('platform.media.max_upload_size_mb',       '200',     'int',    'Media library and editor image upload max size in MB. Per-plan override via creator_plans.features.max_media_size_mb (-1 = unlimited, N = explicit MB cap, 0 = inherit this value).');

SET FOREIGN_KEY_CHECKS = 1;
