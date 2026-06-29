-- 033_money_to_cents.sql
--
-- Convert all FIAT money amount columns from DECIMAL(10,2) (major units, e.g. 19.99)
-- to BIGINT minor units (cents/分, e.g. 1999). Ling columns were always integer and are
-- unchanged; rate columns (exchange_rate, *_fee_rate, rating_avg) stay DECIMAL.
-- See docs/reviews/03-database.md (D6).
--
-- ⚠️⚠️ DESTRUCTIVE & IRREVERSIBLE on money data, and NOT run-verified against MySQL here
--     (no MySQL in dev; Go tests use sqlite + AutoMigrate from the int64 structs). You MUST:
--       1. Back up the database first.
--       2. Run on a staging copy and reconcile a few rows (DECIMAL × 100 == new BIGINT).
--       3. Deploy the matching application build (which now reads/writes cents) ATOMICALLY
--          with this migration — an old build against the new schema would mis-handle amounts.
--
-- Per column: widen precision first so ×100 cannot overflow, multiply+round, then narrow to BIGINT.

-- subscription_products.price
ALTER TABLE `subscription_products` MODIFY `price` DECIMAL(16,2) NOT NULL;
UPDATE `subscription_products` SET `price` = ROUND(`price` * 100);
ALTER TABLE `subscription_products` MODIFY `price` BIGINT NOT NULL;

-- orders.amount
ALTER TABLE `orders` MODIFY `amount` DECIMAL(16,2) NOT NULL;
UPDATE `orders` SET `amount` = ROUND(`amount` * 100);
ALTER TABLE `orders` MODIFY `amount` BIGINT NOT NULL;

-- contents.single_price (nullable)
ALTER TABLE `contents` MODIFY `single_price` DECIMAL(16,2) NULL;
UPDATE `contents` SET `single_price` = ROUND(`single_price` * 100) WHERE `single_price` IS NOT NULL;
ALTER TABLE `contents` MODIFY `single_price` BIGINT NULL DEFAULT NULL;

-- creator_plans.price
ALTER TABLE `creator_plans` MODIFY `price` DECIMAL(16,2) NOT NULL DEFAULT 0;
UPDATE `creator_plans` SET `price` = ROUND(`price` * 100);
ALTER TABLE `creator_plans` MODIFY `price` BIGINT NOT NULL DEFAULT 0;

-- theme_marketplace.price
ALTER TABLE `theme_marketplace` MODIFY `price` DECIMAL(16,2) DEFAULT 0;
UPDATE `theme_marketplace` SET `price` = ROUND(`price` * 100);
ALTER TABLE `theme_marketplace` MODIFY `price` BIGINT DEFAULT 0;

-- visitor_plans.price
ALTER TABLE `visitor_plans` MODIFY `price` DECIMAL(16,2) NOT NULL DEFAULT 0;
UPDATE `visitor_plans` SET `price` = ROUND(`price` * 100);
ALTER TABLE `visitor_plans` MODIFY `price` BIGINT NOT NULL DEFAULT 0;

-- content_purchases.amount
ALTER TABLE `content_purchases` MODIFY `amount` DECIMAL(16,2) NOT NULL;
UPDATE `content_purchases` SET `amount` = ROUND(`amount` * 100);
ALTER TABLE `content_purchases` MODIFY `amount` BIGINT NOT NULL;

-- recharge_orders.fiat_amount
ALTER TABLE `recharge_orders` MODIFY `fiat_amount` DECIMAL(16,2) NOT NULL;
UPDATE `recharge_orders` SET `fiat_amount` = ROUND(`fiat_amount` * 100);
ALTER TABLE `recharge_orders` MODIFY `fiat_amount` BIGINT NOT NULL;

-- withdrawal_requests.{fiat_amount_gross, withdrawal_fee_fiat, fiat_amount_net}
ALTER TABLE `withdrawal_requests`
    MODIFY `fiat_amount_gross`   DECIMAL(16,2) NOT NULL,
    MODIFY `withdrawal_fee_fiat` DECIMAL(16,2) NOT NULL,
    MODIFY `fiat_amount_net`     DECIMAL(16,2) NOT NULL;
UPDATE `withdrawal_requests` SET
    `fiat_amount_gross`   = ROUND(`fiat_amount_gross` * 100),
    `withdrawal_fee_fiat` = ROUND(`withdrawal_fee_fiat` * 100),
    `fiat_amount_net`     = ROUND(`fiat_amount_net` * 100);
ALTER TABLE `withdrawal_requests`
    MODIFY `fiat_amount_gross`   BIGINT NOT NULL,
    MODIFY `withdrawal_fee_fiat` BIGINT NOT NULL,
    MODIFY `fiat_amount_net`     BIGINT NOT NULL;
