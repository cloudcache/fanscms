-- 038_content_kind_and_media_composer.sql
-- Adds first-class writing form metadata and content-media bindings for
-- article / short post / photo / video creator publishing flows.

ALTER TABLE contents
  ADD COLUMN content_kind VARCHAR(32) NOT NULL DEFAULT 'article' AFTER type,
  ADD INDEX idx_contents_tenant_kind_status (tenant_id, content_kind, status),
  ADD INDEX idx_contents_tenant_type_kind (tenant_id, type, content_kind);

CREATE TABLE IF NOT EXISTS content_media (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  tenant_id BIGINT UNSIGNED NOT NULL,
  content_id BIGINT UNSIGNED NOT NULL,
  media_id BIGINT UNSIGNED NOT NULL,
  role VARCHAR(32) NOT NULL DEFAULT 'body',
  sort_order INT NOT NULL DEFAULT 0,
  metadata_json JSON NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_content_media_role_order (content_id, role, sort_order),
  KEY idx_content_media_content (content_id),
  KEY idx_content_media_media (media_id),
  KEY idx_content_media_tenant_role (tenant_id, role)
);

ALTER TABLE media
  ADD COLUMN duration_ms BIGINT NULL AFTER height,
  ADD COLUMN metadata_json JSON NULL AFTER duration_ms,
  ADD INDEX idx_media_tenant_mime (tenant_id, mime_type);

UPDATE creator_plans
SET name = '普通',
    description = '普通创作者，拥有子域名和基础发布能力',
    features = JSON_SET(
      COALESCE(features, JSON_OBJECT()),
      '$.custom_domains', 0,
      '$.visitor_plans', 0,
      '$.custom_payment', false,
      '$.max_media_size_mb', 0
    )
WHERE slug = 'free';

INSERT INTO creator_plans
  (name, slug, description, price, currency, billing_cycle, trial_days, features, sort_order, is_default, highlight, status)
VALUES
  (
    '认证',
    'verified',
    '认证创作者，解锁域名绑定、订阅计划和内容变现能力',
    0,
    'CNY',
    'monthly',
    0,
    '{"storage_mb":5120,"custom_domains":1,"visitor_plans":-1,"custom_pages":-1,"collaborators":0,"custom_payment":true,"custom_ads":false,"custom_branding":true,"paid_themes":true,"api_access":false,"priority_build":false,"multi_language":false,"max_import_size_mb":0,"max_media_size_mb":0}',
    20,
    false,
    true,
    'active'
  )
ON DUPLICATE KEY UPDATE
  name = VALUES(name),
  description = VALUES(description),
  features = VALUES(features),
  highlight = VALUES(highlight),
  status = VALUES(status);
