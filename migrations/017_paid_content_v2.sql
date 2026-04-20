-- =========================================================
-- Migration 017: 付费内容 V2 — 访客等级 + 单篇购买
-- =========================================================

-- 1. visitor_plans 新增 tier_level (等级体系, per-creator)
--    0 = 通用订阅(任意订阅可见), 1+ = 等级从低到高
ALTER TABLE visitor_plans
    ADD COLUMN tier_level INT UNSIGNED NOT NULL DEFAULT 0 AFTER access_filter;

-- 2. contents 新增单篇定价字段
ALTER TABLE contents
    ADD COLUMN single_price DECIMAL(10,2) DEFAULT NULL AFTER pricing_rule,
    ADD COLUMN single_currency VARCHAR(8) DEFAULT 'CNY' AFTER single_price;

-- 3. 内容购买记录表
CREATE TABLE IF NOT EXISTS content_purchases (
    id           BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id    BIGINT UNSIGNED NOT NULL,
    content_id   BIGINT UNSIGNED NOT NULL,
    user_id      BIGINT UNSIGNED NOT NULL,
    order_id     BIGINT UNSIGNED NULL,
    amount       DECIMAL(10,2)  NOT NULL,
    currency     VARCHAR(8)     DEFAULT 'CNY',
    status       VARCHAR(20)    DEFAULT 'completed',
    purchased_at DATETIME(3)    NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    created_at   DATETIME(3)    NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    UNIQUE KEY uk_content_user (tenant_id, content_id, user_id),
    INDEX idx_cp_user (user_id, tenant_id),
    CONSTRAINT fk_cp_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
