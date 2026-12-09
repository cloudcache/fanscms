-- 030_money_table_fks.sql
--
-- Add foreign keys to the financial tables so money/earnings rows can no longer
-- reference non-existent users or tenants (orphan protection). See
-- docs/reviews/03-database.md (D1/D2).
--
-- Root cause this addresses (D2): users.id is signed BIGINT (the schema-wide id
-- convention; ~16 existing FKs reference it from signed columns), but the newer
-- financial tables declared their user/creator id columns as BIGINT UNSIGNED, so
-- no FK could be created. This migration aligns those id columns to signed BIGINT
-- to match users.id, then adds the constraints. (tenant_id columns stay UNSIGNED to
-- match tenants.id, which is unsigned.)
--
-- ⚠️ PRE-FLIGHT — this migration has NOT been executed against MySQL in development
--    (no MySQL available; the Go test suite uses sqlite + GORM AutoMigrate, which does
--    not exercise this file). Validate on a staging copy before production. It WILL fail if:
--      * any financial row references a user_id/creator_id/tenant_id with no matching
--        parent row (delete/fix orphans first), or
--      * a referenced parent column is not indexed (users.id / tenants.id are PKs, so OK).
--    Find orphans before running, e.g.:
--      SELECT * FROM wallet_transactions wt LEFT JOIN users u ON u.id = wt.user_id WHERE u.id IS NULL;
--      SELECT * FROM withdrawal_requests wr LEFT JOIN tenants t ON t.id = wr.tenant_id WHERE t.id IS NULL;

-- 1) Align id column signedness to users.id (signed BIGINT).
ALTER TABLE `user_wallets`            MODIFY `user_id`       BIGINT NOT NULL;
ALTER TABLE `wallet_transactions`     MODIFY `user_id`       BIGINT NOT NULL;
ALTER TABLE `recharge_orders`         MODIFY `user_id`       BIGINT NOT NULL;
ALTER TABLE `creator_earnings`        MODIFY `creator_id`    BIGINT NOT NULL;
ALTER TABLE `creator_earning_records` MODIFY `creator_id`    BIGINT NOT NULL;
ALTER TABLE `creator_earning_records` MODIFY `payer_user_id` BIGINT NULL;
ALTER TABLE `withdrawal_requests`     MODIFY `creator_id`    BIGINT NOT NULL;
ALTER TABLE `withdrawal_requests`     MODIFY `processed_by`  BIGINT NULL;

-- 2) Add the foreign keys. ON DELETE RESTRICT protects money/earnings history from
--    being orphaned by a user/tenant delete; nullable bookkeeping refs use SET NULL.
ALTER TABLE `user_wallets`
    ADD CONSTRAINT `fk_uw_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE;

ALTER TABLE `wallet_transactions`
    ADD CONSTRAINT `fk_wt_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE;

ALTER TABLE `recharge_orders`
    ADD CONSTRAINT `fk_ro_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE;

ALTER TABLE `creator_earnings`
    ADD CONSTRAINT `fk_ce_creator` FOREIGN KEY (`creator_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE;

ALTER TABLE `creator_earning_records`
    ADD CONSTRAINT `fk_cer_tenant`  FOREIGN KEY (`tenant_id`)     REFERENCES `tenants` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
    ADD CONSTRAINT `fk_cer_creator` FOREIGN KEY (`creator_id`)    REFERENCES `users` (`id`)   ON DELETE RESTRICT ON UPDATE CASCADE,
    ADD CONSTRAINT `fk_cer_payer`   FOREIGN KEY (`payer_user_id`) REFERENCES `users` (`id`)   ON DELETE SET NULL ON UPDATE CASCADE;

ALTER TABLE `withdrawal_requests`
    ADD CONSTRAINT `fk_wr_creator`      FOREIGN KEY (`creator_id`)   REFERENCES `users` (`id`)   ON DELETE RESTRICT ON UPDATE CASCADE,
    ADD CONSTRAINT `fk_wr_tenant`       FOREIGN KEY (`tenant_id`)    REFERENCES `tenants` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
    ADD CONSTRAINT `fk_wr_processed_by` FOREIGN KEY (`processed_by`) REFERENCES `users` (`id`)   ON DELETE SET NULL ON UPDATE CASCADE;
