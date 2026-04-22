-- ============================================================
-- 迁移：platform 子站内容（中英文介绍页）
-- 来源：本地 cms 库 tenant_id=2 (slug='platform')
-- 目标：远程服务器上 slug='platform' 的同名租户
--
-- 兼容 MySQL 8.0 全版本（不使用 8.0.19+ 的 row alias 语法）
--
-- 执行方式：
--   mysql -h <remote_host> -u cms -p cms < migrate_platform_content.sql
-- ============================================================

SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

SET @tenant_id = (SELECT id FROM tenants WHERE slug = 'main' LIMIT 1);
SET @author_id = (SELECT id FROM users  WHERE username = 'platform' LIMIT 1);

SELECT IF(@tenant_id IS NULL, CONVERT('ERROR: tenant slug=main not found', CHAR), CONCAT('tenant ok, id=', @tenant_id)) AS preflight_tenant;
SELECT IF(@author_id IS NULL, CONVERT('ERROR: user username=platform not found', CHAR), CONCAT('author ok, id=', @author_id))  AS preflight_author;

-- ── zh: 首页介绍 ──────────────────────────────────────────────
INSERT INTO contents (uuid, tenant_id, title, slug, type, status, visibility, language, author_id, block_file_path, content_hash, version, render_mode, single_price, single_currency, published_at, created_at, updated_at, deleted_at)
VALUES ('cb42fd50-2a18-45e8-85d9-fd212dcdc7b5', @tenant_id, 'LookingGlass 创作者平台', 'home-zh', 'page', 'published', 'public', 'zh-CN', @author_id, 'markdown/cb42fd50-2a18-45e8-85d9-fd212dcdc7b5/v1.md', 'f28e2c7e9a27b8b00ed116624d8d1a9d88525d6b24da0803932b5efb1d13f9d9', 1, 'static', NULL, 'CNY', '2026-04-08 14:51:44', '2026-04-08 14:50:50', '2026-04-14 09:14:14', NULL)
ON DUPLICATE KEY UPDATE title=VALUES(title), status=VALUES(status), visibility=VALUES(visibility), block_file_path=VALUES(block_file_path), content_hash=VALUES(content_hash), updated_at=VALUES(updated_at);

-- ── en: Home overview ─────────────────────────────────────────
INSERT INTO contents (uuid, tenant_id, title, slug, type, status, visibility, language, author_id, block_file_path, content_hash, version, render_mode, single_price, single_currency, published_at, created_at, updated_at, deleted_at)
VALUES ('31e0e28a-18c7-4aae-a8a8-6392c984db57', @tenant_id, 'LookingGlass Platform Overview', 'home-en', 'page', 'published', 'public', 'en-US', @author_id, 'markdown/31e0e28a-18c7-4aae-a8a8-6392c984db57/v1.md', '7301036bb68e82ed2fb817e458dd41fc4b3ade4021c033c9da9cafb49545ad70', 1, 'static', NULL, 'CNY', '2026-04-08 14:51:44', '2026-04-08 14:51:44', '2026-04-14 09:14:14', NULL)
ON DUPLICATE KEY UPDATE title=VALUES(title), status=VALUES(status), visibility=VALUES(visibility), block_file_path=VALUES(block_file_path), content_hash=VALUES(content_hash), updated_at=VALUES(updated_at);

-- ── zh: 创作者计划 ────────────────────────────────────────────
INSERT INTO contents (uuid, tenant_id, title, slug, type, status, visibility, language, author_id, block_file_path, content_hash, version, render_mode, single_price, single_currency, published_at, created_at, updated_at, deleted_at)
VALUES ('7f932f0c-c0c6-4410-97c4-140506eef765', @tenant_id, '创作者计划', 'plans-zh', 'page', 'published', 'public', 'zh-CN', @author_id, 'markdown/7f932f0c-c0c6-4410-97c4-140506eef765/v1.md', '0b00b3dd97c660b5d8e3d7540ba513c7fe28360c9114c31b3ebbb111a9272fcc', 1, 'static', NULL, 'CNY', '2026-04-08 14:51:44', '2026-04-08 14:51:44', '2026-04-14 09:14:14', NULL)
ON DUPLICATE KEY UPDATE title=VALUES(title), status=VALUES(status), visibility=VALUES(visibility), block_file_path=VALUES(block_file_path), content_hash=VALUES(content_hash), updated_at=VALUES(updated_at);

-- ── en: Creator Plans & Benefits ──────────────────────────────
INSERT INTO contents (uuid, tenant_id, title, slug, type, status, visibility, language, author_id, block_file_path, content_hash, version, render_mode, single_price, single_currency, published_at, created_at, updated_at, deleted_at)
VALUES ('9245f3e5-b84c-4a7f-b4ec-c4a84998382d', @tenant_id, 'Creator Plans & Benefits', 'plans-en', 'page', 'published', 'public', 'en-US', @author_id, 'markdown/9245f3e5-b84c-4a7f-b4ec-c4a84998382d/v1.md', '94a2dfe58b85f9eac920da459bf29321197096edeb26dbae155d54593822d5a9', 1, 'static', NULL, 'CNY', '2026-04-08 14:51:44', '2026-04-08 14:51:44', '2026-04-14 09:14:14', NULL)
ON DUPLICATE KEY UPDATE title=VALUES(title), status=VALUES(status), visibility=VALUES(visibility), block_file_path=VALUES(block_file_path), content_hash=VALUES(content_hash), updated_at=VALUES(updated_at);

-- ── zh: 编辑器能力 ────────────────────────────────────────────
INSERT INTO contents (uuid, tenant_id, title, slug, type, status, visibility, language, author_id, block_file_path, content_hash, version, render_mode, single_price, single_currency, published_at, created_at, updated_at, deleted_at)
VALUES ('3c3aabad-77d6-4fa3-a365-1dd03b7b7f4f', @tenant_id, '编辑器能力', 'editor-zh', 'page', 'published', 'public', 'zh-CN', @author_id, 'markdown/3c3aabad-77d6-4fa3-a365-1dd03b7b7f4f/v1.md', '307607dd3c830364d678d394d811694f6f7f6f37c0e9935d26b548e1c8393ec4', 1, 'static', NULL, 'CNY', '2026-04-08 14:51:44', '2026-04-08 14:51:44', '2026-04-14 09:14:14', NULL)
ON DUPLICATE KEY UPDATE title=VALUES(title), status=VALUES(status), visibility=VALUES(visibility), block_file_path=VALUES(block_file_path), content_hash=VALUES(content_hash), updated_at=VALUES(updated_at);

-- ── en: Editor Capabilities ───────────────────────────────────
INSERT INTO contents (uuid, tenant_id, title, slug, type, status, visibility, language, author_id, block_file_path, content_hash, version, render_mode, single_price, single_currency, published_at, created_at, updated_at, deleted_at)
VALUES ('a19cf921-7e31-42d3-acd2-89b65f0fba80', @tenant_id, 'Editor Capabilities', 'editor-en', 'page', 'published', 'public', 'en-US', @author_id, 'markdown/a19cf921-7e31-42d3-acd2-89b65f0fba80/v1.md', '414bc923f295027f12b88633aacf033665fc532224f57cf6470b58f14d25df66', 1, 'static', NULL, 'CNY', '2026-04-08 14:51:44', '2026-04-08 14:51:44', '2026-04-14 09:14:14', NULL)
ON DUPLICATE KEY UPDATE title=VALUES(title), status=VALUES(status), visibility=VALUES(visibility), block_file_path=VALUES(block_file_path), content_hash=VALUES(content_hash), updated_at=VALUES(updated_at);

-- ── zh: 平台特色功能 ──────────────────────────────────────────
INSERT INTO contents (uuid, tenant_id, title, slug, type, status, visibility, language, author_id, block_file_path, content_hash, version, render_mode, single_price, single_currency, published_at, created_at, updated_at, deleted_at)
VALUES ('00e2e7a1-b0b1-4e9c-a8b2-7703188a7999', @tenant_id, '平台特色功能', 'features-zh', 'page', 'published', 'public', 'zh-CN', @author_id, 'markdown/00e2e7a1-b0b1-4e9c-a8b2-7703188a7999/v1.md', 'aabb9934547c5f30b4ef03a10bd352a0dee60fa334813826db78dfbcce926771', 1, 'static', NULL, 'CNY', '2026-04-08 14:51:44', '2026-04-08 14:51:44', '2026-04-14 09:14:14', NULL)
ON DUPLICATE KEY UPDATE title=VALUES(title), status=VALUES(status), visibility=VALUES(visibility), block_file_path=VALUES(block_file_path), content_hash=VALUES(content_hash), updated_at=VALUES(updated_at);

-- ── en: Platform Features ─────────────────────────────────────
INSERT INTO contents (uuid, tenant_id, title, slug, type, status, visibility, language, author_id, block_file_path, content_hash, version, render_mode, single_price, single_currency, published_at, created_at, updated_at, deleted_at)
VALUES ('c6819572-864e-4122-9339-127558205542', @tenant_id, 'Platform Features', 'features-en', 'page', 'published', 'public', 'en-US', @author_id, 'markdown/c6819572-864e-4122-9339-127558205542/v1.md', '3d3b6b718d81e3ae71549f2fcb96987e2957f4810a001d149e55cbfbb65e25e8', 1, 'static', NULL, 'CNY', '2026-04-08 14:51:44', '2026-04-08 14:51:44', '2026-04-14 09:14:14', NULL)
ON DUPLICATE KEY UPDATE title=VALUES(title), status=VALUES(status), visibility=VALUES(visibility), block_file_path=VALUES(block_file_path), content_hash=VALUES(content_hash), updated_at=VALUES(updated_at);

-- ── zh: 迁移指南 ──────────────────────────────────────────────
INSERT INTO contents (uuid, tenant_id, title, slug, type, status, visibility, language, author_id, block_file_path, content_hash, version, render_mode, single_price, single_currency, published_at, created_at, updated_at, deleted_at)
VALUES ('8721d9d8-26e3-433d-acad-e359469b3b77', @tenant_id, '迁移指南', 'migration-zh', 'page', 'published', 'public', 'zh-CN', @author_id, 'markdown/8721d9d8-26e3-433d-acad-e359469b3b77/v1.md', '5fb5d6cdb07867de23910250eccb4ece17b7c37113cd19132bfd1c83988f89a1', 1, 'static', NULL, 'CNY', '2026-04-08 14:51:44', '2026-04-08 14:51:44', '2026-04-14 09:14:14', NULL)
ON DUPLICATE KEY UPDATE title=VALUES(title), status=VALUES(status), visibility=VALUES(visibility), block_file_path=VALUES(block_file_path), content_hash=VALUES(content_hash), updated_at=VALUES(updated_at);

-- ── en: Migration Guide ───────────────────────────────────────
INSERT INTO contents (uuid, tenant_id, title, slug, type, status, visibility, language, author_id, block_file_path, content_hash, version, render_mode, single_price, single_currency, published_at, created_at, updated_at, deleted_at)
VALUES ('3ef89110-3c2c-4131-bee8-b4ec333143fb', @tenant_id, 'Migration Guide', 'migration-en', 'page', 'published', 'public', 'en-US', @author_id, 'markdown/3ef89110-3c2c-4131-bee8-b4ec333143fb/v1.md', '1daa1b7eecd4720b6d79c94976995b010023d1c2d45b510cdd5b64457db4f1a0', 1, 'static', NULL, 'CNY', '2026-04-08 14:51:44', '2026-04-08 14:51:44', '2026-04-14 09:14:14', NULL)
ON DUPLICATE KEY UPDATE title=VALUES(title), status=VALUES(status), visibility=VALUES(visibility), block_file_path=VALUES(block_file_path), content_hash=VALUES(content_hash), updated_at=VALUES(updated_at);

SET FOREIGN_KEY_CHECKS = 1;

-- ── 验证 ──────────────────────────────────────────────────────
SELECT id, uuid, title, slug, language, status
FROM contents
WHERE tenant_id = @tenant_id AND deleted_at IS NULL
ORDER BY language, slug;
