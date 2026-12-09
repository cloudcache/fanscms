-- 035_finance_role_and_admin_caps.sql
--
-- A. Finance role + admin-domain RBAC capability gating.
-- See docs/reviews/11-rbac-collab-curation-design.md §A.
--
-- Backend swaps flat RequireRole("admin") on financial endpoints to
-- RequireAdminCapability(code). admin/super_admin auto-pass (backward compatible);
-- the finance role gains access purely via the capabilities seeded here.

-- 1) finance role
INSERT IGNORE INTO `roles` (`name`, `description`) VALUES
    ('finance', '财务：查看资金/订单/收益、审批提现，不可改内容与权限');

-- 2) admin-domain capabilities
INSERT IGNORE INTO `capability_catalog`
    (`code`, `name`, `layer`, `resource`, `operation`, `scope`, `quota_key`, `description`, `status`)
VALUES
    ('admin.action.finance.read',      '查看资金数据',  'action', 'finance',    'read',    'global', NULL, '钱包/订单/充值/收益列表与详情', 'active'),
    ('admin.action.finance.export',    '导出资金数据',  'action', 'finance',    'export',  'global', NULL, '导出对账/报表',                'active'),
    ('admin.action.withdrawal.review', '审批提现',      'action', 'withdrawal', 'review',  'global', NULL, '提现批准/拒绝',                'active'),
    ('admin.action.content.moderate',  '内容审核/运营', 'action', 'content',    'moderate','global', NULL, '隐藏/恢复/审核/精选等',         'active'),
    ('admin.action.content.write',     '后台编辑内容',  'action', 'content',    'write',   'global', NULL, '后台代编辑/发布',              'active');

-- 3) role → capability mappings
INSERT IGNORE INTO `role_capabilities` (`role_name`, `capability_code`, `effect`) VALUES
    -- finance: financial domain only
    ('finance', 'admin.action.finance.read',      'allow'),
    ('finance', 'admin.action.finance.export',    'allow'),
    ('finance', 'admin.action.withdrawal.review', 'allow'),
    -- editor: admin-side content moderation/editing (stacks with creator-domain caps)
    ('editor',  'admin.action.content.moderate',  'allow'),
    ('editor',  'admin.action.content.write',     'allow');
