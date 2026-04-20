-- =========================================================
-- Migration 016: 移除 Handlebars 引擎支持，统一为 VARCHAR
--
-- 背景:
--   1. raymond (Go Handlebars) 库已归档，仅支持 Handlebars 3.0
--   2. Ghost {{#get}} helper 需要运行时 DB 查询，与 SSG 不兼容
--   3. 已从代码中完全移除 Handlebars 引擎，仅保留 Go html/template
--   4. Ghost/WordPress 仅保留内容导入，不再导入主题
-- =========================================================

-- 1. tenants.theme_engine: ENUM('go','handlebars') → VARCHAR(20)
ALTER TABLE tenants
    MODIFY COLUMN theme_engine VARCHAR(20) NOT NULL DEFAULT 'go';

-- 2. theme_marketplace.engine_type: ENUM('go','handlebars','dual') → VARCHAR(20)
ALTER TABLE theme_marketplace
    MODIFY COLUMN engine_type VARCHAR(20) NOT NULL DEFAULT 'go';

-- 3. build_notifications.type: ENUM → VARCHAR(20) (与 Go model 一致)
ALTER TABLE build_notifications
    MODIFY COLUMN `type` VARCHAR(20) NOT NULL;

-- 4. 清理：将任何残留的 handlebars/dual 值更新为 go
UPDATE tenants SET theme_engine = 'go' WHERE theme_engine != 'go';
UPDATE theme_marketplace SET engine_type = 'go' WHERE engine_type NOT IN ('go');
