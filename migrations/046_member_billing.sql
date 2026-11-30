-- 046_member_billing.sql
--
-- Map (tenant, member, gateway) → provider customer id so members can open the
-- hosted billing portal (invoices, card update, cancellation).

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
