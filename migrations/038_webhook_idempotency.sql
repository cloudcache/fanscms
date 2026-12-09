-- 038_webhook_idempotency.sql
--
-- DB-level backstop for webhook double-activation (report 12 §P0-3). The real fix
-- is the in-transaction row-lock + re-check in subscription.processPayment; these
-- UNIQUE keys on order_id guarantee no two subscription rows share one paid order
-- even if a code path regresses. order_id is NULLable (legacy/free rows), and MySQL
-- permits multiple NULLs in a UNIQUE index, so those rows are unaffected.
--
-- A dirty DB from the pre-fix race may hold duplicate non-NULL order_id rows; the
-- dedup DELETE below keeps the lowest id per order before the index is added.

-- creator_plan_subscriptions
DELETE c1 FROM creator_plan_subscriptions c1
JOIN creator_plan_subscriptions c2
  ON c1.order_id = c2.order_id AND c1.order_id IS NOT NULL AND c1.id > c2.id;

ALTER TABLE creator_plan_subscriptions
    ADD UNIQUE KEY `uk_cps_order` (`order_id`);

-- visitor_subscriptions
DELETE v1 FROM visitor_subscriptions v1
JOIN visitor_subscriptions v2
  ON v1.order_id = v2.order_id AND v1.order_id IS NOT NULL AND v1.id > v2.id;

ALTER TABLE visitor_subscriptions
    ADD UNIQUE KEY `uk_vs_order` (`order_id`);
