-- =========================================================
-- Migration 015: Caddy Control Plane State (projection only)
-- 说明：
-- 1) tenants / tenant_domains 仍是业务真相源
-- 2) 本迁移仅新增控制面状态与审计表
-- =========================================================

SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

-- 极度防御：确保被引用表的 id 类型绝对一致
ALTER TABLE tenants MODIFY id BIGINT UNSIGNED AUTO_INCREMENT;
ALTER TABLE tenant_domains MODIFY id BIGINT UNSIGNED AUTO_INCREMENT;

CREATE TABLE IF NOT EXISTS caddy_site_state (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    source_type ENUM('platform_subdomain','custom_domain') NOT NULL,
    tenant_id BIGINT UNSIGNED NULL,
    tenant_domain_id BIGINT UNSIGNED NULL,

    -- 渲染快照（由 controller 维护）
    rendered_domain VARCHAR(255) NULL,
    normalized_domain VARCHAR(255) NULL,
    root_path VARCHAR(1024) NULL,

    -- 期望/应用状态（控制面语义，非业务语义）
    desired_present TINYINT(1) NOT NULL DEFAULT 1,
    desired_hash CHAR(64) NULL,
    applied_hash CHAR(64) NULL,
    generation BIGINT UNSIGNED NOT NULL DEFAULT 0,
    last_applied_generation BIGINT UNSIGNED NOT NULL DEFAULT 0,
    last_apply_result ENUM('unknown','success','failed','rollback') NOT NULL DEFAULT 'unknown',
    last_error TEXT NULL,
    last_applied_at DATETIME(3) NULL,

    -- 条件唯一约束辅助列（MySQL 无 partial unique index）
    platform_tenant_id BIGINT UNSIGNED
        GENERATED ALWAYS AS (
            CASE WHEN source_type = 'platform_subdomain' THEN tenant_id ELSE NULL END
        ) STORED,
    custom_domain_ref BIGINT UNSIGNED
        GENERATED ALWAYS AS (
            CASE WHEN source_type = 'custom_domain' THEN tenant_domain_id ELSE NULL END
        ) STORED,

    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    UNIQUE KEY uk_caddy_site_state_platform (platform_tenant_id),
    UNIQUE KEY uk_caddy_site_state_custom (custom_domain_ref),
    UNIQUE KEY uk_caddy_site_state_domain (normalized_domain),
    KEY idx_caddy_site_state_desired (desired_present),
    KEY idx_caddy_site_state_apply_result (last_apply_result),

    CONSTRAINT fk_css_tenant
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CONSTRAINT fk_css_tenant_domain
        FOREIGN KEY (tenant_domain_id) REFERENCES tenant_domains(id) ON DELETE CASCADE,

    CONSTRAINT chk_css_source_ref CHECK (
        (source_type = 'platform_subdomain' AND tenant_id IS NOT NULL AND tenant_domain_id IS NULL) OR
        (source_type = 'custom_domain' AND tenant_id IS NOT NULL AND tenant_domain_id IS NOT NULL)
    )
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


CREATE TABLE IF NOT EXISTS caddy_apply_log (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    caddy_site_state_id BIGINT UNSIGNED NULL,
    action ENUM('create','update','delete','reconcile','startup') NOT NULL,
    result ENUM('success','failed','rollback') NOT NULL,
    caddy_validate_ok TINYINT(1) NOT NULL DEFAULT 0,
    caddy_reload_ok TINYINT(1) NOT NULL DEFAULT 0,
    detail_json JSON NULL,
    error_message TEXT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    KEY idx_caddy_apply_log_site (caddy_site_state_id),
    KEY idx_caddy_apply_log_created (created_at),
    CONSTRAINT fk_caddy_apply_log_site
        FOREIGN KEY (caddy_site_state_id) REFERENCES caddy_site_state(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 初始化投影（仅写控制面状态，不改变业务状态）

-- platform_subdomain: 仅为 active tenant 初始化一条状态记录
INSERT INTO caddy_site_state (
    source_type, tenant_id, tenant_domain_id,
    rendered_domain, normalized_domain, root_path,
    desired_present, generation, last_apply_result
)
SELECT
    'platform_subdomain',
    t.id,
    NULL,
    NULL,
    NULL,
    NULL,
    1,
    1,
    'unknown'
FROM tenants t
WHERE t.deleted_at IS NULL
  AND t.status = 'active'
  AND COALESCE(NULLIF(t.platform_subdomain, ''), t.slug) <> ''
ON DUPLICATE KEY UPDATE
    desired_present = VALUES(desired_present),
    generation = GREATEST(generation, VALUES(generation)),
    updated_at = CURRENT_TIMESTAMP(3);

-- custom_domain: 初始化状态；是否期望发布由业务条件决定
INSERT INTO caddy_site_state (
    source_type, tenant_id, tenant_domain_id,
    rendered_domain, normalized_domain, root_path,
    desired_present, generation, last_apply_result
)
SELECT
    'custom_domain',
    td.tenant_id,
    td.id,
    td.domain,
    LOWER(TRIM(BOTH '.' FROM td.domain)),
    NULL,
    CASE
        WHEN td.ssl_status = 'active'
         AND td.verified_at IS NOT NULL
         AND t.deleted_at IS NULL
         AND t.status = 'active'
        THEN 1 ELSE 0
    END AS desired_present,
    1,
    'unknown'
FROM tenant_domains td
JOIN tenants t ON t.id = td.tenant_id
ON DUPLICATE KEY UPDATE
    rendered_domain = VALUES(rendered_domain),
    normalized_domain = VALUES(normalized_domain),
    desired_present = VALUES(desired_present),
    generation = GREATEST(generation, VALUES(generation)),
    updated_at = CURRENT_TIMESTAMP(3);

SET FOREIGN_KEY_CHECKS = 1;
