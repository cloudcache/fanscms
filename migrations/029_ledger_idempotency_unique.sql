-- 029_ledger_idempotency_unique.sql
--
-- Enforce wallet/earnings ledger idempotency at the database level.
--
-- Background: the wallet service deduplicates ledger writes in application code on
-- (ref_type, ref_id, type) for wallet_transactions and (ref_type, ref_id) for
-- creator_earning_records. The row lock taken during a mutation is on the wallet /
-- earnings balance row, NOT on the ledger ref — so two concurrent webhook deliveries
-- for the same payment can both pass the in-transaction existence check before either
-- commits, producing a double credit/debit. A UNIQUE constraint makes the second insert
-- fail at commit, closing the race. See docs/reviews/03-database.md (D5).
--
-- ref_type / ref_id are nullable; MySQL permits multiple NULLs in a UNIQUE index, so
-- manual adjustments without a ref are unaffected.
--
-- NOTE: if this database already contains duplicate (ref_type, ref_id[, type]) ledger
-- rows, these statements will fail. Dedupe those rows manually before applying.

ALTER TABLE `wallet_transactions`
    DROP INDEX `idx_wt_ref`,
    ADD UNIQUE KEY `uk_wt_ref` (`ref_type`, `ref_id`, `type`);

ALTER TABLE `creator_earning_records`
    DROP INDEX `idx_cer_ref`,
    ADD UNIQUE KEY `uk_cer_ref` (`ref_type`, `ref_id`);
