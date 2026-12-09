-- 041_email_verification_backfill.sql
--
-- Email verification became a hard gate on creator mutations. Accounts created
-- before verification existed have email_verified_at IS NULL and would be blocked
-- from every write operation. Treat those pre-existing accounts as verified; only
-- accounts that register after this release go through the verification flow.
--
-- Idempotent: after the first run the WHERE clause matches nothing.

UPDATE `users`
SET `email_verified_at` = COALESCE(`created_at`, NOW())
WHERE `email_verified_at` IS NULL
  AND `deleted_at` IS NULL;
