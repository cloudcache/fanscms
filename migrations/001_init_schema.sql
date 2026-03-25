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
