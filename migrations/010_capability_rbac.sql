-- 010_capability_rbac.sql
-- RBAC capability catalog + role/plan capability mapping

CREATE TABLE IF NOT EXISTS capability_catalog (
    id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    code          VARCHAR(128) NOT NULL,
    name          VARCHAR(128) NOT NULL,
    layer         ENUM('menu','data','action') NOT NULL,
    resource      VARCHAR(64) NOT NULL,
    operation     VARCHAR(64) NOT NULL,
    scope         ENUM('self','tenant','global','all') NULL,
    quota_key     VARCHAR(64) NULL,
    description   TEXT NULL,
    status        ENUM('active','inactive') NOT NULL DEFAULT 'active',
    created_at    TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at    TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_capability_code (code),
    KEY idx_capability_layer_resource (layer, resource),
    KEY idx_capability_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS role_capabilities (
    id               BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    role_name        VARCHAR(64) NOT NULL,
    capability_code  VARCHAR(128) NOT NULL,
    effect           ENUM('allow','deny') NOT NULL DEFAULT 'allow',
    created_at       TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at       TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_role_capability (role_name, capability_code),
    KEY idx_role_capabilities_role (role_name),
    CONSTRAINT fk_role_capabilities_capability_code
        FOREIGN KEY (capability_code) REFERENCES capability_catalog(code)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS creator_plan_capabilities (
    id               BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    plan_id          INT UNSIGNED NOT NULL,
    capability_code  VARCHAR(128) NOT NULL,
    effect           ENUM('allow','deny') NOT NULL DEFAULT 'allow',
    created_at       TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at       TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_plan_capability (plan_id, capability_code),
    KEY idx_plan_capabilities_plan (plan_id),
    CONSTRAINT fk_plan_capabilities_plan
        FOREIGN KEY (plan_id) REFERENCES creator_plans(id)
        ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT fk_plan_capabilities_capability_code
        FOREIGN KEY (capability_code) REFERENCES capability_catalog(code)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Seed capability catalog (creator domain, initial set)
INSERT IGNORE INTO capability_catalog (code, name, layer, resource, operation, scope, quota_key, description, status) VALUES
('menu.creator.contents.list', '创作者内容列表菜单', 'menu', 'creator_menu', 'view', 'tenant', NULL, '显示内容管理入口', 'active'),
('menu.creator.taxonomy', '分类标签菜单', 'menu', 'creator_menu', 'view', 'tenant', NULL, '显示分类与标签入口', 'active'),
('menu.creator.settings.design', '外观设计菜单', 'menu', 'creator_menu', 'view', 'tenant', NULL, '显示外观设计入口', 'active'),
('menu.creator.settings.navigation', '导航菜单设置菜单', 'menu', 'creator_menu', 'view', 'tenant', NULL, '显示导航设置入口', 'active'),
('menu.creator.settings.domain', '域名管理菜单', 'menu', 'creator_menu', 'view', 'tenant', 'custom_domains', '显示域名管理入口', 'active'),
('menu.creator.settings.billing', '套餐管理菜单', 'menu', 'creator_menu', 'view', 'tenant', NULL, '显示套餐管理入口', 'active'),
('menu.creator.settings.payment', '支付设置菜单', 'menu', 'creator_menu', 'view', 'tenant', 'custom_payment', '显示支付设置入口', 'active'),
('menu.creator.templates', '模板编辑菜单', 'menu', 'creator_menu', 'view', 'tenant', NULL, '显示模板编辑入口', 'active'),
('menu.creator.themes.marketplace', '主题市场菜单', 'menu', 'creator_menu', 'view', 'tenant', 'paid_themes', '显示主题市场入口', 'active'),
('menu.creator.visitor_plans', '访客订阅菜单', 'menu', 'creator_menu', 'view', 'tenant', 'visitor_plans', '显示访客订阅入口', 'active'),
('action.domain.create', '创建域名', 'action', 'domain', 'create', 'tenant', 'custom_domains', '创建自定义域名', 'active'),
('action.domain.delete', '删除域名', 'action', 'domain', 'delete', 'tenant', 'custom_domains', '删除自定义域名', 'active'),
('action.domain.verify', '验证域名', 'action', 'domain', 'verify', 'tenant', 'custom_domains', '验证域名解析', 'active'),
('action.design.update', '更新外观设计', 'action', 'design', 'update', 'tenant', NULL, '更新主题参数与自定义样式', 'active'),
('action.navigation.update', '更新导航', 'action', 'navigation', 'update', 'tenant', NULL, '更新站点导航', 'active'),
('action.payment.custom_config', '配置自定义支付', 'action', 'payment', 'update', 'tenant', 'custom_payment', '配置 Stripe/PayPal/X402', 'active'),
('action.template.read', '读取模板', 'action', 'template', 'read', 'tenant', NULL, '读取主题模板文件', 'active'),
('action.template.write', '写入模板', 'action', 'template', 'write', 'tenant', NULL, '写入主题模板文件', 'active'),
('action.theme.install_paid', '安装付费主题', 'action', 'theme', 'install_paid', 'tenant', 'paid_themes', '安装付费主题', 'active'),
('action.visitor_plan.create', '创建访客订阅计划', 'action', 'visitor_plan', 'create', 'tenant', 'visitor_plans', '创建访客计划', 'active'),
('action.visitor_plan.update', '更新访客订阅计划', 'action', 'visitor_plan', 'update', 'tenant', 'visitor_plans', '更新访客计划', 'active'),
('action.visitor_plan.delete', '删除访客订阅计划', 'action', 'visitor_plan', 'delete', 'tenant', 'visitor_plans', '删除访客计划', 'active'),
('action.build.priority', '优先构建', 'action', 'build', 'priority', 'tenant', 'priority_build', '触发优先构建', 'active'),
('data.content.read.tenant', '读取租户内容数据', 'data', 'content', 'read', 'tenant', NULL, '访问租户内容数据', 'active'),
('data.domain.read.tenant', '读取租户域名数据', 'data', 'domain', 'read', 'tenant', NULL, '访问租户域名数据', 'active'),
('data.payment_settings.read.tenant', '读取租户支付设置', 'data', 'payment_settings', 'read', 'tenant', NULL, '访问租户支付设置', 'active');

-- Seed role baseline capabilities (creator baseline)
INSERT IGNORE INTO role_capabilities (role_name, capability_code, effect) VALUES
('creator', 'menu.creator.contents.list', 'allow'),
('creator', 'menu.creator.taxonomy', 'allow'),
('creator', 'menu.creator.settings.design', 'allow'),
('creator', 'menu.creator.settings.navigation', 'allow'),
('creator', 'menu.creator.settings.domain', 'allow'),
('creator', 'menu.creator.settings.billing', 'allow'),
('creator', 'menu.creator.settings.payment', 'allow'),
('creator', 'menu.creator.templates', 'allow'),
('creator', 'menu.creator.themes.marketplace', 'allow'),
('creator', 'menu.creator.visitor_plans', 'allow'),
('creator', 'action.domain.create', 'allow'),
('creator', 'action.domain.delete', 'allow'),
('creator', 'action.domain.verify', 'allow'),
('creator', 'action.design.update', 'allow'),
('creator', 'action.navigation.update', 'allow'),
('creator', 'action.payment.custom_config', 'allow'),
('creator', 'action.template.read', 'allow'),
('creator', 'action.template.write', 'allow'),
('creator', 'action.theme.install_paid', 'allow'),
('creator', 'action.visitor_plan.create', 'allow'),
('creator', 'action.visitor_plan.update', 'allow'),
('creator', 'action.visitor_plan.delete', 'allow'),
('creator', 'action.build.priority', 'allow'),
('creator', 'data.content.read.tenant', 'allow'),
('creator', 'data.domain.read.tenant', 'allow'),
('creator', 'data.payment_settings.read.tenant', 'allow'),
('editor', 'menu.creator.contents.list', 'allow'),
('editor', 'menu.creator.taxonomy', 'allow'),
('editor', 'menu.creator.templates', 'allow'),
('editor', 'action.navigation.update', 'allow'),
('editor', 'action.template.read', 'allow'),
('editor', 'action.template.write', 'allow'),
('editor', 'data.content.read.tenant', 'allow'),
('admin', 'menu.creator.contents.list', 'allow'),
('admin', 'menu.creator.settings.domain', 'allow'),
('admin', 'action.domain.create', 'allow'),
('admin', 'data.content.read.tenant', 'allow'),
('super_admin', 'menu.creator.contents.list', 'allow'),
('super_admin', 'menu.creator.settings.domain', 'allow'),
('super_admin', 'action.domain.create', 'allow'),
('super_admin', 'data.content.read.tenant', 'allow');
