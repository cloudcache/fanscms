-- 044_membership_lifecycle.sql
--
-- Memberships/withdrawals lifecycle:
--   1. cancel_at_period_end so cancellation keeps access until expiry (Ghost-like)
--   2. restore paid access for legacy rows that were canceled immediately while
--      their paid period was still valid
--   3. payout reference/proof/timestamp for withdrawals (do not mark completed
--      before money has actually been sent)

ALTER TABLE `visitor_subscriptions`
    ADD COLUMN `cancel_at_period_end` BOOLEAN NOT NULL DEFAULT FALSE AFTER `trial_ends_at`;

UPDATE `visitor_subscriptions`
SET `status` = 'active', `cancel_at_period_end` = TRUE, `canceled_at` = NULL
WHERE `status` = 'canceled'
  AND `expires_at` IS NOT NULL
  AND `expires_at` > NOW();

ALTER TABLE `withdrawal_requests`
    ADD COLUMN `payout_reference` VARCHAR(255)  NULL AFTER `processed_at`,
    ADD COLUMN `payout_proof`     VARCHAR(1024) NULL AFTER `payout_reference`,
    ADD COLUMN `paid_at`          DATETIME(3)   NULL AFTER `payout_proof`;
