-- =========================================================
-- Migration 019: 灵（Líng）虚拟货币与钱包体系
-- =========================================================
-- 参考 docs/design-ling-wallet.md
-- 创建 6 张钱包/收益/提现相关表，为 creator_plans 新增差异化费率字段，
-- 并在 site_configs 表中种入平台级灵配置项。

-- ---------------------------------------------------------
-- 1. user_wallets — 每个用户的灵钱包
-- ---------------------------------------------------------
CREATE TABLE IF NOT EXISTS user_wallets (
    id               BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    user_id          BIGINT UNSIGNED  NOT NULL UNIQUE,
    balance          BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    frozen_balance   BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    total_recharged  BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    total_spent      BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    created_at       DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at       DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
                                       ON UPDATE CURRENT_TIMESTAMP(3),
    INDEX idx_uw_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------
-- 2. wallet_transactions — 钱包流水（不可变）
-- ---------------------------------------------------------
CREATE TABLE IF NOT EXISTS wallet_transactions (
    id            BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    user_id       BIGINT UNSIGNED  NOT NULL,
    type          VARCHAR(32)      NOT NULL,
    amount        BIGINT           NOT NULL,
    balance_after BIGINT UNSIGNED  NOT NULL,
    ref_type      VARCHAR(32)      NULL,
    ref_id        BIGINT UNSIGNED  NULL,
    remark        VARCHAR(256)     NULL,
    created_at    DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    INDEX idx_wt_user (user_id, created_at),
    INDEX idx_wt_ref  (ref_type, ref_id),
    INDEX idx_wt_type (type)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------
-- 3. recharge_orders — 充值订单
-- ---------------------------------------------------------
CREATE TABLE IF NOT EXISTS recharge_orders (
    id              BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    order_no        VARCHAR(64)      NOT NULL UNIQUE,
    user_id         BIGINT UNSIGNED  NOT NULL,
    fiat_amount     DECIMAL(10,2)    NOT NULL,
    fiat_currency   VARCHAR(8)       NOT NULL DEFAULT 'CNY',
    ling_amount     BIGINT UNSIGNED  NOT NULL,
    exchange_rate   DECIMAL(10,4)    NOT NULL DEFAULT 1.0000,
    payment_channel VARCHAR(32)      NULL,
    provider_ref    VARCHAR(128)     NULL,
    status          VARCHAR(20)      NOT NULL DEFAULT 'pending',
    paid_at         DATETIME(3)      NULL,
    created_at      DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at      DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
                                     ON UPDATE CURRENT_TIMESTAMP(3),
    INDEX idx_ro_user (user_id, status),
    INDEX idx_ro_status (status, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------
-- 4. creator_earnings — 创作者收益汇总
-- ---------------------------------------------------------
CREATE TABLE IF NOT EXISTS creator_earnings (
    id                    BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    tenant_id             BIGINT UNSIGNED  NOT NULL UNIQUE,
    creator_id            BIGINT UNSIGNED  NOT NULL,
    available_ling        BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    frozen_ling           BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    total_earned_ling     BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    total_platform_fee    BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    total_withdrawn_ling  BIGINT UNSIGNED  NOT NULL DEFAULT 0,
    created_at            DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at            DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
                                           ON UPDATE CURRENT_TIMESTAMP(3),
    INDEX idx_ce_creator (creator_id),
    CONSTRAINT fk_ce_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------
-- 5. creator_earning_records — 创作者收益明细
-- ---------------------------------------------------------
CREATE TABLE IF NOT EXISTS creator_earning_records (
    id            BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    tenant_id     BIGINT UNSIGNED  NOT NULL,
    creator_id    BIGINT UNSIGNED  NOT NULL,
    type          VARCHAR(32)      NOT NULL,
    gross_ling    BIGINT UNSIGNED  NOT NULL,
    fee_ling      BIGINT UNSIGNED  NOT NULL,
    fee_rate      DECIMAL(5,4)     NOT NULL,
    net_ling      BIGINT UNSIGNED  NOT NULL,
    payer_user_id BIGINT UNSIGNED  NULL,
    ref_type      VARCHAR(32)      NULL,
    ref_id        BIGINT UNSIGNED  NULL,
    created_at    DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    INDEX idx_cer_tenant (tenant_id, created_at),
    INDEX idx_cer_creator (creator_id, created_at),
    INDEX idx_cer_payer  (payer_user_id),
    INDEX idx_cer_ref    (ref_type, ref_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------
-- 6. withdrawal_requests — 创作者提现申请
-- ---------------------------------------------------------
CREATE TABLE IF NOT EXISTS withdrawal_requests (
    id                   BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    creator_id           BIGINT UNSIGNED  NOT NULL,
    tenant_id            BIGINT UNSIGNED  NOT NULL,
    ling_amount          BIGINT UNSIGNED  NOT NULL,
    exchange_rate        DECIMAL(10,4)    NOT NULL,
    fiat_amount_gross    DECIMAL(10,2)    NOT NULL,
    withdrawal_fee_rate  DECIMAL(5,4)     NOT NULL,
    withdrawal_fee_fiat  DECIMAL(10,2)    NOT NULL,
    fiat_amount_net      DECIMAL(10,2)    NOT NULL,
    fiat_currency        VARCHAR(8)       NOT NULL DEFAULT 'CNY',
    payment_channel      VARCHAR(32)      NULL,
    payment_account      VARCHAR(512)     NULL,
    status               VARCHAR(20)      NOT NULL DEFAULT 'pending',
    auto_approved        TINYINT(1)       NOT NULL DEFAULT 0,
    admin_note           VARCHAR(512)     NULL,
    processed_by         BIGINT UNSIGNED  NULL,
    processed_at         DATETIME(3)      NULL,
    created_at           DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at           DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
                                          ON UPDATE CURRENT_TIMESTAMP(3),
    INDEX idx_wr_creator (creator_id, status),
    INDEX idx_wr_tenant  (tenant_id),
    INDEX idx_wr_status  (status, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------
-- 7. creator_plans 新增差异化手续费字段（决策 #2）
--    NULL 表示使用全局 platform.ling.creator_fee_rate
-- ---------------------------------------------------------
ALTER TABLE creator_plans
    ADD COLUMN earning_fee_rate DECIMAL(5,4) DEFAULT NULL
        COMMENT '平台手续费率覆盖：NULL 使用全局 platform.ling.creator_fee_rate'
        AFTER features;

-- ---------------------------------------------------------
-- 8. tenants 为访客付费通道新增 admin 可控字段（决策 #7）
--    disable_ling=1 时该创作者的访客订阅/单篇购买回退直连创作者自配网关；
--    仅 admin 可修改（业务层控制权限）。
-- ---------------------------------------------------------
ALTER TABLE tenants
    ADD COLUMN ling_disabled TINYINT(1) NOT NULL DEFAULT 0
        COMMENT '是否禁用灵支付（访客支付回退直连网关），仅 admin 可设'
        AFTER plan_expires_at;

-- ---------------------------------------------------------
-- 9. site_configs 种入平台级灵配置项
-- ---------------------------------------------------------
INSERT INTO site_configs (config_key, config_value, value_type, description)
VALUES
    ('platform.ling.name',                      '灵',      'string', '虚拟货币显示名称'),
    ('platform.ling.symbol',                    '✦',       'string', '虚拟货币界面符号'),
    ('platform.ling.exchange_rate',             '1.0000',  'string', '1 CNY = N 灵 汇率'),
    ('platform.ling.min_recharge',              '10',      'int',    '单次最低充值（灵）'),
    ('platform.ling.max_recharge',              '50000',   'int',    '单次最高充值（灵）'),
    ('platform.ling.creator_fee_rate',          '0.1000',  'string', '平台手续费率（0~1，创作者收入扣除）'),
    ('platform.ling.withdrawal_fee_rate',       '0.0100',  'string', '提现税务/手续费率（0~1）'),
    ('platform.ling.min_withdrawal',            '100',     'int',    '最低单次提现金额（灵）'),
    ('platform.ling.withdrawal_require_approval','true',   'bool',   '提现是否一律需要管理员审批'),
    ('platform.ling.withdrawal_auto_threshold', '0',       'int',    '自动审批阈值（灵），<= 此值且非 require_approval 时自动打款；0 表示关闭自动审批'),
    ('platform.ling.visitor_pay_with_ling',     'true',    'bool',   '访客付费是否走灵体系（false 全局回退到旧逻辑）')
ON DUPLICATE KEY UPDATE config_key = config_key;
