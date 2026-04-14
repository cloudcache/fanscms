-- =========================================================
-- Migration 015: Caddy Control Plane State (DEPRECATED)
--
-- 说明：
-- 本迁移原设计用于 Caddy 动态配置推送的控制面状态追踪。
-- 在 V2 架构中，cms-router 已替代 Caddy 的 per-domain 路由，
-- Caddy 仅负责 TLS termination，无需动态配置推送。
--
-- 保留表结构用于审计历史记录，但这些表不再被新代码写入。
--
-- 修复记录（2026-04-14）：
-- MySQL 9.x (ERROR 3192) 不允许在 GENERATED STORED 列的基础列上
-- 添加 FOREIGN KEY。解决方案：改用 VIRTUAL GENERATED 列，
-- 放弃 FK 约束改用 KEY 索引 + 应用层保障参照完整性。
-- =========================================================

SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS caddy_site_state (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    source_type ENUM('platform_subdomain','custom_domain') NOT NULL,
    tenant_id BIGINT UNSIGNED NULL,
    tenant_domain_id BIGINT UNSIGNED NULL,

    -- 渲染快照（由 controller 维护）
    rendered_domain VARCHAR(255) NULL,
    normalized_domain VARCHAR(255) NULL,
    root_path VARCHAR(1024) NULL,

    -- 期望/应用状态（控制面语义）
    desired_present TINYINT(1) NOT NULL DEFAULT 1,
    desired_hash CHAR(64) NULL,
    applied_hash CHAR(64) NULL,
    generation BIGINT UNSIGNED NOT NULL DEFAULT 0,
    last_applied_generation BIGINT UNSIGNED NOT NULL DEFAULT 0,
    last_apply_result ENUM('unknown','success','failed','rollback') NOT NULL DEFAULT 'unknown',
    last_error TEXT NULL,
    last_applied_at DATETIME(3) NULL,

    -- 条件唯一约束辅助列（VIRTUAL：不占磁盘空间，兼容 FK 限制）
    platform_tenant_id BIGINT UNSIGNED
        GENERATED ALWAYS AS (
            CASE WHEN source_type = 'platform_subdomain' THEN tenant_id ELSE NULL END
        ) VIRTUAL,
    custom_domain_ref BIGINT UNSIGNED
        GENERATED ALWAYS AS (
            CASE WHEN source_type = 'custom_domain' THEN tenant_domain_id ELSE NULL END
        ) VIRTUAL,

    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    -- 索引：VIRTUAL 列在 MySQL 8+ / 9.x 可创建 secondary index
    UNIQUE KEY uk_caddy_site_state_platform (platform_tenant_id),
    UNIQUE KEY uk_caddy_site_state_custom (custom_domain_ref),
    UNIQUE KEY uk_caddy_site_state_domain (normalized_domain),
    KEY idx_caddy_site_state_tenant (tenant_id),
    KEY idx_caddy_site_state_td (tenant_domain_id),
    KEY idx_caddy_site_state_desired (desired_present),
    KEY idx_caddy_site_state_apply_result (last_apply_result),

    -- 注意：不再使用 FOREIGN KEY，改用应用层保障参照完整性。
    -- 原因：MySQL 9.x ERROR 3192 禁止在 GENERATED 列基础列上建 FK。

    CONSTRAINT chk_caddy_site_state_source_ref CHECK (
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
    KEY idx_caddy_apply_log_created (created_at)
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

-- custom_domain: 初始化状态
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
