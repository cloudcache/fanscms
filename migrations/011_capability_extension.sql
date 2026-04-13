-- 011_capability_extension.sql
-- Capability extension for template editing and paid-theme install refinement.

-- Ensure action.design.update is not globally tied to a boolean feature;
-- custom_branding remains checked only when custom_css is actually provided.
UPDATE capability_catalog
SET quota_key = NULL
WHERE code = 'action.design.update';

-- Add new creator menu/action capabilities for template editing.
INSERT IGNORE INTO capability_catalog (code, name, layer, resource, operation, scope, quota_key, description, status) VALUES
('menu.creator.templates', '模板编辑菜单', 'menu', 'creator_menu', 'view', 'tenant', NULL, '显示模板编辑入口', 'active'),
('action.template.read', '读取模板', 'action', 'template', 'read', 'tenant', NULL, '读取主题模板文件', 'active'),
('action.template.write', '写入模板', 'action', 'template', 'write', 'tenant', NULL, '写入主题模板文件', 'active');

-- Add baseline role capabilities.
INSERT IGNORE INTO role_capabilities (role_name, capability_code, effect) VALUES
('creator', 'menu.creator.templates', 'allow'),
('creator', 'action.template.read', 'allow'),
('creator', 'action.template.write', 'allow'),
('editor', 'menu.creator.templates', 'allow'),
('editor', 'action.template.read', 'allow'),
('editor', 'action.template.write', 'allow');

