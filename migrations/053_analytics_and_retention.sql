-- 053_analytics_and_retention.sql
--
-- Member attribution source, newsletter open tracking, and delivery retention.

ALTER TABLE `visitor_subscriptions`
    ADD COLUMN `source` VARCHAR(32) NULL AFTER `cancel_at_period_end`;

ALTER TABLE `newsletter_deliveries`
    ADD COLUMN `opened_at` DATETIME NULL AFTER `sent_at`,
    ADD COLUMN `open_count` INT NOT NULL DEFAULT 0 AFTER `opened_at`;
