-- 005_seed_themes.sql: Seed default themes + fix visibility enum

-- Add missing visibility enum values
ALTER TABLE contents MODIFY COLUMN visibility ENUM('public','login_required','subscribed','subscribers_only','subscription_required','tier_required','purchased','hidden') NOT NULL DEFAULT 'public';

-- Change slug uniqueness to per-tenant
ALTER TABLE contents DROP INDEX uk_contents_slug, ADD UNIQUE KEY uk_tenant_slug (tenant_id, slug);
ALTER TABLE categories DROP INDEX uk_categories_slug, ADD UNIQUE KEY uk_tenant_cat_slug (tenant_id, slug);
ALTER TABLE tags DROP INDEX uk_tags_slug, ADD UNIQUE KEY uk_tenant_tag_slug (tenant_id, slug);

-- Seed default themes in theme_marketplace
-- Blog theme (Hugo-style)
INSERT INTO theme_marketplace (uuid, name, slug, description, long_description, author_name, version, engine_type, source_format, category, pricing, price, status, published_at, created_at, updated_at, package_path)
VALUES (
  UUID(), 'Blog', 'blog', '简洁优雅的博客主题，适合个人写作',
  '一款受 Hugo 启发的经典博客主题。支持文章列表、归档、标签云、代码高亮、响应式布局。\n\n特性：\n- 干净的排版\n- 深色/浅色模式\n- SEO 友好\n- RSS 输出\n- 代码高亮',
  '系统', '1.0.0', 'go', 'hugo', 'blog', 'free', 0,
  'published', NOW(), NOW(), NOW(), 'themes/blog'
) ON DUPLICATE KEY UPDATE name=name;

-- Magazine theme (Ghost-style)
INSERT INTO theme_marketplace (uuid, name, slug, description, long_description, author_name, version, engine_type, source_format, category, pricing, price, status, published_at, created_at, updated_at, package_path)
VALUES (
  UUID(), 'Magzone', 'magazine', '现代杂志风格主题，适合内容丰富的站点',
  '一款受 Ghost 启发的杂志风格主题。大图封面、多栏布局、特色文章轮播。\n\n特性：\n- 杂志式多栏布局\n- 特色文章轮播\n- 全屏封面图\n- 会员专区样式\n- 社交分享按钮',
  '系统', '1.0.0', 'go', 'ghost', 'magazine', 'free', 0,
  'published', NOW(), NOW(), NOW(), 'themes/magazine'
) ON DUPLICATE KEY UPDATE name=name;
