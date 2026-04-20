-- Migration 018: Seed site_configs with platform payment gateway keys
-- These keys are managed by admin via /admin/configs (UI: 后台 > 支付设置)
-- Values are empty by default; admin must fill in their credentials.
-- Creator payment gateways are stored separately in tenants.settings JSON
-- and managed via creator center (/creator/payment-settings).

INSERT INTO site_configs (config_key, config_value, value_type, description)
VALUES
    -- Active provider selector
    ('payment.provider',                    '',      'string', '平台支付网关提供商 (stripe | paypal | x402)'),

    -- Stripe
    ('payment.stripe.secret_key',           '',      'string', 'Stripe Secret Key (sk_live_xxx 或 sk_test_xxx)'),
    ('payment.stripe.publishable_key',      '',      'string', 'Stripe Publishable Key (pk_live_xxx 或 pk_test_xxx)'),
    ('payment.stripe.webhook_secret',       '',      'string', 'Stripe Webhook Signing Secret (whsec_xxx)'),

    -- PayPal
    ('payment.paypal.client_id',            '',      'string', 'PayPal App Client ID'),
    ('payment.paypal.client_secret',        '',      'string', 'PayPal App Client Secret'),
    ('payment.paypal.sandbox',              'false', 'bool',   'PayPal 沙箱模式 (true/false)'),
    ('payment.paypal.webhook_id',           '',      'string', 'PayPal Webhook ID'),

    -- x402 (blockchain)
    ('payment.x402.recipient_address',      '',      'string', 'x402 收款钱包地址 (0x...)'),
    ('payment.x402.chain',                  'base',  'string', 'x402 链名称 (base | ethereum | base-sepolia)'),
    ('payment.x402.facilitator_url',        '',      'string', 'x402 Facilitator URL (留空使用默认)')

ON DUPLICATE KEY UPDATE config_key = config_key;
