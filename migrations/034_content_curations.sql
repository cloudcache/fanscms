-- 034_content_curations.sql
--
-- Editorial curation: featured / recommended / pinned, scoped to global / category / tag,
-- for both creators (owner_type='creator', per-site) and platform admins
-- (owner_type='platform', cross-tenant). See docs/reviews/11-rbac-collab-curation-design.md §C.
--
-- scope_id / scope_key are NOT NULL (0 / '') so the unique index dedups reliably —
-- MySQL treats NULLs as distinct in unique indexes.

CREATE TABLE IF NOT EXISTS `content_curations` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `content_id`  BIGINT          NOT NULL,
    `owner_type`  VARCHAR(16)     NOT NULL COMMENT 'creator | platform',
    `tenant_id`   BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT 'creator: site; platform: 0',
    `kind`        VARCHAR(16)     NOT NULL COMMENT 'featured | recommended | pinned',
    `scope_type`  VARCHAR(16)     NOT NULL COMMENT 'global | category | tag',
    `scope_id`    INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT 'creator: local category/tag id; 0 for global',
    `scope_key`   VARCHAR(128)    NOT NULL DEFAULT '' COMMENT 'slug for the scope term; platform matches across tenants by slug',
    `sort_order`  INT             NOT NULL DEFAULT 0,
    `starts_at`   DATETIME        NULL DEFAULT NULL,
    `ends_at`     DATETIME        NULL DEFAULT NULL,
    `created_by`  BIGINT          NOT NULL DEFAULT 0,
    `created_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_curation` (`content_id`, `owner_type`, `tenant_id`, `kind`, `scope_type`, `scope_id`, `scope_key`),
    INDEX `idx_curation_lookup` (`owner_type`, `tenant_id`, `kind`, `scope_type`, `scope_id`, `sort_order`),
    INDEX `idx_curation_scope_key` (`owner_type`, `kind`, `scope_type`, `scope_key`, `sort_order`),
    INDEX `idx_curation_content` (`content_id`),
    CONSTRAINT `fk_curation_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Capability: creator-domain curation management.
INSERT IGNORE INTO `capability_catalog` (`code`, `name`, `layer`, `resource`, `operation`, `scope`, `description`) VALUES
    ('action.curation.manage', '内容运营(精华/推荐/置顶)', 'action', 'curation', 'manage', 'tenant', '创作者站内运营标记与排序');

INSERT IGNORE INTO `role_capabilities` (`role_name`, `capability_code`, `effect`) VALUES
    ('creator', 'action.curation.manage', 'allow'),
    ('editor',  'action.curation.manage', 'allow');
