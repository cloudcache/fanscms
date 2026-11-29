-- 040_account_deletion.sql
--
-- Self-service account closure + delayed erasure (report 12 §P1).
-- 'deactivated' status (login already rejects non-active) + a timestamp so the
-- scheduler can erase PII after the retention window.

ALTER TABLE `users`
    MODIFY `status` ENUM('active','disabled','banned','deactivated') NOT NULL DEFAULT 'active';

ALTER TABLE `users`
    ADD COLUMN `deactivated_at` DATETIME NULL DEFAULT NULL
    COMMENT 'self-service closure time; erased after retention' AFTER `email_verified_at`;
