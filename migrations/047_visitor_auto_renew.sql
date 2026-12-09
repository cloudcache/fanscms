-- 047_visitor_auto_renew.sql
--
-- Opt-in automatic renewal for visitor (site membership) subscriptions paid with
-- Ling, plus a marker so renewal reminders are sent once per period.

ALTER TABLE `visitor_subscriptions`
    ADD COLUMN `auto_renew` BOOLEAN NOT NULL DEFAULT FALSE AFTER `cancel_at_period_end`,
    ADD COLUMN `renewal_reminder_sent_at` DATETIME NULL AFTER `auto_renew`;
