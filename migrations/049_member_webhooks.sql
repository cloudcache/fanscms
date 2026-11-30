-- 049_member_webhooks.sql
--
-- Creator-configured webhooks for member lifecycle events (member.subscribed,
-- member.canceled, member.label_changed, member.newsletter_opted_out, …).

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
