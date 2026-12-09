-- 031_user_token_version.sql
--
-- Add users.token_version to support session revocation on password change/reset (J4).
-- The auth service stamps the user's token_version into each issued refresh token and
-- re-checks it on refresh; bumping the version invalidates all outstanding refresh
-- tokens for that user. See docs/reviews/09-journey-review.md (J4).

ALTER TABLE `users`
    ADD COLUMN `token_version` INT UNSIGNED NOT NULL DEFAULT 0
    COMMENT 'bumped on password change/reset to revoke refresh tokens'
    AFTER `locked_until`;
