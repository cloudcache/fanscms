-- 037_git_config_capability.sql
--
-- Creator-facing Git-sync binding (configure repo + webhook). Capability gated so
-- only the site owner (creator role) can bind a repository.
-- See docs/reviews/11-...md §Git binding.

INSERT IGNORE INTO `capability_catalog`
    (`code`, `name`, `layer`, `resource`, `operation`, `scope`, `quota_key`, `description`, `status`)
VALUES
    ('menu.creator.settings.git', 'Git 同步菜单', 'menu',   'creator_menu', 'view',   'tenant', NULL, '显示 Git 同步设置入口', 'active'),
    ('action.git.config',         '配置 Git 同步', 'action', 'git',          'config', 'tenant', NULL, '绑定仓库/分支、生成 Webhook 密钥、开关同步', 'active');

INSERT IGNORE INTO `role_capabilities` (`role_name`, `capability_code`, `effect`) VALUES
    ('creator', 'menu.creator.settings.git', 'allow'),
    ('creator', 'action.git.config',         'allow');
