# 创作者系统设计文档

> 版本: 1.0
> 日期: 2026-03-22
> 状态: 设计阶段

---

## 目录

1. [问题陈述与现状分析](#1-问题陈述与现状分析)
2. [创作者角色体系](#2-创作者角色体系)
3. [数据库改造](#3-数据库改造)
4. [权限模型改造](#4-权限模型改造)
5. [API 改造](#5-api-改造)
6. [前端改造](#6-前端改造)
7. [自动晋升引擎](#7-自动晋升引擎)
8. [实施计划](#8-实施计划)

---

## 1. 问题陈述与现状分析

### 1.1 现存问题

当前系统中，所有内容管理操作（创建/编辑/发布）都要求 `editor` 或 `admin` 角色。这导致普通用户（即使已通过审核）无法自主创作内容。具体表现为：

**路由层面（`content/handler.go` → `RegisterRoutes`）：**

```go
// 当前实现：所有管理端内容路由都在 /admin 下
adminContents.GET("", middleware.RequireRole("editor"), h.ListContents)
adminContents.POST("", middleware.RequireRole("author"), h.CreateContent)
adminContents.PUT("/:id/status", middleware.RequireRole("editor"), h.UpdateContentStatus)
adminContents.DELETE("/:id", middleware.RequireRole("admin"), h.DeleteContent)
```

**中间件层面（`pkg/middleware/rbac.go`）：**

```go
// 当前角色权重 — 注意 "author" 已存在但未被充分利用
var roleWeight = map[string]int{
    "guest":       0,
    "member":      1,
    "author":      2,
    "editor":      3,
    "admin":       4,
    "super_admin": 5,
}
```

**前端层面（`admin/layout.tsx`）：**

```typescript
// 只允许 admin/editor/super_admin 进入管理后台
const ALLOWED_ROLES = ['admin', 'editor', 'super_admin'];
```

**Auth 层面（`auth/service.go` → `getUserRole`）：**

```go
// 角色优先级中缺少 creator 角色
priority := map[string]int{
    "admin":  3,
    "editor": 2,
    "member": 1,
}
```

### 1.2 核心问题

1. 没有独立的"创作者"角色定义（虽然 DB 种子数据有 `author` 但语义不清晰）
2. 没有创作者申请/晋升机制
3. 没有资源所有权隔离 —— 创作者无法只管理自己的内容
4. 没有创作者专属的前端入口
5. `subscription_products` 表缺少 `creator_id` 字段 —— 创作者无法管理自己的订阅计划

---

## 2. 创作者角色体系

### 2.1 角色重新定义

将现有的 `author` 角色语义调整为 `creator`（创作者），并明确各角色的权限边界：

| 角色 | 权限范围 | 说明 |
|------|----------|------|
| `member` | 阅读、评论、订阅、关注 | 注册用户默认角色 |
| `creator` | member + 创建/编辑/发布**自己的**内容、管理自己的订阅计划、查看自己的数据分析 | 经审核的创作者 |
| `editor` | creator + 审核/编辑**所有**内容、查看所有分析数据 | 内容编辑 |
| `admin` | editor + 用户管理、站点配置、主题管理、订阅产品管理 | 站点管理员 |
| `super_admin` | admin + 角色分配、系统配置、审计日志 | 超级管理员 |

**角色权重更新：**

```go
var roleWeight = map[string]int{
    "guest":       0,
    "member":      1,
    "creator":     2,  // 原 "author" 更名为 "creator"
    "editor":      3,
    "admin":       4,
    "super_admin": 5,
}
```

> **迁移注意：** 数据库 `roles` 表中的 `author` 记录需更新 `name` 为 `creator`，同时更新 `display_name` 和 `description`。所有引用 `"author"` 的代码需同步修改为 `"creator"`。

### 2.2 创作者认证/晋升机制

#### 手动路径

**路径 A：用户主动申请**
1. 用户在 `/become-creator` 页面填写申请表（申请理由 + 作品链接）
2. 系统创建 `creator_applications` 记录（status=pending）
3. 管理员在 `/admin/creator-applications` 审批
4. 审批通过 → 自动为用户添加 `creator` 角色 + 设置 `is_creator=true`

**路径 B：管理员直接标记**
- 管理员在用户管理页面直接为用户添加 `creator` 角色

**路径 C：邀请码/邀请链接**
1. 管理员或已有创作者生成邀请码
2. 用户使用邀请码 → 直接获得 `creator` 角色
3. 邀请码支持使用次数限制和过期时间

#### 自动晋升（可配置规则）

管理员可在站点配置中设定自动晋升条件：

```yaml
creator_promotion:
  enabled: true
  mode: "all"               # "any" = 满足任一条件, "all" = 满足所有条件
  min_followers: 10          # 最少粉丝数
  min_likes_received: 50     # 最少获赞总数
  min_posts: 5               # 以 member 身份发的 draft 数量
  min_account_age_days: 30   # 最短注册天数
  auto_approve: false        # true=自动晋升, false=满足条件后仍需审批
```

对应 `site_configs` 表中的配置项：

| config_key | value_type | 默认值 | 说明 |
|-----------|-----------|--------|------|
| `creator_promotion_enabled` | bool | false | 是否启用自动晋升 |
| `creator_promotion_mode` | string | "all" | "any" 或 "all" |
| `creator_promotion_min_followers` | int | 10 | 最少粉丝数 |
| `creator_promotion_min_likes_received` | int | 50 | 最少获赞总数 |
| `creator_promotion_min_posts` | int | 5 | 最少投稿数 |
| `creator_promotion_min_account_age_days` | int | 30 | 最短注册天数 |
| `creator_promotion_auto_approve` | bool | false | 是否自动晋升 |

---

## 3. 数据库改造

### 3.1 新增表

#### creator_applications（创作者申请）

```sql
CREATE TABLE `creator_applications` (
    `id`                BIGINT UNSIGNED     NOT NULL AUTO_INCREMENT,
    `user_id`           BIGINT              NOT NULL,
    `status`            ENUM('pending','approved','rejected') NOT NULL DEFAULT 'pending',
    `application_text`  TEXT                NULL COMMENT '申请理由',
    `portfolio_urls`    JSON                NULL COMMENT '作品链接列表',
    `reviewer_id`       BIGINT              NULL DEFAULT NULL,
    `review_note`       TEXT                NULL COMMENT '审核备注',
    `reviewed_at`       DATETIME            NULL DEFAULT NULL,
    `created_at`        DATETIME            NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`        DATETIME            NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    INDEX `idx_creator_applications_status` (`status`),
    INDEX `idx_creator_applications_user` (`user_id`),
    CONSTRAINT `fk_creator_applications_user` FOREIGN KEY (`user_id`)
        REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_creator_applications_reviewer` FOREIGN KEY (`reviewer_id`)
        REFERENCES `users` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

**GORM 模型：**

```go
package creator

import "time"

type CreatorApplication struct {
    ID              uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
    UserID          uint64     `gorm:"not null;index" json:"user_id"`
    Status          string     `gorm:"type:varchar(20);default:pending" json:"status"`
    ApplicationText string    `gorm:"type:text" json:"application_text"`
    PortfolioURLs   *string    `gorm:"type:json" json:"portfolio_urls"`
    ReviewerID      *uint64    `json:"reviewer_id"`
    ReviewNote      *string    `gorm:"type:text" json:"review_note"`
    ReviewedAt      *time.Time `json:"reviewed_at,omitempty"`
    CreatedAt       time.Time  `json:"created_at"`
    UpdatedAt       time.Time  `json:"updated_at"`
}
```

#### creator_invitations（邀请码）

```sql
CREATE TABLE `creator_invitations` (
    `id`            BIGINT UNSIGNED     NOT NULL AUTO_INCREMENT,
    `code`          VARCHAR(32)         NOT NULL,
    `created_by`    BIGINT              NOT NULL COMMENT '生成者 (admin 或 creator)',
    `used_by`       BIGINT              NULL DEFAULT NULL,
    `max_uses`      INT                 NOT NULL DEFAULT 1,
    `use_count`     INT                 NOT NULL DEFAULT 0,
    `expires_at`    DATETIME            NULL DEFAULT NULL,
    `created_at`    DATETIME            NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_creator_invitations_code` (`code`),
    INDEX `idx_creator_invitations_created_by` (`created_by`),
    CONSTRAINT `fk_creator_invitations_created_by` FOREIGN KEY (`created_by`)
        REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

**GORM 模型：**

```go
type CreatorInvitation struct {
    ID        uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
    Code      string     `gorm:"type:varchar(32);uniqueIndex" json:"code"`
    CreatedBy uint64     `gorm:"not null" json:"created_by"`
    UsedBy    *uint64    `json:"used_by,omitempty"`
    MaxUses   int        `gorm:"default:1" json:"max_uses"`
    UseCount  int        `gorm:"default:0" json:"use_count"`
    ExpiresAt *time.Time `json:"expires_at,omitempty"`
    CreatedAt time.Time  `json:"created_at"`
}
```

#### follows（关注关系）

```sql
CREATE TABLE `follows` (
    `follower_id`   BIGINT  NOT NULL,
    `following_id`  BIGINT  NOT NULL,
    `created_at`    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`follower_id`, `following_id`),
    INDEX `idx_follows_following` (`following_id`),
    INDEX `idx_follows_created_at` (`created_at`),
    CONSTRAINT `fk_follows_follower` FOREIGN KEY (`follower_id`)
        REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_follows_following` FOREIGN KEY (`following_id`)
        REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

**GORM 模型：**

```go
type Follow struct {
    FollowerID  uint64    `gorm:"primaryKey" json:"follower_id"`
    FollowingID uint64    `gorm:"primaryKey" json:"following_id"`
    CreatedAt   time.Time `json:"created_at"`
}
```

#### user_stats（用户统计快照）

```sql
CREATE TABLE `user_stats` (
    `user_id`               BIGINT  NOT NULL,
    `follower_count`        INT     NOT NULL DEFAULT 0,
    `following_count`       INT     NOT NULL DEFAULT 0,
    `post_count`            INT     NOT NULL DEFAULT 0,
    `total_likes_received`  INT     NOT NULL DEFAULT 0,
    `total_views`           BIGINT  NOT NULL DEFAULT 0,
    `total_revenue`         DECIMAL(12,2) NOT NULL DEFAULT 0.00,
    `updated_at`            DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`user_id`),
    CONSTRAINT `fk_user_stats_user` FOREIGN KEY (`user_id`)
        REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

**GORM 模型：**

```go
type UserStats struct {
    UserID             uint64    `gorm:"primaryKey" json:"user_id"`
    FollowerCount      int       `gorm:"default:0" json:"follower_count"`
    FollowingCount     int       `gorm:"default:0" json:"following_count"`
    PostCount          int       `gorm:"default:0" json:"post_count"`
    TotalLikesReceived int       `gorm:"default:0" json:"total_likes_received"`
    TotalViews         int64     `gorm:"default:0" json:"total_views"`
    TotalRevenue       float64   `gorm:"type:decimal(12,2);default:0" json:"total_revenue"`
    UpdatedAt          time.Time `json:"updated_at"`
}
```

### 3.2 现有表修改

#### users 表

```sql
ALTER TABLE `users`
    ADD COLUMN `is_creator` TINYINT(1) NOT NULL DEFAULT 0 AFTER `status`,
    ADD COLUMN `creator_verified_at` DATETIME NULL DEFAULT NULL AFTER `is_creator`,
    ADD COLUMN `bio` TEXT NULL DEFAULT NULL AFTER `avatar_url`,
    ADD INDEX `idx_users_is_creator` (`is_creator`);
```

对应 GORM 模型变更（`auth/model.go` → `User` 结构体）：

```go
type User struct {
    // ... 现有字段 ...
    IsCreator         bool       `gorm:"default:false" json:"is_creator"`
    CreatorVerifiedAt *time.Time `json:"creator_verified_at,omitempty"`
    Bio               string    `gorm:"type:text" json:"bio"`
}
```

#### subscription_products 表

```sql
ALTER TABLE `subscription_products`
    ADD COLUMN `creator_id` BIGINT NULL DEFAULT NULL AFTER `id`,
    ADD INDEX `idx_subscription_products_creator_id` (`creator_id`),
    ADD CONSTRAINT `fk_subscription_products_creator` FOREIGN KEY (`creator_id`)
        REFERENCES `users` (`id`) ON DELETE SET NULL ON UPDATE CASCADE;
```

> **说明：** `creator_id IS NULL` 表示站点级订阅产品（由 admin 管理），`creator_id IS NOT NULL` 表示创作者自定义订阅计划。

#### roles 表数据更新

```sql
-- 将 author 角色更名为 creator
UPDATE `roles` SET
    `name` = 'creator',
    `display_name` = 'Creator',
    `description` = 'Can create and manage own content, subscription plans, and view analytics'
WHERE `name` = 'author';
```

### 3.3 完整迁移脚本

```sql
-- ============================================================
-- Migration 00X: Creator System
-- ============================================================

SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

-- 1. 更新角色
UPDATE `roles` SET
    `name` = 'creator',
    `display_name` = 'Creator',
    `description` = 'Can create and manage own content, subscription plans, and view analytics'
WHERE `name` = 'author';

-- 2. 用户表扩展
ALTER TABLE `users`
    ADD COLUMN `is_creator` TINYINT(1) NOT NULL DEFAULT 0 AFTER `status`,
    ADD COLUMN `creator_verified_at` DATETIME NULL DEFAULT NULL AFTER `is_creator`,
    ADD COLUMN `bio` TEXT NULL DEFAULT NULL AFTER `avatar_url`,
    ADD INDEX `idx_users_is_creator` (`is_creator`);

-- 3. 订阅产品表扩展
ALTER TABLE `subscription_products`
    ADD COLUMN `creator_id` BIGINT NULL DEFAULT NULL AFTER `id`,
    ADD INDEX `idx_subscription_products_creator_id` (`creator_id`),
    ADD CONSTRAINT `fk_subscription_products_creator` FOREIGN KEY (`creator_id`)
        REFERENCES `users` (`id`) ON DELETE SET NULL ON UPDATE CASCADE;

-- 4. 创建 creator_applications 表
CREATE TABLE `creator_applications` (
    `id`                BIGINT UNSIGNED     NOT NULL AUTO_INCREMENT,
    `user_id`           BIGINT              NOT NULL,
    `status`            ENUM('pending','approved','rejected') NOT NULL DEFAULT 'pending',
    `application_text`  TEXT                NULL,
    `portfolio_urls`    JSON                NULL,
    `reviewer_id`       BIGINT              NULL DEFAULT NULL,
    `review_note`       TEXT                NULL,
    `reviewed_at`       DATETIME            NULL DEFAULT NULL,
    `created_at`        DATETIME            NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`        DATETIME            NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    INDEX `idx_creator_applications_status` (`status`),
    INDEX `idx_creator_applications_user` (`user_id`),
    CONSTRAINT `fk_creator_applications_user` FOREIGN KEY (`user_id`)
        REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_creator_applications_reviewer` FOREIGN KEY (`reviewer_id`)
        REFERENCES `users` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 5. 创建 creator_invitations 表
CREATE TABLE `creator_invitations` (
    `id`            BIGINT UNSIGNED     NOT NULL AUTO_INCREMENT,
    `code`          VARCHAR(32)         NOT NULL,
    `created_by`    BIGINT              NOT NULL,
    `used_by`       BIGINT              NULL DEFAULT NULL,
    `max_uses`      INT                 NOT NULL DEFAULT 1,
    `use_count`     INT                 NOT NULL DEFAULT 0,
    `expires_at`    DATETIME            NULL DEFAULT NULL,
    `created_at`    DATETIME            NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_creator_invitations_code` (`code`),
    INDEX `idx_creator_invitations_created_by` (`created_by`),
    CONSTRAINT `fk_creator_invitations_created_by` FOREIGN KEY (`created_by`)
        REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 6. 创建 follows 表
CREATE TABLE `follows` (
    `follower_id`   BIGINT  NOT NULL,
    `following_id`  BIGINT  NOT NULL,
    `created_at`    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`follower_id`, `following_id`),
    INDEX `idx_follows_following` (`following_id`),
    INDEX `idx_follows_created_at` (`created_at`),
    CONSTRAINT `fk_follows_follower` FOREIGN KEY (`follower_id`)
        REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_follows_following` FOREIGN KEY (`following_id`)
        REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 7. 创建 user_stats 表
CREATE TABLE `user_stats` (
    `user_id`               BIGINT  NOT NULL,
    `follower_count`        INT     NOT NULL DEFAULT 0,
    `following_count`       INT     NOT NULL DEFAULT 0,
    `post_count`            INT     NOT NULL DEFAULT 0,
    `total_likes_received`  INT     NOT NULL DEFAULT 0,
    `total_views`           BIGINT  NOT NULL DEFAULT 0,
    `total_revenue`         DECIMAL(12,2) NOT NULL DEFAULT 0.00,
    `updated_at`            DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`user_id`),
    CONSTRAINT `fk_user_stats_user` FOREIGN KEY (`user_id`)
        REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 8. 插入自动晋升配置项
INSERT INTO `site_configs` (`config_key`, `config_value`, `value_type`, `description`) VALUES
    ('creator_promotion_enabled', 'false', 'bool', '是否启用创作者自动晋升'),
    ('creator_promotion_mode', 'all', 'string', '条件模式: any=满足任一, all=满足所有'),
    ('creator_promotion_min_followers', '10', 'int', '最少粉丝数'),
    ('creator_promotion_min_likes_received', '50', 'int', '最少获赞总数'),
    ('creator_promotion_min_posts', '5', 'int', '最少投稿数'),
    ('creator_promotion_min_account_age_days', '30', 'int', '最短注册天数'),
    ('creator_promotion_auto_approve', 'false', 'bool', '满足条件时是否自动晋升(否则需审批)');

SET FOREIGN_KEY_CHECKS = 1;
```

---

## 4. 权限模型改造

### 4.1 内容操作权限矩阵

| 操作 | member | creator | editor | admin |
|------|--------|---------|--------|-------|
| 创建内容 | - | 自己的 | 所有 | 所有 |
| 编辑内容 | - | 自己的 | 所有 | 所有 |
| 删除内容 | - | 自己的 | 所有 | 所有 |
| 发布/撤回内容 | - | 自己的 | 所有 | 所有 |
| 查看草稿 | - | 自己的 | 所有 | 所有 |
| 设置内容定价 | - | 自己的 | - | 所有 |
| 管理订阅计划 | - | 自己的 | - | 所有 |
| 查看数据分析 | - | 自己的 | 所有 | 所有 |
| 审核内容 | - | - | 所有 | 所有 |
| 管理用户 | - | - | - | 所有 |

### 4.2 中间件改造方案

#### 4.2.1 更新角色权重（`pkg/middleware/rbac.go`）

```go
package middleware

import (
    "cms/pkg/response"
    "github.com/gin-gonic/gin"
)

// 更新后的角色权重
var roleWeight = map[string]int{
    "guest":       0,
    "member":      1,
    "creator":     2,  // 原 author → creator
    "editor":      3,
    "admin":       4,
    "super_admin": 5,
}

// RequireRole 保持不变
func RequireRole(minRole string) gin.HandlerFunc {
    minWeight := roleWeight[minRole]
    return func(c *gin.Context) {
        role := GetRole(c)
        weight, ok := roleWeight[role]
        if !ok || weight < minWeight {
            response.Forbidden(c, "权限不足")
            c.Abort()
            return
        }
        c.Next()
    }
}

// HasMinRole 保持不变
func HasMinRole(role string, minRole string) bool {
    return roleWeight[role] >= roleWeight[minRole]
}
```

#### 4.2.2 新增中间件（`pkg/middleware/ownership.go`）

```go
package middleware

import (
    "cms/pkg/response"
    "github.com/gin-gonic/gin"
)

// RequireCreator 要求至少 creator 角色
// 允许 creator, editor, admin, super_admin 通过
func RequireCreator() gin.HandlerFunc {
    return RequireRole("creator")
}

// RequireOwnerOrEditor 检查资源所有权或编辑者权限
// getAuthorID 函数从请求上下文中提取资源的 author_id
// creator 只能操作自己的资源，editor+ 可操作所有资源
func RequireOwnerOrEditor(getAuthorID func(c *gin.Context) (uint64, error)) gin.HandlerFunc {
    return func(c *gin.Context) {
        userID, ok := GetUserID(c)
        if !ok {
            response.Unauthorized(c, "未认证")
            c.Abort()
            return
        }

        role := GetRole(c)

        // editor 及以上直接放行
        if HasMinRole(role, "editor") {
            c.Next()
            return
        }

        // creator 检查所有权
        if !HasMinRole(role, "creator") {
            response.Forbidden(c, "权限不足: 需要创作者角色")
            c.Abort()
            return
        }

        authorID, err := getAuthorID(c)
        if err != nil {
            response.NotFound(c, "资源不存在")
            c.Abort()
            return
        }

        if authorID != userID {
            response.Forbidden(c, "权限不足: 只能操作自己的内容")
            c.Abort()
            return
        }

        c.Next()
    }
}

// RequireOwnerOrAdmin 检查资源所有权或管理员权限
// 用于定价、订阅计划等敏感操作：creator 可管理自己的，admin+ 可管理所有
func RequireOwnerOrAdmin(getOwnerID func(c *gin.Context) (uint64, error)) gin.HandlerFunc {
    return func(c *gin.Context) {
        userID, ok := GetUserID(c)
        if !ok {
            response.Unauthorized(c, "未认证")
            c.Abort()
            return
        }

        role := GetRole(c)

        // admin 及以上直接放行
        if HasMinRole(role, "admin") {
            c.Next()
            return
        }

        // creator 检查所有权
        if !HasMinRole(role, "creator") {
            response.Forbidden(c, "权限不足")
            c.Abort()
            return
        }

        ownerID, err := getOwnerID(c)
        if err != nil {
            response.NotFound(c, "资源不存在")
            c.Abort()
            return
        }

        if ownerID != userID {
            response.Forbidden(c, "权限不足: 只能管理自己的资源")
            c.Abort()
            return
        }

        c.Next()
    }
}
```

#### 4.2.3 更新 auth service 角色优先级（`auth/service.go`）

```go
func (s *AuthService) getUserRole(ctx context.Context, userID uint64) string {
    var roles []Role
    err := s.db.WithContext(ctx).
        Joins("JOIN user_roles ON user_roles.role_id = roles.id").
        Where("user_roles.user_id = ?", userID).
        Find(&roles).Error
    if err != nil || len(roles) == 0 {
        return "member"
    }

    // 更新后的优先级
    priority := map[string]int{
        "super_admin": 5,
        "admin":       4,
        "editor":      3,
        "creator":     2,  // 新增
        "member":      1,
    }

    best := roles[0].Name
    bestPri := priority[best]
    for _, r := range roles[1:] {
        if p, ok := priority[r.Name]; ok && p > bestPri {
            best = r.Name
            bestPri = p
        }
    }

    return best
}
```

### 4.3 内容 handler 所有权检查改造

现有 `content/handler.go` 中已有部分所有权检查逻辑（如 `GetContent`、`UpdateContent`），但不够系统化。改造方案：

```go
// getContentAuthorID 从路由参数获取内容的 author_id
// 用于 RequireOwnerOrEditor 中间件
func (h *ContentHandler) getContentAuthorID(c *gin.Context) (uint64, error) {
    uuid := c.Param("id")
    content, err := h.svc.GetByUUID(uuid)
    if err != nil {
        return 0, err
    }
    // 将 content 存入上下文供后续 handler 使用，避免重复查询
    c.Set("content", content)
    return content.AuthorID, nil
}
```

---

## 5. API 改造

### 5.1 新增 API

#### 5.1.1 创作者认证相关

```
POST   /api/v1/creator/apply                  -- 申请成为创作者 (member+)
GET    /api/v1/creator/apply/status            -- 查看申请状态 (member+)
POST   /api/v1/creator/invite/redeem           -- 使用邀请码 (member+)
```

#### 5.1.2 创作者内容管理

```
GET    /api/v1/creator/contents                -- 我的内容列表
POST   /api/v1/creator/contents                -- 创建内容
GET    /api/v1/creator/contents/:id            -- 获取我的内容详情
PUT    /api/v1/creator/contents/:id            -- 编辑我的内容
PUT    /api/v1/creator/contents/:id/status     -- 发布/撤回我的内容
DELETE /api/v1/creator/contents/:id            -- 删除我的内容
GET    /api/v1/creator/contents/:id/versions   -- 我的内容版本历史
POST   /api/v1/creator/contents/:id/rollback   -- 版本回滚
GET    /api/v1/creator/contents/:id/markdown   -- 获取 Markdown 内容
PUT    /api/v1/creator/contents/:id/markdown   -- 保存 Markdown 内容
POST   /api/v1/creator/contents/:id/markdown/upload-image  -- Markdown 图片上传
```

#### 5.1.3 创作者数据分析

```
GET    /api/v1/creator/stats                   -- 我的数据概览
GET    /api/v1/creator/analytics               -- 详细分析（按时间范围、内容）
GET    /api/v1/creator/analytics/contents       -- 各内容表现
GET    /api/v1/creator/analytics/revenue        -- 收入分析
```

#### 5.1.4 创作者订阅计划

```
GET    /api/v1/creator/plans                   -- 我的订阅计划列表
POST   /api/v1/creator/plans                   -- 创建订阅计划
PUT    /api/v1/creator/plans/:id               -- 编辑订阅计划
DELETE /api/v1/creator/plans/:id               -- 删除订阅计划
```

#### 5.1.5 关注系统

```
POST   /api/v1/users/:id/follow               -- 关注用户 (member+)
DELETE /api/v1/users/:id/follow               -- 取消关注 (member+)
GET    /api/v1/users/:id/followers             -- 粉丝列表 (public)
GET    /api/v1/users/:id/following             -- 关注列表 (public)
```

#### 5.1.6 管理端新增

```
GET    /api/v1/admin/creator-applications      -- 创作者申请列表 (admin+)
PUT    /api/v1/admin/creator-applications/:id  -- 审批申请 (admin+)
POST   /api/v1/admin/creator-invitations       -- 生成邀请码 (admin+)
GET    /api/v1/admin/creator-invitations       -- 邀请码列表 (admin+)
DELETE /api/v1/admin/creator-invitations/:id   -- 删除邀请码 (admin+)
```

#### 5.1.7 创作者公开主页

```
GET    /api/v1/creators/:username              -- 创作者公开信息 (public)
GET    /api/v1/creators/:username/contents     -- 创作者已发布内容 (public)
```

### 5.2 现有 API 改造

- `/api/v1/admin/contents` 路由保留给 `editor`/`admin`，可操作所有内容
- `/api/v1/creator/contents` 自动过滤 `author_id = current_user_id`
- `RequireRole("author")` 全部替换为 `RequireRole("creator")`

### 5.3 路由注册实现

#### 5.3.1 创作者路由组（`internal/creator/handler.go`）

```go
package creator

import (
    "cms/pkg/middleware"
    "github.com/gin-gonic/gin"
)

type CreatorHandler struct {
    contentSvc     *CreatorContentService
    applicationSvc *ApplicationService
    statsSvc       *StatsService
    planSvc        *PlanService
}

func NewCreatorHandler(/* dependencies */) *CreatorHandler {
    return &CreatorHandler{/* ... */}
}

// RegisterRoutes 注册创作者相关路由
func (h *CreatorHandler) RegisterRoutes(api *gin.RouterGroup) {
    // 创作者认证 — member+ 即可访问
    apply := api.Group("/creator")
    apply.Use(middleware.RequireRole("member"))
    {
        apply.POST("/apply", h.Apply)
        apply.GET("/apply/status", h.GetApplicationStatus)
        apply.POST("/invite/redeem", h.RedeemInvitation)
    }

    // 创作者内容管理 — creator+ 角色
    creatorGroup := api.Group("/creator")
    creatorGroup.Use(middleware.RequireCreator())
    {
        // 内容 CRUD
        creatorGroup.GET("/contents", h.ListMyContents)
        creatorGroup.POST("/contents", h.CreateContent)
        creatorGroup.GET("/contents/:id", h.GetMyContent)
        creatorGroup.PUT("/contents/:id", h.UpdateMyContent)
        creatorGroup.PUT("/contents/:id/status", h.UpdateMyContentStatus)
        creatorGroup.DELETE("/contents/:id", h.DeleteMyContent)

        // 版本管理
        creatorGroup.GET("/contents/:id/versions", h.ListMyContentVersions)
        creatorGroup.POST("/contents/:id/rollback", h.RollbackMyContent)

        // Markdown 编辑
        creatorGroup.GET("/contents/:id/markdown", h.GetMarkdown)
        creatorGroup.PUT("/contents/:id/markdown", h.SaveMarkdown)
        creatorGroup.POST("/contents/:id/markdown/upload-image", h.UploadMarkdownImage)

        // 数据分析
        creatorGroup.GET("/stats", h.GetStats)
        creatorGroup.GET("/analytics", h.GetAnalytics)
        creatorGroup.GET("/analytics/contents", h.GetContentAnalytics)
        creatorGroup.GET("/analytics/revenue", h.GetRevenueAnalytics)

        // 订阅计划
        creatorGroup.GET("/plans", h.ListMyPlans)
        creatorGroup.POST("/plans", h.CreatePlan)
        creatorGroup.PUT("/plans/:id", h.UpdatePlan)
        creatorGroup.DELETE("/plans/:id", h.DeletePlan)
    }
}
```

#### 5.3.2 关键 handler 实现示例

**ListMyContents** — 自动过滤当前用户的内容：

```go
func (h *CreatorHandler) ListMyContents(c *gin.Context) {
    userID, ok := middleware.GetUserID(c)
    if !ok {
        response.Unauthorized(c, "未认证")
        return
    }

    var params ContentListParams
    if err := c.ShouldBindQuery(&params); err != nil {
        response.BadRequest(c, "无效的查询参数")
        return
    }

    // 强制过滤 author_id = 当前用户
    params.AuthorID = userID

    contents, total, err := h.contentSvc.List(params)
    if err != nil {
        response.InternalError(c, "获取内容列表失败")
        return
    }

    response.SuccessWithMeta(c, contents, &response.Meta{
        Page:    params.Page,
        PerPage: params.PerPage,
        Total:   total,
    })
}
```

**UpdateMyContent** — 所有权校验：

```go
func (h *CreatorHandler) UpdateMyContent(c *gin.Context) {
    userID, _ := middleware.GetUserID(c)
    uuid := c.Param("id")

    content, err := h.contentSvc.GetByUUID(uuid)
    if err != nil {
        response.NotFound(c, "内容不存在")
        return
    }

    // 强制所有权校验
    if content.AuthorID != userID {
        response.Forbidden(c, "只能编辑自己的内容")
        return
    }

    var req UpdateContentRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        response.BadRequest(c, "请求参数无效: "+err.Error())
        return
    }

    if err := h.contentSvc.Update(content, req, userID); err != nil {
        response.InternalError(c, "更新内容失败: "+err.Error())
        return
    }

    response.Success(c, content)
}
```

**Apply** — 申请成为创作者：

```go
func (h *CreatorHandler) Apply(c *gin.Context) {
    userID, _ := middleware.GetUserID(c)
    role := middleware.GetRole(c)

    // 已经是 creator 或以上，无需申请
    if middleware.HasMinRole(role, "creator") {
        response.BadRequest(c, "您已经是创作者")
        return
    }

    var req ApplyRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        response.BadRequest(c, "请求参数无效")
        return
    }

    application, err := h.applicationSvc.CreateApplication(c.Request.Context(), userID, req)
    if err != nil {
        if err.Error() == "已有待审核的申请" {
            response.BadRequest(c, err.Error())
            return
        }
        response.InternalError(c, "提交申请失败")
        return
    }

    response.Success(c, application)
}
```

**RedeemInvitation** — 使用邀请码：

```go
func (h *CreatorHandler) RedeemInvitation(c *gin.Context) {
    userID, _ := middleware.GetUserID(c)
    role := middleware.GetRole(c)

    if middleware.HasMinRole(role, "creator") {
        response.BadRequest(c, "您已经是创作者")
        return
    }

    var req struct {
        Code string `json:"code" binding:"required"`
    }
    if err := c.ShouldBindJSON(&req); err != nil {
        response.BadRequest(c, "请提供邀请码")
        return
    }

    err := h.applicationSvc.RedeemInvitation(c.Request.Context(), userID, req.Code)
    if err != nil {
        response.BadRequest(c, err.Error())
        return
    }

    response.Success(c, gin.H{"message": "已成功成为创作者"})
}
```

### 5.4 关注系统 handler

```go
package follow

import (
    "cms/pkg/middleware"
    "cms/pkg/response"
    "github.com/gin-gonic/gin"
)

type FollowHandler struct {
    svc *FollowService
}

func (h *FollowHandler) RegisterRoutes(api *gin.RouterGroup, public *gin.RouterGroup) {
    // 需要登录
    users := api.Group("/users")
    users.Use(middleware.RequireRole("member"))
    {
        users.POST("/:id/follow", h.Follow)
        users.DELETE("/:id/follow", h.Unfollow)
    }

    // 公开接口
    pub := public.Group("/users")
    {
        pub.GET("/:id/followers", h.ListFollowers)
        pub.GET("/:id/following", h.ListFollowing)
    }
}

func (h *FollowHandler) Follow(c *gin.Context) {
    followerID, _ := middleware.GetUserID(c)
    followingUUID := c.Param("id")

    if err := h.svc.Follow(c.Request.Context(), followerID, followingUUID); err != nil {
        if err.Error() == "不能关注自己" {
            response.BadRequest(c, err.Error())
            return
        }
        response.InternalError(c, "关注失败")
        return
    }

    response.Success(c, gin.H{"message": "关注成功"})
}

func (h *FollowHandler) Unfollow(c *gin.Context) {
    followerID, _ := middleware.GetUserID(c)
    followingUUID := c.Param("id")

    if err := h.svc.Unfollow(c.Request.Context(), followerID, followingUUID); err != nil {
        response.InternalError(c, "取消关注失败")
        return
    }

    response.Success(c, gin.H{"message": "已取消关注"})
}
```

### 5.5 管理端审批 handler

```go
// AdminReviewApplication handles PUT /admin/creator-applications/:id
func (h *AdminCreatorHandler) ReviewApplication(c *gin.Context) {
    reviewerID, _ := middleware.GetUserID(c)
    appID := parseUint(c.Param("id"))

    var req struct {
        Action     string `json:"action" binding:"required,oneof=approve reject"`
        ReviewNote string `json:"review_note"`
    }
    if err := c.ShouldBindJSON(&req); err != nil {
        response.BadRequest(c, "请求参数无效")
        return
    }

    err := h.svc.ReviewApplication(c.Request.Context(), appID, reviewerID, req.Action, req.ReviewNote)
    if err != nil {
        response.InternalError(c, "审核操作失败: "+err.Error())
        return
    }

    response.Success(c, gin.H{"message": "审核完成"})
}
```

---

## 6. 前端改造

### 6.1 新增页面

| 路由 | 角色要求 | 功能 |
|------|---------|------|
| `/creator` | creator+ | 创作者 Dashboard（数据概览） |
| `/creator/contents` | creator+ | 我的内容列表 |
| `/creator/contents/new` | creator+ | 新建内容 |
| `/creator/contents/[id]/edit` | creator+ | 编辑内容 + Markdown 编辑器 |
| `/creator/stats` | creator+ | 数据分析 |
| `/creator/plans` | creator+ | 订阅计划管理 |
| `/creator/settings` | creator+ | 创作者设置（简介、头像等） |
| `/become-creator` | member | 申请成为创作者 / 使用邀请码 |
| `/admin/creator-applications` | admin+ | 创作者申请审批 |
| `/admin/creator-invitations` | admin+ | 邀请码管理 |
| `/@[username]` | public | 创作者公开主页 |

### 6.2 创作者 Layout（`frontend/src/app/creator/layout.tsx`）

```tsx
'use client';

import { useEffect } from 'react';
import { useRouter, usePathname } from 'next/navigation';
import Link from 'next/link';
import { useAuth } from '@/lib/auth-context';
import {
  LayoutDashboard,
  FileText,
  BarChart3,
  CreditCard,
  Settings,
} from 'lucide-react';

const CREATOR_ALLOWED_ROLES = ['creator', 'editor', 'admin', 'super_admin'];

const CREATOR_NAV_ITEMS = [
  { href: '/creator', label: '数据概览', icon: LayoutDashboard },
  { href: '/creator/contents', label: '我的内容', icon: FileText },
  { href: '/creator/stats', label: '数据分析', icon: BarChart3 },
  { href: '/creator/plans', label: '订阅计划', icon: CreditCard },
  { href: '/creator/settings', label: '创作者设置', icon: Settings },
];

export default function CreatorLayout({ children }: { children: React.ReactNode }) {
  const { user, isLoading, isLoggedIn } = useAuth();
  const router = useRouter();
  const pathname = usePathname();

  useEffect(() => {
    if (!isLoading && !isLoggedIn) {
      router.replace('/login');
    }
  }, [isLoading, isLoggedIn, router]);

  useEffect(() => {
    if (!isLoading && user && !user.roles?.some((r: string) => CREATOR_ALLOWED_ROLES.includes(r))) {
      router.replace('/become-creator');
    }
  }, [isLoading, user, router]);

  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <div className="w-8 h-8 border-2 border-primary border-t-transparent rounded-full animate-spin" />
      </div>
    );
  }

  if (!isLoggedIn || !user?.roles?.some((r: string) => CREATOR_ALLOWED_ROLES.includes(r))) {
    return null;
  }

  // Layout 结构与 admin layout 类似，但导航项不同
  // ... 侧边栏 + 顶栏 + 内容区
}
```

### 6.3 Header 改造

在站点主 Header 组件中，根据用户角色显示不同的操作按钮：

```tsx
// 在 Header 组件的用户菜单区域
function HeaderUserActions() {
  const { user } = useAuth();

  const isCreator = user?.roles?.some((r: string) =>
    ['creator', 'editor', 'admin', 'super_admin'].includes(r)
  );
  const isAdmin = user?.roles?.some((r: string) =>
    ['editor', 'admin', 'super_admin'].includes(r)
  );

  return (
    <div className="flex items-center gap-3">
      {isCreator ? (
        <Link href="/creator/contents/new" className="btn-primary">
          写文章
        </Link>
      ) : (
        <Link href="/become-creator" className="btn-outline">
          成为创作者
        </Link>
      )}

      {isCreator && (
        <Link href="/creator" className="text-sm text-text-secondary hover:text-text">
          创作者中心
        </Link>
      )}

      {isAdmin && (
        <Link href="/admin" className="text-sm text-text-secondary hover:text-text">
          管理后台
        </Link>
      )}
    </div>
  );
}
```

### 6.4 Admin Layout 改造

在 `admin/layout.tsx` 中新增创作者管理相关导航项：

```typescript
// 在 NAV_ITEMS 中添加
{ href: '/admin/creator-applications', label: '创作者审批', icon: UserCheck },
{ href: '/admin/creator-invitations', label: '邀请码管理', icon: Ticket },
```

### 6.5 关键页面设计要点

#### `/become-creator` 页面
- 展示成为创作者的好处
- 两种入口：填写申请表 / 输入邀请码
- 申请后显示申请状态（pending/approved/rejected）

#### `/creator` Dashboard
- 数据卡片：总内容数、总浏览量、总订阅者、本月收入
- 最近内容列表（草稿 + 已发布）
- 最近评论
- 快速操作：新建内容、查看分析

#### `/creator/contents` 内容列表
- 复用 admin 内容列表组件的样式
- 但 API 调用 `/creator/contents` 而非 `/admin/contents`
- 自动过滤为当前用户的内容
- 状态筛选：全部/草稿/审核中/已发布/已归档

#### `/@[username]` 创作者主页
- 公开可访问
- 显示创作者信息（头像、简介、粉丝数）
- 已发布内容列表
- 关注按钮

---

## 7. 自动晋升引擎

### 7.1 核心服务

```go
package creator

import (
    "context"
    "fmt"
    "strconv"
    "time"

    "cms/internal/auth"

    "gorm.io/gorm"
)

// PromotionConfig 从 site_configs 表加载的晋升配置
type PromotionConfig struct {
    Enabled           bool
    Mode              string // "any" | "all"
    MinFollowers      int
    MinLikesReceived  int
    MinPosts          int
    MinAccountAgeDays int
    AutoApprove       bool
}

type CreatorService struct {
    db *gorm.DB
}

func NewCreatorService(db *gorm.DB) *CreatorService {
    return &CreatorService{db: db}
}

// LoadPromotionConfig 从 site_configs 表加载晋升配置
func (s *CreatorService) LoadPromotionConfig(ctx context.Context) (*PromotionConfig, error) {
    type configRow struct {
        Key   string
        Value string
    }

    var rows []configRow
    err := s.db.WithContext(ctx).
        Table("site_configs").
        Select("config_key as `key`, config_value as value").
        Where("config_key LIKE ?", "creator_promotion_%").
        Find(&rows).Error
    if err != nil {
        return nil, err
    }

    cfg := &PromotionConfig{}
    for _, row := range rows {
        switch row.Key {
        case "creator_promotion_enabled":
            cfg.Enabled = row.Value == "true"
        case "creator_promotion_mode":
            cfg.Mode = row.Value
        case "creator_promotion_min_followers":
            cfg.MinFollowers, _ = strconv.Atoi(row.Value)
        case "creator_promotion_min_likes_received":
            cfg.MinLikesReceived, _ = strconv.Atoi(row.Value)
        case "creator_promotion_min_posts":
            cfg.MinPosts, _ = strconv.Atoi(row.Value)
        case "creator_promotion_min_account_age_days":
            cfg.MinAccountAgeDays, _ = strconv.Atoi(row.Value)
        case "creator_promotion_auto_approve":
            cfg.AutoApprove = row.Value == "true"
        }
    }

    return cfg, nil
}

// CheckCreatorPromotion 检查用户是否满足晋升条件
// 在用户被关注、内容被点赞、发布内容等事件发生时调用
func (s *CreatorService) CheckCreatorPromotion(ctx context.Context, userID uint64) error {
    // 1. 检查用户是否已经是 creator
    var user auth.User
    if err := s.db.WithContext(ctx).First(&user, userID).Error; err != nil {
        return fmt.Errorf("用户不存在: %w", err)
    }
    if user.IsCreator {
        return nil // 已经是创作者，无需检查
    }

    // 2. 加载晋升配置
    cfg, err := s.LoadPromotionConfig(ctx)
    if err != nil {
        return fmt.Errorf("加载晋升配置失败: %w", err)
    }
    if !cfg.Enabled {
        return nil // 自动晋升未启用
    }

    // 3. 加载用户统计
    var stats UserStats
    if err := s.db.WithContext(ctx).Where("user_id = ?", userID).First(&stats).Error; err != nil {
        if err == gorm.ErrRecordNotFound {
            return nil // 没有统计数据，不满足条件
        }
        return fmt.Errorf("加载用户统计失败: %w", err)
    }

    // 4. 检查注册时长
    accountAgeDays := int(time.Since(user.CreatedAt).Hours() / 24)

    // 5. 评估条件
    conditions := []bool{
        stats.FollowerCount >= cfg.MinFollowers,
        stats.TotalLikesReceived >= cfg.MinLikesReceived,
        stats.PostCount >= cfg.MinPosts,
        accountAgeDays >= cfg.MinAccountAgeDays,
    }

    var met bool
    if cfg.Mode == "any" {
        met = false
        for _, c := range conditions {
            if c {
                met = true
                break
            }
        }
    } else { // "all"
        met = true
        for _, c := range conditions {
            if !c {
                met = false
                break
            }
        }
    }

    if !met {
        return nil // 条件未满足
    }

    // 6. 条件满足 — 执行晋升或创建推荐申请
    if cfg.AutoApprove {
        return s.PromoteToCreator(ctx, userID)
    }

    // 创建自动推荐申请（如果没有待审核的申请）
    var existingCount int64
    s.db.WithContext(ctx).Model(&CreatorApplication{}).
        Where("user_id = ? AND status = 'pending'", userID).
        Count(&existingCount)
    if existingCount > 0 {
        return nil
    }

    app := &CreatorApplication{
        UserID:          userID,
        Status:          "pending",
        ApplicationText: "系统自动推荐：用户已满足创作者晋升条件",
    }
    return s.db.WithContext(ctx).Create(app).Error
}

// PromoteToCreator 将用户晋升为创作者
func (s *CreatorService) PromoteToCreator(ctx context.Context, userID uint64) error {
    return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
        // 1. 查找 creator 角色
        var role auth.Role
        if err := tx.Where("name = ?", "creator").First(&role).Error; err != nil {
            return fmt.Errorf("creator 角色不存在: %w", err)
        }

        // 2. 检查是否已有 creator 角色
        var count int64
        tx.Model(&auth.UserRole{}).
            Where("user_id = ? AND role_id = ?", userID, role.ID).
            Count(&count)
        if count > 0 {
            return nil
        }

        // 3. 添加 creator 角色
        userRole := auth.UserRole{
            UserID: userID,
            RoleID: role.ID,
        }
        if err := tx.Create(&userRole).Error; err != nil {
            return fmt.Errorf("分配角色失败: %w", err)
        }

        // 4. 更新 users 表
        now := time.Now()
        return tx.Model(&auth.User{}).Where("id = ?", userID).
            Updates(map[string]interface{}{
                "is_creator":          true,
                "creator_verified_at": now,
            }).Error
    })
}
```

### 7.2 触发时机

在各业务场景的关键操作点触发晋升检查：

```go
// 1. 用户被关注时
func (s *FollowService) Follow(ctx context.Context, followerID uint64, followingUUID string) error {
    // ... 关注逻辑 ...

    // 更新 user_stats
    s.db.Exec("INSERT INTO user_stats (user_id, follower_count) VALUES (?, 1) "+
        "ON DUPLICATE KEY UPDATE follower_count = follower_count + 1", followingID)

    // 触发晋升检查（异步）
    go s.creatorSvc.CheckCreatorPromotion(context.Background(), followingID)

    return nil
}

// 2. 内容被点赞时
func (s *ReactionService) AddReaction(ctx context.Context, contentID, userID uint64) error {
    // ... 点赞逻辑 ...

    // 获取内容作者 ID
    var authorID uint64
    s.db.Model(&Content{}).Where("id = ?", contentID).Pluck("author_id", &authorID)

    // 更新 user_stats
    s.db.Exec("INSERT INTO user_stats (user_id, total_likes_received) VALUES (?, 1) "+
        "ON DUPLICATE KEY UPDATE total_likes_received = total_likes_received + 1", authorID)

    // 触发晋升检查（异步）
    go s.creatorSvc.CheckCreatorPromotion(context.Background(), authorID)

    return nil
}

// 3. 用户发布内容时
func (s *ContentService) UpdateStatus(content *Content, req UpdateStatusRequest) error {
    // ... 状态变更逻辑 ...

    if req.Status == "published" {
        // 更新 user_stats
        s.db.Exec("INSERT INTO user_stats (user_id, post_count) VALUES (?, 1) "+
            "ON DUPLICATE KEY UPDATE post_count = post_count + 1", content.AuthorID)

        // 触发晋升检查（异步）
        go s.creatorSvc.CheckCreatorPromotion(context.Background(), content.AuthorID)
    }

    return nil
}
```

### 7.3 定时任务兜底

除了事件驱动的实时检查外，设置定时任务作为兜底：

```go
// 每天凌晨 2:00 批量检查所有 member 用户
func (s *CreatorService) BatchCheckPromotion(ctx context.Context) error {
    cfg, err := s.LoadPromotionConfig(ctx)
    if err != nil || !cfg.Enabled {
        return err
    }

    var memberUserIDs []uint64
    s.db.WithContext(ctx).
        Table("users").
        Joins("JOIN user_roles ON user_roles.user_id = users.id").
        Joins("JOIN roles ON roles.id = user_roles.role_id").
        Where("roles.name = 'member' AND users.is_creator = false AND users.status = 'active'").
        Pluck("users.id", &memberUserIDs)

    for _, uid := range memberUserIDs {
        _ = s.CheckCreatorPromotion(ctx, uid)
    }

    return nil
}
```

---

## 8. 实施计划

### Phase 1: 数据库 + 角色 + 中间件（预计 2-3 天）

**目标：** 完成基础设施改造，不影响现有功能。

- [ ] 编写并执行数据库迁移脚本（`migrations/00X_creator_system.sql`）
- [ ] 更新 `pkg/middleware/rbac.go` 中的角色权重（`author` → `creator`）
- [ ] 新增 `pkg/middleware/ownership.go`（`RequireCreator`、`RequireOwnerOrEditor`、`RequireOwnerOrAdmin`）
- [ ] 更新 `auth/service.go` 中的角色优先级映射
- [ ] 更新 `user/service.go` 中的 `GetHighestRole` 权重映射
- [ ] 更新 `auth/model.go`，添加 `IsCreator`、`CreatorVerifiedAt`、`Bio` 字段
- [ ] 全局搜索替换 `"author"` → `"creator"`（角色名引用处）
- [ ] 编写单元测试覆盖新中间件

**代码变更文件清单：**
- `cms/migrations/00X_creator_system.sql`
- `cms/internal/auth/model.go`
- `cms/internal/auth/service.go`
- `cms/pkg/middleware/rbac.go`
- `cms/pkg/middleware/ownership.go`（新建）
- `cms/internal/user/service.go`
- `cms/internal/content/handler.go`（`RequireRole("author")` → `RequireRole("creator")`）

### Phase 2: 创作者 API（预计 3-4 天）

**目标：** 实现创作者内容 CRUD 和申请/邀请机制。

- [ ] 新建 `internal/creator/` 包
  - `model.go` — CreatorApplication、CreatorInvitation、UserStats 模型
  - `repository.go` — 数据访问层
  - `service.go` — 创作者业务逻辑（申请、邀请码、内容 CRUD 代理）
  - `handler.go` — HTTP handler 和路由注册
- [ ] 实现创作者申请流程 API
- [ ] 实现邀请码流程 API
- [ ] 实现 `/creator/contents` 全套 CRUD（复用 `content.ContentService`，加所有权过滤）
- [ ] 实现管理端审批 API（`/admin/creator-applications`、`/admin/creator-invitations`）
- [ ] 在主路由中注册新路由组
- [ ] 编写集成测试

**代码变更文件清单：**
- `cms/internal/creator/model.go`（新建）
- `cms/internal/creator/repository.go`（新建）
- `cms/internal/creator/service.go`（新建）
- `cms/internal/creator/handler.go`（新建）
- `cms/internal/server/routes.go`（注册新路由）

### Phase 3: 关注系统 + 自动晋升（预计 2-3 天）

**目标：** 实现关注功能和自动晋升引擎。

- [ ] 新建 `internal/follow/` 包
  - `model.go` — Follow 模型
  - `repository.go`
  - `service.go` — 关注/取关、粉丝列表、关注列表
  - `handler.go` — HTTP handler
- [ ] 实现 `user_stats` 增量更新逻辑
- [ ] 实现 `CheckCreatorPromotion` 自动晋升逻辑
- [ ] 在关注、点赞、发布等事件触发点注入晋升检查
- [ ] 实现定时任务兜底批量检查
- [ ] 编写单元测试和集成测试

**代码变更文件清单：**
- `cms/internal/follow/model.go`（新建）
- `cms/internal/follow/repository.go`（新建）
- `cms/internal/follow/service.go`（新建）
- `cms/internal/follow/handler.go`（新建）
- `cms/internal/creator/promotion.go`（新建）
- `cms/internal/content/service.go`（添加晋升触发）
- `cms/internal/reaction/service.go`（添加晋升触发）

### Phase 4: 前端创作者门户（预计 4-5 天）

**目标：** 实现创作者前端完整体验。

- [ ] 创建 `frontend/src/app/creator/layout.tsx`
- [ ] 创建创作者 Dashboard 页面 `/creator`
- [ ] 创建我的内容列表页面 `/creator/contents`
- [ ] 创建新建/编辑内容页面（集成 Markdown 编辑器）
- [ ] 创建数据分析页面 `/creator/stats`
- [ ] 创建订阅计划管理页面 `/creator/plans`
- [ ] 创建 `/become-creator` 申请页面
- [ ] 修改 Header 组件，添加角色感知的按钮
- [ ] 创建 `/@[username]` 创作者公开主页
- [ ] 编写前端组件测试

**代码变更文件清单：**
- `cms/frontend/src/app/creator/layout.tsx`（新建）
- `cms/frontend/src/app/creator/page.tsx`（新建）
- `cms/frontend/src/app/creator/contents/page.tsx`（新建）
- `cms/frontend/src/app/creator/contents/new/page.tsx`（新建）
- `cms/frontend/src/app/creator/contents/[id]/edit/page.tsx`（新建）
- `cms/frontend/src/app/creator/stats/page.tsx`（新建）
- `cms/frontend/src/app/creator/plans/page.tsx`（新建）
- `cms/frontend/src/app/creator/settings/page.tsx`（新建）
- `cms/frontend/src/app/become-creator/page.tsx`（新建）
- `cms/frontend/src/app/@[username]/page.tsx`（新建）
- `cms/frontend/src/components/Header.tsx`（修改）
- `cms/frontend/src/lib/api/creator.ts`（新建 — API 调用封装）

### Phase 5: 管理端扩展（预计 2 天）

**目标：** 在管理后台添加创作者管理功能。

- [ ] 创建 `/admin/creator-applications` 审批页面
- [ ] 创建 `/admin/creator-invitations` 邀请码管理页面
- [ ] 在 admin layout 导航中添加新菜单项
- [ ] 更新用户管理页面，添加"标记为创作者"操作
- [ ] 添加站点配置中自动晋升规则的 UI

**代码变更文件清单：**
- `cms/frontend/src/app/admin/creator-applications/page.tsx`（新建）
- `cms/frontend/src/app/admin/creator-invitations/page.tsx`（新建）
- `cms/frontend/src/app/admin/layout.tsx`（修改 — 添加导航项）
- `cms/frontend/src/app/admin/users/page.tsx`（修改 — 添加创作者操作）
- `cms/frontend/src/app/admin/configs/page.tsx`（修改 — 添加晋升配置 UI）

---

## 附录

### A. 错误码规范

| 错误码 | 说明 |
|--------|------|
| 40301 | 权限不足：需要创作者角色 |
| 40302 | 权限不足：只能操作自己的内容 |
| 40303 | 权限不足：需要管理员角色 |
| 40901 | 已有待审核的创作者申请 |
| 40902 | 邀请码无效或已过期 |
| 40903 | 邀请码使用次数已达上限 |
| 40904 | 用户已经是创作者 |
| 42201 | 无效的状态转换 |

### B. 与现有系统的兼容性

1. **现有 `author` 角色的用户：** 迁移脚本将 `author` 重命名为 `creator`，已有此角色的用户无需任何操作即自动成为创作者。

2. **现有 `/admin/contents` 路由：** 保持不变，仍然要求 `editor`+ 角色。创作者通过 `/creator/contents` 管理自己的内容。

3. **现有内容的 `author_id`：** 字段已存在且已建索引，无需修改。创作者 API 通过此字段实现所有权隔离。

4. **JWT Token：** 角色信息已嵌入 access token 中。角色更名后，新签发的 token 会使用 `creator` 而非 `author`。建议在过渡期内同时支持两种角色名，通过中间件做映射：

```go
// 过渡期兼容处理
func normalizeRole(role string) string {
    if role == "author" {
        return "creator"
    }
    return role
}
```

### C. 安全考量

1. **所有权校验不可绕过：** 创作者 API 层面强制 `author_id = current_user_id`，即使中间件被绕过，Service 层也应做二次校验。

2. **邀请码安全：** 使用 `crypto/rand` 生成 32 字符邀请码，支持过期时间和使用次数限制。

3. **速率限制：** 创作者申请接口应添加速率限制，防止恶意刷申请。

4. **内容审核：** 创作者发布的内容可选择性地进入审核队列（可在站点配置中开关），由 editor 审核通过后才正式发布。
