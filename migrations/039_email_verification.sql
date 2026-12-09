-- 039_email_verification.sql
--
-- Hard-gate email verification (report 12 §P1). Single-use token proving email
-- ownership; mirrors password_reset_tokens.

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
