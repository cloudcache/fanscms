-- 032_password_reset_tokens.sql
--
-- Forgot-password / self-service reset flow (J2). Stores a sha256 hash of the emailed
-- reset token (never the raw token), with an expiry and single-use marker. See
-- docs/reviews/09-journey-review.md (J2).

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
