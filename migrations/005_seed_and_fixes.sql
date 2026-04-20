-- 005_seed_and_fixes.sql: Fix visibility enum, per-tenant unique keys, seed default themes
-- Merged from 005_seed_marketplace_themes.sql + 005_seed_themes.sql

-- Add missing visibility enum values
ALTER TABLE contents MODIFY COLUMN visibility ENUM('public','login_required','subscribed','subscribers_only','subscription_required','tier_required','purchased','hidden') NOT NULL DEFAULT 'public';

-- Change slug uniqueness to per-tenant
ALTER TABLE contents DROP INDEX uk_contents_slug, ADD UNIQUE KEY uk_tenant_slug (tenant_id, slug);
ALTER TABLE categories DROP INDEX uk_categories_slug, ADD UNIQUE KEY uk_tenant_cat_slug (tenant_id, slug);
ALTER TABLE tags DROP INDEX uk_tags_slug, ADD UNIQUE KEY uk_tenant_tag_slug (tenant_id, slug);

-- Seed default themes in theme_marketplace
INSERT INTO theme_marketplace (
    uuid, name, slug, description, long_description,
    author_name, version, engine_type, source_format,
    category, tags, pricing, price,
    package_path, features, status, published_at,
    created_at, updated_at
) VALUES (
    UUID(), 'Blog', 'blog',
    'A clean Hugo-inspired technical blog theme with sidebar and table of contents',
    'Clean and professional blog theme inspired by Hugo. Features include:\n- Sticky sidebar with categories, tags, and about section\n- Technical blog optimized typography\n- Code block syntax highlighting support\n- Responsive two-column layout\n- Reading time and word count display\n- SEO-optimized meta tags\n- RSS feed support',
    'LookingGlass', '1.0.0', 'go', 'hugo',
    'blog', '["blog","hugo","tech","sidebar","minimal"]', 'free', 0,
    'themes/blog', '["sidebar","toc","code-highlight","responsive","seo","rss"]',
    'published', NOW(),
    NOW(), NOW()
), (
    UUID(), 'Magazine', 'magazine',
    'A bold Ghost-inspired magazine theme with featured posts and card grid layout',
    'Bold and modern magazine theme inspired by Ghost. Features include:\n- Featured hero post with full-width image\n- 3-column responsive card grid\n- Dark header and footer for dramatic contrast\n- Cover image hero on single articles\n- Tag pills and category badges\n- Inter font for clean, modern typography\n- Smooth hover animations',
    'LookingGlass', '1.0.0', 'go', 'ghost',
    'magazine', '["magazine","ghost","featured","cards","bold","modern"]', 'free', 0,
    'themes/magazine', '["featured-hero","card-grid","dark-header","cover-hero","responsive","animations"]',
    'published', NOW(),
    NOW(), NOW()
)
ON DUPLICATE KEY UPDATE updated_at = NOW();
