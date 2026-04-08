-- 012_import_tool_core.sql
-- Import tool core tables (job/artifact/mapping/checkpoint/warning)

CREATE TABLE IF NOT EXISTS import_jobs (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id       BIGINT UNSIGNED NOT NULL,
    source_type     ENUM('hugo','ghost','wordpress') NOT NULL,
    source_mode     ENUM('upload_file','remote_url','api_pull') NOT NULL DEFAULT 'upload_file',
    status          ENUM('draft','preflight_running','preflight_failed','ready','running','completed','failed','canceled','rolled_back') NOT NULL DEFAULT 'draft',
    artifact_id     BIGINT UNSIGNED NULL,
    options_json    JSON NULL,
    summary_json    JSON NULL,
    error_message   TEXT NULL,
    created_by      BIGINT UNSIGNED NOT NULL,
    started_at      TIMESTAMP NULL,
    finished_at     TIMESTAMP NULL,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    deleted_at      TIMESTAMP NULL,
    KEY idx_import_jobs_tenant_status (tenant_id, status),
    KEY idx_import_jobs_creator (created_by, created_at),
    KEY idx_import_jobs_source (source_type, status),
    CONSTRAINT fk_import_jobs_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id),
    CONSTRAINT fk_import_jobs_creator FOREIGN KEY (created_by) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS import_artifacts (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    job_id          BIGINT UNSIGNED NULL,
    storage_path    VARCHAR(512) NOT NULL,
    original_name   VARCHAR(255) NOT NULL,
    mime_type       VARCHAR(128) NULL,
    size_bytes      BIGINT UNSIGNED NOT NULL,
    sha256          CHAR(64) NOT NULL,
    detected_type   ENUM('hugo','ghost','wordpress','unknown') NOT NULL DEFAULT 'unknown',
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    KEY idx_import_artifacts_job (job_id),
    KEY idx_import_artifacts_sha256 (sha256),
    CONSTRAINT fk_import_artifacts_job FOREIGN KEY (job_id) REFERENCES import_jobs(id)
        ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS import_mappings (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    job_id          BIGINT UNSIGNED NOT NULL,
    entity_type     ENUM('post','page','category','tag','menu','media','author','redirect') NOT NULL,
    source_id       VARCHAR(255) NULL,
    source_slug     VARCHAR(255) NULL,
    source_path     VARCHAR(512) NULL,
    target_table    VARCHAR(64) NOT NULL,
    target_id       BIGINT UNSIGNED NULL,
    target_slug     VARCHAR(255) NULL,
    action          ENUM('created','updated','skipped','failed') NOT NULL,
    message         TEXT NULL,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_import_mapping (job_id, entity_type, source_id, source_slug),
    KEY idx_import_mapping_target (target_table, target_id),
    CONSTRAINT fk_import_mappings_job FOREIGN KEY (job_id) REFERENCES import_jobs(id)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS import_checkpoints (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    job_id          BIGINT UNSIGNED NOT NULL,
    stage           ENUM('preflight','taxonomy','media','content','navigation','finalize') NOT NULL,
    checkpoint_cursor VARCHAR(255) NULL,
    payload_json    JSON NULL,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    KEY idx_import_ckpt_job_stage (job_id, stage, created_at),
    CONSTRAINT fk_import_checkpoints_job FOREIGN KEY (job_id) REFERENCES import_jobs(id)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS import_warnings (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    job_id          BIGINT UNSIGNED NOT NULL,
    severity        ENUM('info','warning','error') NOT NULL,
    code            VARCHAR(64) NOT NULL,
    message         TEXT NOT NULL,
    entity_type     VARCHAR(64) NULL,
    source_ref      VARCHAR(512) NULL,
    context_json    JSON NULL,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    KEY idx_import_warnings_job (job_id, severity),
    CONSTRAINT fk_import_warnings_job FOREIGN KEY (job_id) REFERENCES import_jobs(id)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Optional RBAC capability seeds for import tool.
INSERT IGNORE INTO capability_catalog (code, name, layer, resource, operation, scope, quota_key, description, status) VALUES
('menu.creator.imports', '导入工具菜单', 'menu', 'creator_menu', 'view', 'tenant', NULL, '显示导入工具入口', 'active'),
('action.import.create', '创建导入任务', 'action', 'import', 'create', 'tenant', NULL, '创建导入任务', 'active'),
('action.import.preflight', '导入预检', 'action', 'import', 'preflight', 'tenant', NULL, '执行导入预检', 'active'),
('action.import.execute', '执行导入', 'action', 'import', 'execute', 'tenant', NULL, '执行导入任务', 'active'),
('action.import.cancel', '取消导入', 'action', 'import', 'cancel', 'tenant', NULL, '取消导入任务', 'active'),
('action.import.rollback', '回滚导入', 'action', 'import', 'rollback', 'tenant', NULL, '回滚导入任务', 'active'),
('data.import.read.tenant', '读取导入任务', 'data', 'import', 'read', 'tenant', NULL, '读取导入任务数据', 'active');

INSERT IGNORE INTO role_capabilities (role_name, capability_code, effect) VALUES
('creator', 'menu.creator.imports', 'allow'),
('creator', 'action.import.create', 'allow'),
('creator', 'action.import.preflight', 'allow'),
('creator', 'action.import.execute', 'allow'),
('creator', 'action.import.cancel', 'allow'),
('creator', 'action.import.rollback', 'allow'),
('creator', 'data.import.read.tenant', 'allow'),
('editor', 'menu.creator.imports', 'allow'),
('editor', 'data.import.read.tenant', 'allow');
