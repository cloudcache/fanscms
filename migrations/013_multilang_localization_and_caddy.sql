-- 013_multilang_localization_and_caddy.sql
-- Add multi_language feature gate and localization capability seeds.

-- 1) Ensure all plans have a multi_language key in features JSON.
UPDATE creator_plans
SET features = JSON_SET(features, '$.multi_language', false)
WHERE JSON_EXTRACT(features, '$.multi_language') IS NULL;

-- 2) Enable multi_language for common paid plan slugs.
UPDATE creator_plans
SET features = JSON_SET(features, '$.multi_language', true)
WHERE slug IN ('pro', 'creator_pro', 'business', 'enterprise');

-- 3) Capability catalog extensions for localization setting.
INSERT IGNORE INTO capability_catalog (code, name, layer, resource, operation, scope, quota_key, description, status) VALUES
('menu.creator.settings.localization', '多语言设置菜单', 'menu', 'creator_menu', 'view', 'tenant', 'multi_language', '显示多语言设置入口', 'active'),
('action.site.localization.update', '更新站点多语言配置', 'action', 'site', 'update_localization', 'tenant', 'multi_language', '更新 default_language/auto_detect/home_slugs', 'active');

-- 4) Role baseline permissions.
INSERT IGNORE INTO role_capabilities (role_name, capability_code, effect) VALUES
('creator', 'menu.creator.settings.localization', 'allow'),
('creator', 'action.site.localization.update', 'allow'),
('editor', 'menu.creator.settings.localization', 'allow'),
('editor', 'action.site.localization.update', 'allow'),
('admin', 'menu.creator.settings.localization', 'allow'),
('admin', 'action.site.localization.update', 'allow'),
('super_admin', 'menu.creator.settings.localization', 'allow'),
('super_admin', 'action.site.localization.update', 'allow');
