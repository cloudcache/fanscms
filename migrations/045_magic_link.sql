-- 045_magic_link.sql
--
-- Passwordless (magic link) login tokens: single-use, 15-minute TTL.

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
