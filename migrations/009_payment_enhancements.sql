-- Add tenant_id to orders for tracking which tenant the payment belongs to
ALTER TABLE orders ADD COLUMN tenant_id BIGINT UNSIGNED DEFAULT NULL AFTER user_id;
ALTER TABLE orders ADD INDEX idx_orders_tenant (tenant_id);

-- Add source column to distinguish payment types
ALTER TABLE orders ADD COLUMN source VARCHAR(32) DEFAULT 'platform' AFTER extra;
-- source values: 'platform' (creator plan), 'creator' (visitor subscription)
