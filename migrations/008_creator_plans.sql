-- 008_creator_plans.sql
-- Phase 1: Creator Plans & Visitor Subscription tables

-- 1. Creator Plans (admin-defined tiers for creators)
CREATE TABLE IF NOT EXISTS creator_plans (
    id              INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    name            VARCHAR(64) NOT NULL,
    slug            VARCHAR(64) NOT NULL UNIQUE,
    description     TEXT,

    -- Pricing
    price           DECIMAL(10,2) NOT NULL DEFAULT 0,
    currency        VARCHAR(8) NOT NULL DEFAULT 'CNY',
    billing_cycle   ENUM('monthly','quarterly','yearly','lifetime','free') NOT NULL DEFAULT 'free',
    trial_days      INT UNSIGNED NOT NULL DEFAULT 0,

    -- Feature limits (JSON)
    features        JSON NOT NULL,

    -- Display
    sort_order      INT UNSIGNED NOT NULL DEFAULT 0,
    is_default      TINYINT(1) NOT NULL DEFAULT 0,
    highlight       TINYINT(1) NOT NULL DEFAULT 0,
    status          ENUM('active','inactive','archived') NOT NULL DEFAULT 'active',

    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 2. Creator Plan Subscriptions (creator's subscription to a plan)
CREATE TABLE IF NOT EXISTS creator_plan_subscriptions (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id       BIGINT UNSIGNED NOT NULL,
    plan_id         INT UNSIGNED NOT NULL,
    order_id        BIGINT UNSIGNED,

    status          ENUM('active','trialing','grace_period','expired','canceled','past_due','suspended') NOT NULL DEFAULT 'active',
    started_at      TIMESTAMP NOT NULL,
    expires_at      TIMESTAMP NULL,
    canceled_at     TIMESTAMP NULL,
    trial_ends_at   TIMESTAMP NULL,

    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,

    INDEX idx_cps_tenant (tenant_id),
    INDEX idx_cps_plan (plan_id),
    FOREIGN KEY (tenant_id) REFERENCES tenants(id),
    FOREIGN KEY (plan_id) REFERENCES creator_plans(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 3. Visitor Plans (creator-defined plans for their readers)
CREATE TABLE IF NOT EXISTS visitor_plans (
    id              INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id       BIGINT UNSIGNED NOT NULL,

    name            VARCHAR(128) NOT NULL,
    slug            VARCHAR(128) NOT NULL,
    description     TEXT,

    -- Pricing
    price           DECIMAL(10,2) NOT NULL DEFAULT 0,
    currency        VARCHAR(8) NOT NULL DEFAULT 'CNY',
    billing_cycle   ENUM('monthly','quarterly','yearly','lifetime','free') NOT NULL DEFAULT 'monthly',
    trial_days      INT UNSIGNED NOT NULL DEFAULT 0,

    -- Access scope
    access_scope    ENUM('all','tagged') NOT NULL DEFAULT 'all',
    access_filter   JSON,

    -- Display
    sort_order      INT UNSIGNED NOT NULL DEFAULT 0,
    highlight       TINYINT(1) NOT NULL DEFAULT 0,
    status          ENUM('active','inactive','archived') NOT NULL DEFAULT 'active',

    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,

    UNIQUE KEY uk_vp_tenant_slug (tenant_id, slug),
    INDEX idx_vp_tenant_status (tenant_id, status),
    FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 4. Visitor Subscriptions (reader's subscription to a creator's plan)
CREATE TABLE IF NOT EXISTS visitor_subscriptions (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id       BIGINT UNSIGNED NOT NULL,
    user_id         BIGINT NOT NULL,
    plan_id         INT UNSIGNED NOT NULL,
    order_id        BIGINT UNSIGNED,

    status          ENUM('active','trialing','grace_period','expired','canceled','past_due') NOT NULL DEFAULT 'active',
    started_at      TIMESTAMP NOT NULL,
    expires_at      TIMESTAMP NULL,
    canceled_at     TIMESTAMP NULL,
    trial_ends_at   TIMESTAMP NULL,

    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,

    INDEX idx_vs_user_tenant (user_id, tenant_id),
    INDEX idx_vs_tenant_plan (tenant_id, plan_id),
    FOREIGN KEY (tenant_id) REFERENCES tenants(id),
    FOREIGN KEY (user_id) REFERENCES users(id),
    FOREIGN KEY (plan_id) REFERENCES visitor_plans(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 5. Add plan_id and plan_expires_at to tenants
ALTER TABLE tenants
    ADD COLUMN plan_id INT UNSIGNED DEFAULT NULL AFTER plan,
    ADD COLUMN plan_expires_at TIMESTAMP NULL AFTER plan_id;

-- 6. Seed default Free plan
INSERT INTO creator_plans (name, slug, description, price, currency, billing_cycle, trial_days, features, sort_order, is_default, highlight, status)
VALUES (
    'Free', 'free', '免费计划，适合新手创作者',
    0, 'CNY', 'free', 0,
    '{"storage_mb":500,"custom_domains":0,"visitor_plans":0,"custom_pages":0,"collaborators":0,"custom_payment":false,"custom_ads":false,"custom_branding":false,"paid_themes":false,"api_access":false,"priority_build":false}',
    0, 1, 0, 'active'
);
