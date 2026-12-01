-- 050_newsletter_retry.sql
--
-- Track delivery attempts so failed newsletter sends can be retried a bounded
-- number of times, and stale 'sending' campaigns can be recovered.

ALTER TABLE `newsletter_deliveries`
    ADD COLUMN `attempts` INT NOT NULL DEFAULT 0 AFTER `status`;
