-- 036_tenant_members.sql
--
-- B. Tenant collaborators: a user can join other creators' tenants as
-- admin / editor / author. See docs/reviews/11-rbac-collab-curation-design.md §B.
-- Invites support unregistered emails (D1): the invitee accepts after signing up.

CREATE TABLE IF NOT EXISTS `tenant_members` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`   BIGINT UNSIGNED NOT NULL,
    `user_id`     BIGINT          NOT NULL,  -- matches users.id (signed)
    `role`        ENUM('admin','editor','author') NOT NULL DEFAULT 'author',
    `status`      ENUM('active','suspended','revoked') NOT NULL DEFAULT 'active',
    `invited_by`  BIGINT          NOT NULL DEFAULT 0,
    `created_at`  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_tenant_user` (`tenant_id`, `user_id`),
    INDEX `idx_member_user` (`user_id`),
    INDEX `idx_member_tenant` (`tenant_id`),
    CONSTRAINT `fk_member_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE CASCADE,
    CONSTRAINT `fk_member_user`   FOREIGN KEY (`user_id`)   REFERENCES `users` (`id`)   ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `tenant_member_invites` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`   BIGINT UNSIGNED NOT NULL,
    `email`       VARCHAR(255) NOT NULL,
    `role`        ENUM('admin','editor','author') NOT NULL DEFAULT 'author',
    `token`       VARCHAR(64) NOT NULL,
    `status`      ENUM('pending','accepted','revoked','expired') NOT NULL DEFAULT 'pending',
    `expires_at`  DATETIME NOT NULL,
    `accepted_at` DATETIME NULL DEFAULT NULL,
    `accepted_by` BIGINT       NULL DEFAULT NULL,  -- matches users.id (signed)
    `invited_by`  BIGINT       NOT NULL DEFAULT 0,
    `created_at`  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_invite_token` (`token`),
    INDEX `idx_invite_tenant` (`tenant_id`),
    INDEX `idx_invite_email` (`email`),
    CONSTRAINT `fk_invite_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Collaborator management capability (site owner manages their team).
INSERT IGNORE INTO `capability_catalog`
    (`code`, `name`, `layer`, `resource`, `operation`, `scope`, `quota_key`, `description`, `status`)
VALUES
    ('menu.creator.members',       '团队/协作者菜单', 'menu',   'creator_menu', 'view',   'tenant', 'collaborators', '显示团队管理入口', 'active'),
    ('action.collaborator.read',   '查看协作者',      'action', 'collaborator', 'read',   'tenant', NULL,            '查看成员与邀请',   'active'),
    ('action.collaborator.manage', '管理协作者',      'action', 'collaborator', 'manage', 'tenant', 'collaborators', '邀请/移除/改角色', 'active');

INSERT IGNORE INTO `role_capabilities` (`role_name`, `capability_code`, `effect`) VALUES
    ('creator', 'menu.creator.members',       'allow'),
    ('creator', 'action.collaborator.read',   'allow'),
    ('creator', 'action.collaborator.manage', 'allow');
