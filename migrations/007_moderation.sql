-- =========================================================
-- Migration 007: 审核体系 + 站点管控
-- =========================================================

SET NAMES utf8mb4;

-- 1. tenants 表新增审核和管控字段
ALTER TABLE tenants
    ADD COLUMN content_moderation ENUM('inherit','required','off') NOT NULL DEFAULT 'inherit'
        COMMENT '内容审核: inherit=继承平台默认, required=强制审核, off=无需审核'
        AFTER per_page,
    ADD COLUMN comment_moderation ENUM('inherit','required','off') NOT NULL DEFAULT 'inherit'
        COMMENT '评论审核: 同上'
        AFTER content_moderation,
    ADD COLUMN suspend_reason TEXT NULL
        COMMENT '管理员关闭理由 (创作者可见)'
        AFTER comment_moderation,
    ADD COLUMN suspend_message TEXT NULL
        COMMENT '访客看到的友好提示'
        AFTER suspend_reason;

-- 2. contents 表新增管理员备注
ALTER TABLE contents
    ADD COLUMN admin_note TEXT NULL
        COMMENT '管理员隐藏/关闭理由 (创作者可见)'
        AFTER visibility;

-- 3. 平台全局配置 (种子数据)
-- 默认: 允许直接发布、允许直接评论
INSERT INTO site_configs (config_key, config_value, value_type, description) VALUES
    ('platform.content_moderation', 'false', 'bool', '主站内容发布是否需要审核'),
    ('platform.comment_moderation', 'false', 'bool', '主站评论是否需要审核'),
    ('creator.content_moderation_default', 'false', 'bool', '创作者站点内容默认是否需要审核'),
    ('creator.comment_moderation_default', 'false', 'bool', '创作者站点评论默认是否需要审核'),
    ('platform.registration_enabled', 'true', 'bool', '是否允许新用户注册')
ON DUPLICATE KEY UPDATE config_key = config_key;
