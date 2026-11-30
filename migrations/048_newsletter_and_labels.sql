-- 048_newsletter_and_labels.sql
--
-- Member segmentation (labels) and newsletters (audience targeting + queued send).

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
    `error`       VARCHAR(512)    NULL,
    `sent_at`     DATETIME        NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_nd` (`campaign_id`, `user_id`),
    INDEX `idx_nd_campaign_status` (`campaign_id`, `status`),
    CONSTRAINT `fk_nd_campaign` FOREIGN KEY (`campaign_id`) REFERENCES `newsletter_campaigns` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
