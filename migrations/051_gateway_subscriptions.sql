-- 051_gateway_subscriptions.sql
--
-- Links a provider subscription (Stripe Subscription) to the local visitor
-- subscription + order, so invoice.paid / payment_failed / subscription.updated
-- webhooks can extend access, dunning state, and cancel-at-period-end.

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
