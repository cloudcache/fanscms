-- =========================================================
-- Migration 006: Build System — 构建任务 + 通知
-- =========================================================

SET NAMES utf8mb4;

-- -----------------------------------------------------------
-- 1. build_jobs — 构建任务记录
-- -----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `build_jobs` (
    `id`              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`       BIGINT UNSIGNED NOT NULL,
    `status`          ENUM('queued','running','success','failed','cancelled','mq_failed')
                        NOT NULL DEFAULT 'queued',
    `priority`        TINYINT UNSIGNED NOT NULL DEFAULT 5
                        COMMENT '1=最高(rollback), 3=发布, 5=模板/主题, 8=全量重建',
    `reason`          VARCHAR(64)  NOT NULL
                        COMMENT 'publish|template_edit|theme_change|full_rebuild|rollback|git_push|manual_sync|scheduled_sync',
    `git_mode`        ENUM('local','remote') NOT NULL DEFAULT 'local',

    -- git 信息
    `commit_hash`     VARCHAR(40)  NULL COMMENT '要构建的 commit (local 模式)',
    `git_repo_url`    VARCHAR(512) NULL COMMENT 'clone 地址 (remote 模式)',
    `git_branch`      VARCHAR(128) NULL COMMENT '分支名 (remote 模式)',

    -- 构建参数
    `content_ids`     JSON         NULL COMMENT 'null=全量重建, [id,...]=增量',
    `full_rebuild`    TINYINT(1)   NOT NULL DEFAULT 0,

    -- Worker 信息
    `worker_id`       VARCHAR(128) NULL COMMENT 'hostname:pid',
    `started_at`      DATETIME(3)  NULL,
    `finished_at`     DATETIME(3)  NULL,
    `duration_ms`     INT UNSIGNED NULL,

    -- 构建结果
    `pages_built`     INT UNSIGNED DEFAULT 0,
    `output_commit`   VARCHAR(40)  NULL COMMENT '构建使用的实际 commit',
    `error_log`       TEXT         NULL COMMENT '错误详情',
    `error_file`      VARCHAR(255) NULL COMMENT '出错的文件路径',
    `error_line`      INT UNSIGNED NULL COMMENT '出错的行号',

    -- 重试
    `retry_count`     TINYINT UNSIGNED NOT NULL DEFAULT 0,
    `max_retry`       TINYINT UNSIGNED NOT NULL DEFAULT 3,

    `created_at`      DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at`      DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (`id`),
    INDEX `idx_bj_tenant_status` (`tenant_id`, `status`, `created_at` DESC),
    INDEX `idx_bj_tenant_success` (`tenant_id`, `status`, `finished_at` DESC),
    INDEX `idx_bj_status_created` (`status`, `created_at` ASC),
    CONSTRAINT `fk_bj_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


-- -----------------------------------------------------------
-- 2. build_notifications — 构建通知
-- -----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `build_notifications` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`   BIGINT UNSIGNED NOT NULL,
    `build_id`    BIGINT UNSIGNED NOT NULL,
    `type`        ENUM('success','failure','rollback','warning') NOT NULL,
    `title`       VARCHAR(255) NOT NULL,
    `detail`      TEXT         NULL COMMENT '含文件名、行号、错误描述',
    `is_read`     TINYINT(1)   NOT NULL DEFAULT 0,
    `created_at`  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    PRIMARY KEY (`id`),
    INDEX `idx_bn_tenant_unread` (`tenant_id`, `is_read`, `created_at` DESC),
    CONSTRAINT `fk_bn_build` FOREIGN KEY (`build_id`) REFERENCES `build_jobs` (`id`),
    CONSTRAINT `fk_bn_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


-- -----------------------------------------------------------
-- 3. content_versions 增加 commit_hash 字段
-- -----------------------------------------------------------
ALTER TABLE `content_versions`
    ADD COLUMN `commit_hash` VARCHAR(40) NULL AFTER `content_hash`;
