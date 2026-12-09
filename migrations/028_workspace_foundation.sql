-- 028: Workspace foundation for tenant-controlled Hugo sites
--
-- Introduces:
--   1. tenant_site_workspaces
--   2. tenant_workspace_revisions
--   3. tenant_workspace_layers
--   4. workspace-aware fields on contents / import_jobs / import_artifacts / build_jobs
--
-- IMPORTANT:
--   This migration is intended for the legacy incremental migration chain
--   where workspace tables/columns do not yet exist.
--
--   Do NOT run this file on databases bootstrapped from migrations/init.sql
--   or migrations/full_dump.sql, because those baseline files already contain
--   the workspace foundation schema.
--
-- MySQL compatibility note:
--   users.id in the historical schema is BIGINT (signed), not BIGINT UNSIGNED.
--   Therefore tenant_workspace_revisions.created_by must stay BIGINT NULL so
--   fk_revision_creator can be created successfully on legacy databases.

CREATE TABLE IF NOT EXISTS `tenant_site_workspaces` (
    `id`                BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`         BIGINT UNSIGNED NOT NULL,
    `mode`              VARCHAR(32)     NOT NULL DEFAULT 'managed_theme',
    `source_type`       VARCHAR(32)     NOT NULL DEFAULT 'platform_theme',
    `active_revision_id` BIGINT UNSIGNED NULL,
    `base_theme_id`     BIGINT UNSIGNED NULL,
    `base_theme_name`   VARCHAR(128)    NULL,
    `import_artifact_id` BIGINT UNSIGNED NULL,
    `repo_url`          VARCHAR(512)    NULL,
    `repo_branch`       VARCHAR(128)    NULL,
    `workspace_status`  VARCHAR(32)     NOT NULL DEFAULT 'active',
    `capabilities_json` JSON            NULL,
    `settings_json`     JSON            NULL,
    `created_at`        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_workspace_tenant` (`tenant_id`),
    KEY `idx_workspace_mode` (`mode`),
    KEY `idx_workspace_status` (`workspace_status`),
    KEY `idx_workspace_artifact` (`import_artifact_id`),
    CONSTRAINT `fk_workspace_tenant`
        FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
        ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_workspace_artifact`
        FOREIGN KEY (`import_artifact_id`) REFERENCES `import_artifacts` (`id`)
        ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `tenant_workspace_revisions` (
    `id`                 BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `workspace_id`       BIGINT UNSIGNED NOT NULL,
    `tenant_id`          BIGINT UNSIGNED NOT NULL,
    `revision_no`        BIGINT UNSIGNED NOT NULL,
    `parent_revision_id` BIGINT UNSIGNED NULL,
    `source`             VARCHAR(32)     NOT NULL DEFAULT 'bootstrap',
    `storage_path`       VARCHAR(1024)   NOT NULL,
    `workspace_hash`     VARCHAR(128)    NULL,
    `summary_json`       JSON            NULL,
    `manifest_json`      JSON            NULL,
    `status`             VARCHAR(32)     NOT NULL DEFAULT 'draft',
    `created_by`         BIGINT          NULL,
    `created_at`         DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_workspace_revision_no` (`workspace_id`, `revision_no`),
    KEY `idx_revision_tenant_status` (`tenant_id`, `status`),
    KEY `idx_revision_parent` (`parent_revision_id`),
    CONSTRAINT `fk_revision_workspace`
        FOREIGN KEY (`workspace_id`) REFERENCES `tenant_site_workspaces` (`id`)
        ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_revision_parent`
        FOREIGN KEY (`parent_revision_id`) REFERENCES `tenant_workspace_revisions` (`id`)
        ON DELETE SET NULL ON UPDATE CASCADE,
    CONSTRAINT `fk_revision_tenant`
        FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
        ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_revision_creator`
        FOREIGN KEY (`created_by`) REFERENCES `users` (`id`)
        ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `tenant_workspace_layers` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `revision_id` BIGINT UNSIGNED NOT NULL,
    `tenant_id`   BIGINT UNSIGNED NOT NULL,
    `layer_type`  VARCHAR(32)     NOT NULL,
    `source_ref`  VARCHAR(512)    NULL,
    `mount_target` VARCHAR(255)   NOT NULL DEFAULT '/',
    `priority`    INT             NOT NULL,
    `read_only`   TINYINT(1)      NOT NULL DEFAULT 0,
    `checksum`    VARCHAR(128)    NULL,
    `meta_json`   JSON            NULL,
    `created_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    KEY `idx_layer_revision_priority` (`revision_id`, `priority`),
    KEY `idx_layer_tenant_type` (`tenant_id`, `layer_type`),
    CONSTRAINT `fk_layer_revision`
        FOREIGN KEY (`revision_id`) REFERENCES `tenant_workspace_revisions` (`id`)
        ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_layer_tenant`
        FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

ALTER TABLE `tenant_site_workspaces`
    ADD CONSTRAINT `fk_workspace_active_revision`
        FOREIGN KEY (`active_revision_id`) REFERENCES `tenant_workspace_revisions` (`id`)
        ON DELETE SET NULL ON UPDATE CASCADE;

ALTER TABLE `contents`
    ADD COLUMN `source_path` VARCHAR(1024) NULL DEFAULT NULL AFTER `meta_json`,
    ADD COLUMN `logical_path` VARCHAR(1024) NULL DEFAULT NULL AFTER `source_path`,
    ADD COLUMN `bundle_kind` VARCHAR(32) NULL DEFAULT NULL AFTER `logical_path`,
    ADD COLUMN `section_path` VARCHAR(512) NULL DEFAULT NULL AFTER `bundle_kind`,
    ADD COLUMN `source_front_matter` JSON NULL AFTER `section_path`,
    ADD COLUMN `source_format` VARCHAR(32) NULL DEFAULT NULL AFTER `source_front_matter`,
    ADD COLUMN `workspace_revision_id` BIGINT UNSIGNED NULL AFTER `source_format`,
    ADD KEY `idx_contents_revision` (`workspace_revision_id`),
    ADD KEY `idx_contents_bundle_kind` (`bundle_kind`),
    ADD KEY `idx_contents_tenant_logical` (`tenant_id`, `logical_path`(255)),
    ADD CONSTRAINT `fk_contents_workspace_revision`
        FOREIGN KEY (`workspace_revision_id`) REFERENCES `tenant_workspace_revisions` (`id`)
        ON DELETE SET NULL ON UPDATE CASCADE;

ALTER TABLE `import_jobs`
    ADD COLUMN `import_mode` VARCHAR(32) NULL DEFAULT NULL AFTER `artifact_id`,
    ADD COLUMN `target_mode` VARCHAR(32) NULL DEFAULT NULL AFTER `import_mode`,
    ADD COLUMN `workspace_revision_id` BIGINT UNSIGNED NULL AFTER `target_mode`,
    ADD COLUMN `preflight_report_json` JSON NULL AFTER `summary_json`,
    ADD KEY `idx_import_jobs_mode` (`tenant_id`, `import_mode`, `status`),
    ADD KEY `idx_import_jobs_revision` (`workspace_revision_id`),
    ADD CONSTRAINT `fk_import_jobs_workspace_revision`
        FOREIGN KEY (`workspace_revision_id`) REFERENCES `tenant_workspace_revisions` (`id`)
        ON DELETE SET NULL ON UPDATE CASCADE;

ALTER TABLE `import_artifacts`
    ADD COLUMN `artifact_role` VARCHAR(32) NULL DEFAULT NULL AFTER `detected_type`,
    ADD KEY `idx_import_artifacts_role` (`artifact_role`);

ALTER TABLE `build_jobs`
    ADD COLUMN `workspace_revision_id` BIGINT UNSIGNED NULL AFTER `git_branch`,
    ADD COLUMN `build_input_mode` VARCHAR(32) NULL DEFAULT NULL AFTER `workspace_revision_id`,
    ADD COLUMN `manifest_version` INT NULL DEFAULT NULL AFTER `build_input_mode`,
    ADD COLUMN `workspace_hash` VARCHAR(128) NULL DEFAULT NULL AFTER `manifest_version`,
    ADD COLUMN `render_summary_json` JSON NULL AFTER `diagnostics_json`,
    ADD KEY `idx_bj_workspace_revision` (`workspace_revision_id`),
    ADD KEY `idx_bj_input_mode` (`tenant_id`, `build_input_mode`, `status`),
    ADD CONSTRAINT `fk_bj_workspace_revision`
        FOREIGN KEY (`workspace_revision_id`) REFERENCES `tenant_workspace_revisions` (`id`)
        ON DELETE SET NULL ON UPDATE CASCADE;
