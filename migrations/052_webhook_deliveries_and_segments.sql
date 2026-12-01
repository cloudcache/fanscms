-- 052_webhook_deliveries_and_segments.sql
--
-- Durable member-webhook deliveries with retry/backoff, and rule-based saved
-- member segments for newsletter audiences.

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

ALTER TABLE `newsletter_campaigns`
    ADD COLUMN `segment_id` BIGINT UNSIGNED NULL AFTER `label_id`;
