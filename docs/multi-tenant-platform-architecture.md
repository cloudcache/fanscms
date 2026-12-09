# 多租户创作者平台架构设计

> 基于现有 Go/Gin/GORM CMS 演进为 WordPress MU 风格的多租户创作者平台
>
> 版本: v1.0 | 日期: 2026-03-22
>
> ⚠️ **Caveat（2026-12-09）**：宏观架构（租户/站点/构建/路由划分）仍有效；但第 5 节描述的 **WASM / AES-256-GCM 加密内容系统从未实现**。实际访问控制是服务端门控 + 整页/内容块模糊替换（见 `pkg/entitlement`、`pkg/contentpolicy`、`internal/render/ssg.go`）。阅读该节时请勿将其当作现状。

---

## 0. 术语表

| 术语 | 英文 | 定义 |
|------|------|------|
| 租户 | Tenant | 平台中的一个独立站点实例，对应一位创作者的完整站点 |
| 创作者 | Creator | 拥有并管理一个或多个租户站点的用户，即站点所有者 |
| 订阅者 | Subscriber | 付费或免费订阅某个创作者站点的终端用户 |
| 资产 | Asset | 任意类型的内容附件：图片、视频、音频、文档等二进制文件 |
| 平台管理员 | Platform Admin | 管理整个多租户平台的超级管理员，可跨租户操作 |
| 内容块 | Content Block | Markdown 文件中可独立定价、加密、投放广告的最小内容单元 |
| 加密信封 | Encryption Envelope | 包含加密后内容体 + 元数据（算法、密钥 ID、首尾字节偏移）的传输结构 |

---

## 1. 系统总体架构

### 1.1 架构总览

```
┌─────────────────────────────────────────────────────────────────────────┐
│                          Browser / Client                              │
│  ┌──────────┐  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐   │
│  │ WASM     │  │ WASM         │  │ WASM         │  │ JS SDK       │   │
│  │ Decryptor│  │ Image Render │  │ Video Player │  │ Auth/Payment │   │
│  └────┬─────┘  └──────┬───────┘  └──────┬───────┘  └──────┬───────┘   │
│       │               │                 │                  │           │
│       └───────────────┼─────────────────┼──────────────────┘           │
│                       │ Canvas / WebGL  │                              │
└───────────────────────┼─────────────────┼──────────────────────────────┘
                        │  HTTPS          │
┌───────────────────────┼─────────────────┼──────────────────────────────┐
│                    Caddy (L7 Reverse Proxy)                            │
│  ┌─────────────────────────────────────────────────────────────────┐   │
│  │  on_demand_tls / auto HTTPS / custom domain routing             │   │
│  │  tenant.platform.com | creator.custom-domain.com                │   │
│  └─────────────────────────────────────────────────────────────────┘   │
└───────────────────────┬───────────────────────────────────────────────┘
                        │ :8080
┌───────────────────────┼───────────────────────────────────────────────┐
│                  Go / Gin API Server                                   │
│                                                                        │
│  ┌──────────────┐  ┌──────────────────────────────────────────────┐   │
│  │ Middleware    │  │              Route Groups                    │   │
│  │ ┌──────────┐ │  │  /api/v1/tenant/*   (租户管理)               │   │
│  │ │ Tenant   │ │  │  /api/v1/content/*  (内容 CRUD)              │   │
│  │ │ Resolver │ │  │  /api/v1/asset/*    (加密资产)               │   │
│  │ ├──────────┤ │  │  /api/v1/subscribe/*(订阅/支付)              │   │
│  │ │ Auth     │ │  │  /api/v1/domain/*   (域名管理)               │   │
│  │ ├──────────┤ │  │  /api/v1/ad/*       (广告配置)               │   │
│  │ │ CORS     │ │  │  /api/v1/admin/*    (平台管理)               │   │
│  │ ├──────────┤ │  │  /api/v1/blockchain/*(链上记录)              │   │
│  │ │ RateLimit│ │  │  /internal/*        (内部接口)               │   │
│  │ └──────────┘ │  └──────────────────────────────────────────────┘   │
│  └──────────────┘                                                      │
│                                                                        │
│  ┌────────────────────────────────────────────────────────────────┐    │
│  │                     Service Layer                              │    │
│  │  TenantService | ContentService | EncryptionService            │    │
│  │  SubscriptionService | DomainService | BlockchainService       │    │
│  │  AdService | StorageService | WatermarkService                 │    │
│  └────────────────────────────────────────────────────────────────┘    │
│                                                                        │
│  ┌────────────────────────────────────────────────────────────────┐    │
│  │                    Repository Layer (GORM)                     │    │
│  │  所有查询自动注入 WHERE tenant_id = ?                           │    │
│  └────────────────────────────────────────────────────────────────┘    │
└───────────┬────────────────┬────────────────┬────────────────┬────────┘
            │                │                │                │
   ┌────────┴──────┐  ┌─────┴──────┐  ┌──────┴──────┐  ┌─────┴──────┐
   │   MySQL       │  │   Redis    │  │  S3 / IPFS  │  │ Blockchain │
   │  (共享数据库)  │  │  (缓存/    │  │  (资产存储)  │  │   (L2)     │
   │  tenant_id    │  │   会话)    │  │             │  │            │
   │  行级隔离     │  │            │  │             │  │            │
   └───────────────┘  └────────────┘  └─────────────┘  └────────────┘
```

### 1.2 多租户策略：共享数据库 + tenant_id 列

采用 WordPress MU 的经典方案——**单数据库、共享表、tenant_id 行级隔离**：

```
策略对比:

┌─────────────────┬──────────────┬──────────────┬────────────────────┐
│     策略         │ 独立数据库    │ 共享库独立表  │ 共享库共享表(选用)  │
├─────────────────┼──────────────┼──────────────┼────────────────────┤
│ 隔离性           │ 最强          │ 中等         │ 逻辑隔离            │
│ 运维成本         │ 高(N个库)     │ 中等         │ 低(单库)            │
│ 跨租户查询       │ 困难          │ 需联表       │ 天然支持            │
│ 扩容方式         │ 垂直/水平     │ 按表分片     │ 按 tenant_id 分片   │
│ 适用规模         │ <100 租户     │ <1000 租户   │ 10000+ 租户         │
│ WordPress MU     │              │              │ ✓ 采用此方案        │
└─────────────────┴──────────────┴──────────────┴────────────────────┘
```

**优势：**
- 单一数据库实例，运维简单，备份恢复统一
- 跨租户统计（平台管理后台）无需跨库查询
- 新租户创建无需 DDL，仅插入一行记录
- 与现有 GORM 模型兼容，迁移成本最低

**劣势与缓解：**
- 数据泄露风险 → GORM Scope 全局自动注入 `tenant_id` 条件
- 单库性能瓶颈 → 后期可按 `tenant_id` 做水平分片（Vitess/ProxySQL）
- 噪音邻居问题 → 租户级别速率限制 + 资源配额

### 1.3 租户解析优先级

请求到达 Go API 时，`TenantMiddleware` 按以下优先级解析当前租户：

```
优先级 1 (最高) ── 自定义域名匹配
    Host: creator.com → 查询 tenant_domains 表 → 得到 tenant_id

优先级 2 ── 子域名匹配
    Host: alice.platform.com → slug="alice" → 查询 tenants 表

优先级 3 ── 路径前缀
    /t/alice/api/v1/content → slug="alice" → 查询 tenants 表

优先级 4 (最低) ── 请求头
    X-Tenant-ID: <uuid> → 直接使用(仅限 API 调用)

无法解析 ── 返回 404 Tenant Not Found
```

---

## 2. 数据库架构扩展

### 2.1 新增表定义

#### 2.1.1 tenants — 租户表

```sql
CREATE TABLE tenants (
    id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    uuid        VARCHAR(36)   NOT NULL UNIQUE,
    creator_id  BIGINT UNSIGNED NOT NULL COMMENT '关联 users.id，站点所有者',
    slug        VARCHAR(64)   NOT NULL UNIQUE COMMENT '子域名标识，如 alice',
    name        VARCHAR(255)  NOT NULL COMMENT '站点名称',
    description TEXT          NULL COMMENT '站点简介',
    logo_url    VARCHAR(512)  NULL,
    theme       VARCHAR(64)   NOT NULL DEFAULT 'default' COMMENT '当前主题',
    custom_css  TEXT          NULL COMMENT '创作者自定义 CSS',
    status      VARCHAR(20)   NOT NULL DEFAULT 'active' COMMENT 'active|suspended|archived',
    plan        VARCHAR(20)   NOT NULL DEFAULT 'free' COMMENT 'free|pro|enterprise',
    settings    JSON          NULL COMMENT '租户级配置：语言、时区、SEO 等',
    created_at  DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at  DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    deleted_at  DATETIME(3)   NULL,

    INDEX idx_creator (creator_id),
    INDEX idx_slug (slug),
    INDEX idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

#### 2.1.2 tenant_domains — 租户自定义域名

```sql
CREATE TABLE tenant_domains (
    id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id   BIGINT UNSIGNED NOT NULL,
    domain      VARCHAR(255)  NOT NULL UNIQUE COMMENT '完整域名，如 blog.creator.com',
    is_primary  TINYINT(1)    NOT NULL DEFAULT 0 COMMENT '是否为主域名',
    ssl_status  VARCHAR(20)   NOT NULL DEFAULT 'pending' COMMENT 'pending|provisioning|active|failed',
    verified_at DATETIME(3)   NULL COMMENT 'DNS 验证通过时间',
    created_at  DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at  DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    INDEX idx_tenant (tenant_id),
    INDEX idx_domain (domain),
    CONSTRAINT fk_td_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

#### 2.1.3 tenant_payment_configs — 租户支付配置

```sql
CREATE TABLE tenant_payment_configs (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id       BIGINT UNSIGNED NOT NULL,
    provider        ENUM('stripe','wechat_pay','alipay','paypal','crypto') NOT NULL,
    config_encrypted TEXT NOT NULL COMMENT 'AES-256-GCM 加密的 JSON 配置（API Key 等）',
    is_active       TINYINT(1) NOT NULL DEFAULT 1,
    created_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    UNIQUE KEY uk_tenant_provider (tenant_id, provider),
    CONSTRAINT fk_tpc_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

#### 2.1.4 subscription_plans — 订阅方案（租户自定义）

```sql
CREATE TABLE subscription_plans (
    id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    uuid          VARCHAR(36)   NOT NULL UNIQUE,
    tenant_id     BIGINT UNSIGNED NOT NULL,
    name          VARCHAR(255)  NOT NULL COMMENT '方案名称，如"黄金会员"',
    type          VARCHAR(20)   NOT NULL DEFAULT 'recurring' COMMENT 'one_time|recurring',
    price         DECIMAL(10,2) NOT NULL,
    currency      VARCHAR(8)    NOT NULL DEFAULT 'CNY',
    billing_cycle VARCHAR(20)   NULL COMMENT 'monthly|quarterly|yearly，仅 recurring',
    duration_days INT UNSIGNED  NULL COMMENT '有效期天数，仅 one_time',
    tier          VARCHAR(64)   NOT NULL DEFAULT '' COMMENT '等级标识：free|basic|silver|gold|platinum',
    features      JSON          NULL COMMENT '方案包含的权益列表',
    sort_order    INT           NOT NULL DEFAULT 0,
    status        VARCHAR(20)   NOT NULL DEFAULT 'active',
    created_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    INDEX idx_tenant (tenant_id),
    INDEX idx_tier (tenant_id, tier),
    CONSTRAINT fk_sp_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

#### 2.1.5 content_pricing — 内容定价

```sql
CREATE TABLE content_pricing (
    id                 BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    content_id         BIGINT UNSIGNED NOT NULL COMMENT '关联 contents.id',
    tenant_id          BIGINT UNSIGNED NOT NULL,
    pricing_type       ENUM('free','subscription_only','pay_per_view','tiered','ad_supported') NOT NULL DEFAULT 'free',
    price              DECIMAL(10,2) NULL COMMENT '单篇价格，仅 pay_per_view',
    required_tier      VARCHAR(64)   NULL COMMENT '最低订阅等级，如 silver',
    preview_percentage INT UNSIGNED  NOT NULL DEFAULT 20 COMMENT '免费预览比例 0-100',
    ad_enabled         TINYINT(1)    NOT NULL DEFAULT 0 COMMENT '是否启用广告',
    ad_slots           JSON          NULL COMMENT '广告插槽配置',
    created_at         DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at         DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    UNIQUE KEY uk_content (content_id),
    INDEX idx_tenant (tenant_id),
    CONSTRAINT fk_cp_content FOREIGN KEY (content_id) REFERENCES contents(id),
    CONSTRAINT fk_cp_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

#### 2.1.6 encrypted_assets — 加密资产

```sql
CREATE TABLE encrypted_assets (
    id               BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    asset_uuid       VARCHAR(36)   NOT NULL UNIQUE,
    tenant_id        BIGINT UNSIGNED NOT NULL,
    content_id       BIGINT UNSIGNED NULL COMMENT '关联内容，可独立存在',
    asset_type       VARCHAR(20)   NOT NULL COMMENT 'image|video|audio|document|text_block',
    original_hash    VARCHAR(128)  NOT NULL COMMENT '原始文件 SHA-256',
    encrypted_hash   VARCHAR(128)  NOT NULL COMMENT '加密后文件 SHA-256',
    encryption_algo  VARCHAR(32)   NOT NULL DEFAULT 'AES-256-GCM',
    key_id           VARCHAR(64)   NOT NULL COMMENT '密钥 ID，关联密钥管理服务',
    head_bytes       INT UNSIGNED  NOT NULL DEFAULT 0 COMMENT '头部移除字节数',
    tail_bytes       INT UNSIGNED  NOT NULL DEFAULT 0 COMMENT '尾部移除字节数',
    storage_backend  VARCHAR(20)   NOT NULL DEFAULT 's3' COMMENT 's3|ipfs|local',
    storage_path     VARCHAR(1024) NULL COMMENT 'S3/本地路径',
    ipfs_cid         VARCHAR(128)  NULL COMMENT 'IPFS 内容标识符',
    file_size        BIGINT UNSIGNED NOT NULL COMMENT '原始文件大小（字节）',
    mime_type        VARCHAR(128)  NOT NULL,
    watermark_applied TINYINT(1)   NOT NULL DEFAULT 0,
    created_at       DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at       DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    INDEX idx_tenant (tenant_id),
    INDEX idx_content (content_id),
    INDEX idx_ipfs_cid (ipfs_cid),
    CONSTRAINT fk_ea_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

#### 2.1.7 blockchain_records — 区块链记录

```sql
CREATE TABLE blockchain_records (
    id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id     BIGINT UNSIGNED NOT NULL,
    subscriber_id BIGINT UNSIGNED NOT NULL COMMENT '订阅者 users.id',
    record_type   VARCHAR(20)   NOT NULL COMMENT 'subscription|purchase|refund',
    plan_id       BIGINT UNSIGNED NULL,
    content_id    BIGINT UNSIGNED NULL,
    chain         VARCHAR(32)   NOT NULL DEFAULT 'polygon' COMMENT 'ethereum|polygon|arbitrum|base',
    tx_hash       VARCHAR(128)  NULL UNIQUE COMMENT '交易哈希',
    block_number  BIGINT UNSIGNED NULL,
    status        VARCHAR(20)   NOT NULL DEFAULT 'pending' COMMENT 'pending|submitted|confirmed|failed',
    metadata      JSON          NULL COMMENT '链上附加数据',
    created_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    INDEX idx_tenant (tenant_id),
    INDEX idx_subscriber (subscriber_id),
    INDEX idx_tx (tx_hash),
    INDEX idx_status (status),
    CONSTRAINT fk_br_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

#### 2.1.8 ad_configs — 广告配置

```sql
CREATE TABLE ad_configs (
    id        BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id BIGINT UNSIGNED NOT NULL,
    slot_name VARCHAR(64)   NOT NULL COMMENT '插槽标识：header_banner|inline_1|interstitial 等',
    ad_type   VARCHAR(20)   NOT NULL COMMENT 'banner|inline|interstitial|native',
    provider  VARCHAR(32)   NOT NULL DEFAULT 'platform' COMMENT 'adsense|custom|platform',
    config    JSON          NOT NULL COMMENT '广告代码/配置参数',
    is_active TINYINT(1)    NOT NULL DEFAULT 1,
    created_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    UNIQUE KEY uk_tenant_slot (tenant_id, slot_name),
    CONSTRAINT fk_ac_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

### 2.2 现有表迁移：添加 tenant_id

所有现有表需添加 `tenant_id` 列并建立索引，迁移 SQL：

```sql
-- contents 表
ALTER TABLE contents
    ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER uuid,
    ADD INDEX idx_tenant (tenant_id);

-- content_versions 表
ALTER TABLE content_versions
    ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id,
    ADD INDEX idx_tenant (tenant_id);

-- users 表（用户全局，但角色按租户分）
-- users 表不加 tenant_id，用户是全局的，通过 tenant_user_roles 关联

-- 创建租户-用户角色关联表
CREATE TABLE tenant_user_roles (
    tenant_id BIGINT UNSIGNED NOT NULL,
    user_id   BIGINT UNSIGNED NOT NULL,
    role      VARCHAR(64) NOT NULL DEFAULT 'member' COMMENT 'owner|admin|editor|author|member',
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    PRIMARY KEY (tenant_id, user_id),
    INDEX idx_user (user_id),
    CONSTRAINT fk_tur_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id),
    CONSTRAINT fk_tur_user FOREIGN KEY (user_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- media 表
ALTER TABLE media
    ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id,
    ADD INDEX idx_tenant (tenant_id);

-- comments 表
ALTER TABLE comments
    ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id,
    ADD INDEX idx_tenant (tenant_id);

-- reactions 表
ALTER TABLE reactions
    ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id,
    ADD INDEX idx_tenant (tenant_id);

-- categories 表
ALTER TABLE categories
    ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id,
    ADD INDEX idx_tenant (tenant_id);

-- tags 表
ALTER TABLE tags
    ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id,
    ADD INDEX idx_tenant (tenant_id);

-- subscription_products 表 → 将被 subscription_plans 替代
-- orders 表
ALTER TABLE orders
    ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id,
    ADD INDEX idx_tenant (tenant_id);

-- subscriptions 表
ALTER TABLE subscriptions
    ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id,
    ADD INDEX idx_tenant (tenant_id);

-- audit_logs 表
ALTER TABLE audit_logs
    ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id,
    ADD INDEX idx_tenant (tenant_id);

-- site_configs 表
ALTER TABLE site_configs
    ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id,
    ADD INDEX idx_tenant (tenant_id),
    DROP INDEX uk_key,
    ADD UNIQUE KEY uk_tenant_key (tenant_id, `key`);
```

---

## 3. 多租户中间件

### 3.1 租户解析中间件

```go
package middleware

import (
    "context"
    "net/http"
    "strings"

    "cms/internal/tenant"

    "github.com/gin-gonic/gin"
    "gorm.io/gorm"
)

type contextKey string

const TenantContextKey contextKey = "tenant"

// TenantMiddleware 从请求中解析租户信息并注入上下文
func TenantMiddleware(db *gorm.DB, platformDomain string) gin.HandlerFunc {
    return func(c *gin.Context) {
        var t *tenant.Tenant
        var err error

        // 优先级 1: 自定义域名
        host := strings.Split(c.Request.Host, ":")[0]
        if !strings.HasSuffix(host, platformDomain) && host != platformDomain {
            t, err = tenant.FindByDomain(db, host)
            if err == nil && t != nil {
                setTenant(c, t)
                return
            }
        }

        // 优先级 2: 子域名
        if strings.HasSuffix(host, "."+platformDomain) {
            slug := strings.TrimSuffix(host, "."+platformDomain)
            if slug != "" && slug != "www" && slug != "api" {
                t, err = tenant.FindBySlug(db, slug)
                if err == nil && t != nil {
                    setTenant(c, t)
                    return
                }
            }
        }

        // 优先级 3: 路径前缀 /t/{slug}/...
        if strings.HasPrefix(c.Request.URL.Path, "/t/") {
            parts := strings.SplitN(c.Request.URL.Path[3:], "/", 2)
            if len(parts) >= 1 && parts[0] != "" {
                t, err = tenant.FindBySlug(db, parts[0])
                if err == nil && t != nil {
                    // 重写路径，移除 /t/{slug} 前缀
                    if len(parts) == 2 {
                        c.Request.URL.Path = "/" + parts[1]
                    } else {
                        c.Request.URL.Path = "/"
                    }
                    setTenant(c, t)
                    return
                }
            }
        }

        // 优先级 4: X-Tenant-ID 请求头
        if tenantID := c.GetHeader("X-Tenant-ID"); tenantID != "" {
            t, err = tenant.FindByUUID(db, tenantID)
            if err == nil && t != nil {
                setTenant(c, t)
                return
            }
        }

        c.AbortWithStatusJSON(http.StatusNotFound, gin.H{
            "code":    40404,
            "message": "租户不存在或未配置",
        })
    }
}

func setTenant(c *gin.Context, t *tenant.Tenant) {
    c.Set("tenant_id", t.ID)
    c.Set("tenant_uuid", t.UUID)
    c.Set("tenant", t)
    c.Request = c.Request.WithContext(
        context.WithValue(c.Request.Context(), TenantContextKey, t),
    )
    c.Next()
}

// GetTenantID 从 gin.Context 中获取当前租户 ID
func GetTenantID(c *gin.Context) uint64 {
    if id, exists := c.Get("tenant_id"); exists {
        return id.(uint64)
    }
    return 0
}

// PlatformAdminBypass 平台管理员绕过租户限制
func PlatformAdminBypass() gin.HandlerFunc {
    return func(c *gin.Context) {
        role, _ := c.Get("user_role")
        if role == "super_admin" || role == "platform_admin" {
            c.Set("tenant_bypass", true)
        }
        c.Next()
    }
}
```

### 3.2 GORM 租户作用域

```go
package tenant

import "gorm.io/gorm"

// ScopeByTenant 为所有 GORM 查询自动添加 tenant_id 过滤
func ScopeByTenant(tenantID uint64) func(db *gorm.DB) *gorm.DB {
    return func(db *gorm.DB) *gorm.DB {
        return db.Where("tenant_id = ?", tenantID)
    }
}

// TenantDB 返回带租户作用域的 DB 实例
func TenantDB(db *gorm.DB, tenantID uint64) *gorm.DB {
    if tenantID == 0 {
        return db // 平台管理员，不限制
    }
    return db.Scopes(ScopeByTenant(tenantID))
}

// AutoSetTenantID 在创建记录时自动设置 tenant_id（GORM Callback）
func RegisterTenantCallbacks(db *gorm.DB) {
    db.Callback().Create().Before("gorm:create").Register("set_tenant_id", func(tx *gorm.DB) {
        if tx.Statement.Context == nil {
            return
        }
        t, ok := tx.Statement.Context.Value(TenantContextKey).(*Tenant)
        if !ok || t == nil {
            return
        }
        // 通过反射设置 TenantID 字段
        field := tx.Statement.Schema.LookUpField("TenantID")
        if field != nil {
            _ = field.Set(tx.Statement.Context, tx.Statement.ReflectValue, t.ID)
        }
    })
}
```

### 3.3 在路由中使用

```go
// cmd/server/main.go 中注册中间件（改动示意）
func setupRoutes(r *gin.Engine, db *gorm.DB, cfg *config.Config) {
    // 全局中间件
    r.Use(gin.Recovery())
    r.Use(middleware.RequestID())
    r.Use(middleware.Logger())
    r.Use(middleware.CORS())

    // 平台级路由（无需租户解析）
    platform := r.Group("/api/v1/platform")
    platform.Use(middleware.Auth(cfg.JWT.Secret))
    platform.Use(middleware.PlatformAdminBypass())

    // 租户级路由（需要租户解析）
    tenanted := r.Group("")
    tenanted.Use(middleware.TenantMiddleware(db, cfg.Platform.Domain))

    v1 := tenanted.Group("/api/v1")
    // ... 所有租户级路由注册在此
}
```

---

## 4. Caddy 集成与自定义域名

### 4.1 Caddy 配置

```
# /etc/caddy/Caddyfile

{
    # 全局设置
    admin :2019
    email admin@platform.com

    # 按需 TLS：允许任意域名请求证书
    on_demand_tls {
        ask http://127.0.0.1:8080/internal/domain-check
        interval 5m
        burst 10
    }
}

# 平台主域名
*.platform.com, platform.com {
    tls {
        dns cloudflare {env.CF_API_TOKEN}
    }

    # 静态资源
    @static path /static/* /assets/* /favicon.ico /robots.txt
    handle @static {
        root * /var/www/platform/public
        file_server
    }

    # API 反向代理
    handle {
        reverse_proxy 127.0.0.1:8080 {
            header_up X-Real-IP {remote_host}
            header_up X-Forwarded-Proto {scheme}
            header_up X-Forwarded-Host {host}
        }
    }
}

# 自定义域名 — 按需 TLS 自动签发证书
:443 {
    tls {
        on_demand
    }

    reverse_proxy 127.0.0.1:8080 {
        header_up X-Real-IP {remote_host}
        header_up X-Forwarded-Proto {scheme}
        header_up X-Forwarded-Host {host}
    }
}
```

### 4.2 域名验证流程

```
创作者添加自定义域名的完整流程:

 ┌──────────┐       ┌──────────┐       ┌──────────┐       ┌──────────┐
 │ Creator  │       │  Go API  │       │  DNS     │       │  Caddy   │
 │ Frontend │       │  Server  │       │ Provider │       │ Admin API│
 └────┬─────┘       └────┬─────┘       └────┬─────┘       └────┬─────┘
      │                  │                   │                  │
      │ POST /domain     │                   │                  │
      │ {domain:"x.com"} │                   │                  │
      ├─────────────────>│                   │                  │
      │                  │                   │                  │
      │ 返回验证记录       │                   │                  │
      │ TXT: _verify.x.com                   │                  │
      │ → "cms-verify=abc123"                │                  │
      │ CNAME: x.com                         │                  │
      │ → tenant-slug.platform.com           │                  │
      │<─────────────────│                   │                  │
      │                  │                   │                  │
      │ 创作者配置 DNS    │                   │                  │
      ├──────────────────────────────────────>│                  │
      │                  │                   │                  │
      │                  │ 定时轮询 DNS 验证   │                  │
      │                  │ (每 30s，最多 72h)  │                  │
      │                  ├──────────────────>│                  │
      │                  │   TXT 记录匹配 ✓   │                  │
      │                  │<──────────────────│                  │
      │                  │                   │                  │
      │                  │ CNAME 验证 ✓       │                  │
      │                  │<──────────────────│                  │
      │                  │                   │                  │
      │                  │ 更新 tenant_domains                  │
      │                  │ verified_at=NOW()                    │
      │                  │ ssl_status='provisioning'            │
      │                  │                   │                  │
      │                  │ POST /load        │                  │
      │                  │ (触发按需证书签发)  │                  │
      │                  ├─────────────────────────────────────>│
      │                  │                   │     证书签发完成   │
      │                  │<─────────────────────────────────────│
      │                  │                   │                  │
      │                  │ ssl_status='active'│                  │
      │                  │                   │                  │
      │  域名绑定成功通知  │                   │                  │
      │<─────────────────│                   │                  │
```

### 4.3 内部域名验证端点

```go
// internal/domain/handler.go
package domain

import (
    "net/http"

    "github.com/gin-gonic/gin"
    "gorm.io/gorm"
)

type DomainCheckHandler struct {
    db *gorm.DB
}

// DomainCheck 供 Caddy on_demand_tls 的 ask 端点调用
// Caddy 在收到未知域名的 TLS 握手时会请求此接口
// 返回 200 = 允许签发证书，其他 = 拒绝
func (h *DomainCheckHandler) DomainCheck(c *gin.Context) {
    domain := c.Query("domain")
    if domain == "" {
        c.Status(http.StatusBadRequest)
        return
    }

    var td TenantDomain
    err := h.db.Where("domain = ? AND verified_at IS NOT NULL", domain).
        First(&td).Error

    if err != nil {
        c.Status(http.StatusNotFound) // 拒绝：域名未验证
        return
    }

    c.Status(http.StatusOK) // 允许：签发证书
}

// VerifyDomain 验证 DNS 记录
func (h *DomainCheckHandler) VerifyDomain(c *gin.Context) {
    // DNS TXT 记录验证逻辑
    domain := c.Param("domain")

    // 查询 TXT 记录
    expectedValue := generateVerifyToken(domain)
    txtRecords, err := lookupTXT("_verify." + domain)
    if err != nil {
        c.JSON(http.StatusOK, gin.H{"verified": false, "reason": "DNS 查询失败"})
        return
    }

    verified := false
    for _, txt := range txtRecords {
        if txt == "cms-verify="+expectedValue {
            verified = true
            break
        }
    }

    if !verified {
        c.JSON(http.StatusOK, gin.H{"verified": false, "reason": "TXT 记录不匹配"})
        return
    }

    // 更新数据库
    h.db.Model(&TenantDomain{}).
        Where("domain = ?", domain).
        Updates(map[string]interface{}{
            "verified_at": gorm.Expr("NOW()"),
            "ssl_status":  "provisioning",
        })

    // 触发 Caddy 加载新域名（按需 TLS 会在首次请求时自动签发）
    c.JSON(http.StatusOK, gin.H{"verified": true})
}
```

---

## 5. 内容加密与水印系统

### 5.1 首尾移除策略

加密时，先将文件首尾各移除一段字节，分别存储。这样即使加密密文泄露，没有首尾字节也无法恢复原始文件。

```
原始文件结构:
┌─────────┬────────────────────────────────────────┬─────────┐
│  HEAD   │              BODY                      │  TAIL   │
│ N bytes │                                        │ M bytes │
└─────────┴────────────────────────────────────────┴─────────┘

存储方案:
HEAD → 数据库（encrypted_assets.head_bytes 记录大小，实际 bytes 存密钥管理服务）
BODY → AES-256-GCM 加密 → S3/IPFS
TAIL → 数据库（同 HEAD）
```

**各类型内容的首尾字节配置：**

| 内容类型 | HEAD 字节 | TAIL 字节 | 说明 |
|---------|-----------|-----------|------|
| image/jpeg | 256 | 128 | 移除 SOI 标记 + EXIF 头，以及 EOI 标记 |
| image/png | 512 | 64 | 移除 PNG 签名 + IHDR 块 |
| video/mp4 | 4096 | 2048 | 移除 ftyp + moov atom 头部 |
| audio/mpeg | 512 | 128 | 移除 ID3 标签头 |
| text/markdown | 128 | 64 | 移除文章开头和结尾 |
| application/pdf | 1024 | 512 | 移除 PDF 头部和 xref 表 |

### 5.2 加密流程

```
                    创作者上传原始文件
                          │
                          ▼
                ┌──────────────────┐
                │ 计算 SHA-256 哈希 │
                │ (original_hash)  │
                └────────┬─────────┘
                         │
                         ▼
                ┌──────────────────┐
                │ 提取水印信息      │
                │ (tenant_id +     │
                │  asset_uuid +    │
                │  timestamp)      │
                └────────┬─────────┘
                         │
                         ▼
                ┌──────────────────┐
                │ 应用水印          │──── 详见 5.4
                └────────┬─────────┘
                         │
                         ▼
                ┌──────────────────┐
                │ 首尾分离          │
                │ HEAD = file[:N]  │
                │ TAIL = file[-M:] │
                │ BODY = file[N:-M]│
                └────────┬─────────┘
                         │
              ┌──────────┼──────────┐
              ▼          ▼          ▼
         ┌────────┐ ┌────────┐ ┌────────┐
         │ HEAD   │ │ BODY   │ │ TAIL   │
         │→ KMS   │ │→加密   │ │→ KMS   │
         │ 安全    │ │AES-256 │ │ 安全    │
         │ 存储    │ │-GCM    │ │ 存储    │
         └────────┘ └───┬────┘ └────────┘
                        │
                        ▼
              ┌──────────────────┐
              │ 上传加密后 BODY   │
              │ → S3 或 IPFS     │
              └──────────────────┘
                        │
                        ▼
              ┌──────────────────┐
              │ 写入 encrypted_  │
              │ assets 记录       │
              └──────────────────┘
```

### 5.3 解密流程

```
                  订阅者请求付费内容
                         │
                         ▼
               ┌──────────────────┐
               │ 验证订阅权限      │
               │ (tier/购买记录)   │
               └────────┬─────────┘
                        │ 权限验证通过
                        ▼
               ┌──────────────────┐
               │ 生成临时解密令牌   │
               │ (JWT, 5min TTL,  │
               │  绑定 device_fp) │
               └────────┬─────────┘
                        │
                        ▼
               ┌──────────────────┐
               │ 返回加密信封      │
               │ {                │
               │   token,         │
               │   encrypted_url, │
               │   head_b64,      │
               │   tail_b64,      │
               │   algo,          │
               │   key_hint       │
               │ }                │
               └────────┬─────────┘
                        │
          ┌─────────────┼─────────────┐
          ▼             ▼             ▼
    ┌──────────┐  ┌──────────┐  ┌──────────┐
    │ WASM     │  │ CDN/S3   │  │ WASM     │
    │ 接收     │  │ 下载加密  │  │ 密钥     │
    │ HEAD+TAIL│  │ BODY     │  │ 派生     │
    └─────┬────┘  └─────┬────┘  └─────┬────┘
          │             │             │
          └─────────────┼─────────────┘
                        │
                        ▼
               ┌──────────────────┐
               │ WASM 内存中      │
               │ 组装 HEAD+BODY+  │
               │ TAIL → 解密      │
               │ → 渲染到 Canvas  │
               └──────────────────┘
```

### 5.4 水印策略

**文本内容 — 不可见 Unicode 水印：**

```go
// 在文本中插入零宽字符编码的水印信息
func EmbedTextWatermark(text string, watermarkData string) string {
    // 将水印数据编码为零宽字符序列
    // U+200B (零宽空格) = 0
    // U+200C (零宽非连接符) = 1
    // U+200D (零宽连接符) = 分隔符
    encoded := ""
    for _, b := range []byte(watermarkData) {
        for i := 7; i >= 0; i-- {
            if (b>>uint(i))&1 == 1 {
                encoded += "\u200C" // 1
            } else {
                encoded += "\u200B" // 0
            }
        }
        encoded += "\u200D" // 字节分隔符
    }

    // 在文本的每个段落末尾插入
    paragraphs := strings.Split(text, "\n\n")
    for i := range paragraphs {
        if i > 0 && i%3 == 0 { // 每 3 个段落插入一次
            paragraphs[i] = encoded + paragraphs[i]
        }
    }
    return strings.Join(paragraphs, "\n\n")
}
```

**图片 — 可见水印叠加 + DCT 域隐写：**

```go
type ImageWatermarker struct {
    VisibleText   string  // 可见文字水印，如 "仅供 user@example.com 使用"
    Opacity       float64 // 可见水印透明度 0.1~0.3
    DCTPayload    []byte  // DCT 域隐写载荷（用户 ID + 时间戳）
    DCTStrength   float64 // 隐写强度 0.01~0.05
}

// 可见水印：对角线半透明文字
// DCT 水印：修改 JPEG DCT 系数的最低有效位，不影响视觉质量
```

**视频 — 帧级水印：**

```
每隔 N 帧（N=30，即约每秒一次）：
1. 在帧的边缘区域叠加 1px 半透明像素序列，编码用户信息
2. 修改帧的 YUV 色度通道低位，嵌入时间戳
3. 水印信息包含：tenant_id + subscriber_id + timestamp + sequence
```

---

## 6. WASM 解密与渲染架构

### 6.1 WASM 模块结构

```
wasm-modules/
├── pkg/
│   ├── decryptor/          # 核心解密模块
│   │   ├── aes_gcm.rs      # AES-256-GCM 实现
│   │   ├── key_derive.rs   # 密钥派生 (HKDF-SHA256)
│   │   ├── envelope.rs     # 加密信封解析
│   │   └── lib.rs
│   │
│   ├── image_renderer/     # 图片渲染模块
│   │   ├── decoder.rs      # JPEG/PNG/WebP 解码
│   │   ├── canvas.rs       # Canvas 2D 渲染
│   │   └── lib.rs
│   │
│   ├── video_player/       # 视频播放模块
│   │   ├── demuxer.rs      # MP4 解封装
│   │   ├── decoder.rs      # H.264/VP9 软解码
│   │   ├── renderer.rs     # WebGL 渲染
│   │   └── lib.rs
│   │
│   └── text_renderer/      # 文本渲染模块
│       ├── markdown.rs     # Markdown → 渲染指令
│       ├── canvas_text.rs  # Canvas 文字排版
│       └── lib.rs
│
├── js/
│   ├── loader.js           # WASM 模块加载器
│   ├── auth.js             # 认证 + 令牌管理
│   ├── fingerprint.js      # 设备指纹采集
│   └── anti_debug.js       # 反调试保护
│
└── Cargo.toml
```

**WASM 导出接口：**

```rust
// decryptor/lib.rs
use wasm_bindgen::prelude::*;

#[wasm_bindgen]
pub struct Decryptor {
    key_material: Vec<u8>,
    device_fp: String,
}

#[wasm_bindgen]
impl Decryptor {
    /// 初始化解密器，传入临时令牌和设备指纹
    #[wasm_bindgen(constructor)]
    pub fn new(token: &str, device_fingerprint: &str) -> Result<Decryptor, JsValue> {
        // 从令牌中派生密钥材料
        let key_material = derive_key_from_token(token, device_fingerprint)?;
        Ok(Decryptor {
            key_material,
            device_fp: device_fingerprint.to_string(),
        })
    }

    /// 解密加密信封，返回明文字节
    /// head/tail 在信封中以 base64 传入，body 为加密字节流
    pub fn decrypt_envelope(
        &self,
        head_b64: &str,
        encrypted_body: &[u8],
        tail_b64: &str,
        nonce: &[u8],
    ) -> Result<Vec<u8>, JsValue> {
        let head = base64_decode(head_b64)?;
        let tail = base64_decode(tail_b64)?;

        // AES-256-GCM 解密 body
        let body = aes_gcm_decrypt(&self.key_material, nonce, encrypted_body)?;

        // 组装完整文件: HEAD + BODY + TAIL
        let mut result = Vec::with_capacity(head.len() + body.len() + tail.len());
        result.extend_from_slice(&head);
        result.extend_from_slice(&body);
        result.extend_from_slice(&tail);

        Ok(result)
    }

    /// 解密并直接渲染图片到 Canvas
    pub fn decrypt_and_render_image(
        &self,
        envelope_json: &str,
        canvas_id: &str,
    ) -> Result<(), JsValue> {
        let envelope: EncryptionEnvelope = serde_json::from_str(envelope_json)
            .map_err(|e| JsValue::from_str(&e.to_string()))?;

        let plaintext = self.decrypt_envelope(
            &envelope.head_b64,
            &envelope.encrypted_body,
            &envelope.tail_b64,
            &envelope.nonce,
        )?;

        // 解码图片并渲染到 Canvas（不暴露 DOM 可访问的 img src）
        render_to_canvas(&plaintext, canvas_id)?;
        Ok(())
    }
}
```

### 6.2 时序图

```
 Browser                    API Server              CDN/S3              KMS
    │                          │                      │                  │
    │ 1. 请求付费内容           │                      │                  │
    │ GET /api/v1/content/:id  │                      │                  │
    │ + Auth Token             │                      │                  │
    ├─────────────────────────>│                      │                  │
    │                          │                      │                  │
    │                          │ 2. 验证订阅权限       │                  │
    │                          │    查询 subscriptions │                  │
    │                          │    + content_pricing  │                  │
    │                          │                      │                  │
    │                          │ 3. 获取解密密钥信息    │                  │
    │                          ├──────────────────────────────────────────>│
    │                          │            密钥材料 + HEAD/TAIL bytes     │
    │                          │<──────────────────────────────────────────│
    │                          │                      │                  │
    │ 4. 返回加密信封           │                      │                  │
    │ {                        │                      │                  │
    │   decrypt_token (5min),  │                      │                  │
    │   encrypted_body_url,    │                      │                  │
    │   head_b64, tail_b64,    │                      │                  │
    │   nonce, algo            │                      │                  │
    │ }                        │                      │                  │
    │<─────────────────────────│                      │                  │
    │                          │                      │                  │
    │ 5. 加载 WASM 模块        │                      │                  │
    │ (首次加载，后续缓存)      │                      │                  │
    │                          │                      │                  │
    │ 6. 下载加密 BODY          │                      │                  │
    │ GET encrypted_body_url   │                      │                  │
    ├─────────────────────────────────────────────────>│                  │
    │           加密字节流       │                      │                  │
    │<─────────────────────────────────────────────────│                  │
    │                          │                      │                  │
    │ 7. WASM 内存中解密       │                      │                  │
    │    HEAD + decrypt(BODY)  │                      │                  │
    │    + TAIL → 明文         │                      │                  │
    │                          │                      │                  │
    │ 8. 渲染到 Canvas / WebGL │                      │                  │
    │    (明文从不进入 DOM)     │                      │                  │
    │                          │                      │                  │
    │ 9. 清除 WASM 内存        │                      │                  │
    │    中的密钥材料           │                      │                  │
```

### 6.3 安全措施

| 措施 | 实现方式 | 目的 |
|------|---------|------|
| WASM 内存隔离 | 线性内存空间，不可被 JS 直接读取 | 防止密钥/明文泄露到 JS 上下文 |
| Canvas 跨域保护 | 设置 `crossOrigin` 属性，污染 Canvas | 防止 `toDataURL()` / `toBlob()` 截取 |
| 禁止 DOM 明文 | 文本通过 Canvas 渲染，不使用 `innerHTML` | 防止 DOM 检查器复制内容 |
| 密钥轮换 | 每次请求生成临时令牌 (5min TTL)，密钥从令牌+设备指纹派生 | 即使令牌泄露，换设备无法解密 |
| 设备指纹 | Canvas 指纹 + WebGL 渲染器 + 时区 + 语言 + 屏幕参数 | 绑定密钥到特定设备 |
| 反调试 | 检测 DevTools 开启、`debugger` 断点陷阱、性能计时检测 | 增加逆向工程难度 |
| 流式解密 | 分块解密，每块解密后立即渲染并清除 | 限制内存中同时存在的明文量 |
| CSP 策略 | `Content-Security-Policy: script-src 'self' 'wasm-unsafe-eval'` | 阻止外部脚本注入 |

---

## 7. 存储架构

### 7.1 StorageBackend 接口

```go
package storage

import (
    "context"
    "io"
)

// StorageBackend 统一存储后端接口
type StorageBackend interface {
    // Put 上传文件，返回存储路径/标识符
    Put(ctx context.Context, key string, reader io.Reader, size int64, contentType string) (string, error)

    // Get 获取文件内容
    Get(ctx context.Context, key string) (io.ReadCloser, error)

    // Delete 删除文件
    Delete(ctx context.Context, key string) error

    // URL 生成访问 URL（支持预签名）
    URL(ctx context.Context, key string, expiry int64) (string, error)

    // Exists 检查文件是否存在
    Exists(ctx context.Context, key string) (bool, error)

    // Type 返回后端类型标识
    Type() string
}

// S3Backend S3 兼容存储实现
type S3Backend struct {
    client   *s3.Client
    bucket   string
    prefix   string
    cdnURL   string
}

func (s *S3Backend) Type() string { return "s3" }

func (s *S3Backend) Put(ctx context.Context, key string, reader io.Reader, size int64, contentType string) (string, error) {
    fullKey := s.prefix + "/" + key
    _, err := s.client.PutObject(ctx, &s3.PutObjectInput{
        Bucket:      &s.bucket,
        Key:         &fullKey,
        Body:        reader,
        ContentType: &contentType,
    })
    if err != nil {
        return "", err
    }
    return fullKey, nil
}

// IPFSBackend IPFS 存储实现
type IPFSBackend struct {
    apiURL    string   // IPFS HTTP API 地址
    gatewayURL string  // IPFS 网关地址
    pinning   bool     // 是否启用 pinning
}

func (i *IPFSBackend) Type() string { return "ipfs" }

func (i *IPFSBackend) Put(ctx context.Context, key string, reader io.Reader, size int64, contentType string) (string, error) {
    // 上传到 IPFS，返回 CID
    cid, err := i.addToIPFS(ctx, reader)
    if err != nil {
        return "", err
    }

    // Pin 文件防止 GC
    if i.pinning {
        if err := i.pinCID(ctx, cid); err != nil {
            return "", err
        }
    }

    return cid, nil
}

func (i *IPFSBackend) URL(ctx context.Context, key string, expiry int64) (string, error) {
    // key 即为 CID
    return i.gatewayURL + "/ipfs/" + key, nil
}

// LocalBackend 本地文件系统存储（开发环境）
type LocalBackend struct {
    basePath string
    baseURL  string
}

func (l *LocalBackend) Type() string { return "local" }

// StorageRouter 根据策略路由到不同后端
type StorageRouter struct {
    backends map[string]StorageBackend
    strategy StorageStrategy
}

type StorageStrategy interface {
    // SelectBackend 根据内容类型和定价策略选择存储后端
    SelectBackend(assetType string, pricingType string, fileSize int64) string
}
```

### 7.2 存储策略

```
┌──────────────┬──────────────┬──────────────┬───────────────────────────┐
│  内容类型     │   定价类型    │  存储后端     │  说明                     │
├──────────────┼──────────────┼──────────────┼───────────────────────────┤
│  free        │  free        │  S3 + CDN    │  公开访问，CDN 加速        │
│  free        │  ad_supported│  S3 + CDN    │  公开但插广告              │
│  image       │  pay/sub     │  S3 加密      │  加密存储，预签名 URL 访问 │
│  video       │  pay/sub     │  S3 加密      │  分块加密，HLS 兼容        │
│  audio       │  pay/sub     │  S3 加密      │  加密存储                 │
│  text        │  pay/sub     │  S3 加密      │  Markdown 块级加密        │
│  any         │  any(永久)   │  IPFS + S3   │  双重存储，IPFS 提供不可变性│
│  thumbnail   │  any         │  S3 + CDN    │  缩略图始终公开可访问      │
└──────────────┴──────────────┴──────────────┴───────────────────────────┘
```

### 7.3 IPFS 集成

```go
// IPFS 集成服务
type IPFSService struct {
    backend  *IPFSBackend
    s3Backup *S3Backend  // S3 作为备份/热缓存
    db       *gorm.DB
}

// PinAndVerify 上传到 IPFS 并验证 CID
func (s *IPFSService) PinAndVerify(ctx context.Context, data io.Reader, expectedHash string) (string, error) {
    // 1. 上传到 IPFS
    buf, _ := io.ReadAll(data)
    cid, err := s.backend.Put(ctx, "", bytes.NewReader(buf), int64(len(buf)), "")
    if err != nil {
        return "", fmt.Errorf("IPFS upload failed: %w", err)
    }

    // 2. 验证 CID（IPFS CID 本身就是内容哈希）
    // CIDv1 使用 SHA-256，可直接与预计算哈希对比

    // 3. 同时上传到 S3 作为热缓存
    _, _ = s.s3Backup.Put(ctx, "ipfs-cache/"+cid, bytes.NewReader(buf), int64(len(buf)), "")

    // 4. 通过第三方 pinning 服务（Pinata/Infura）确保持久化
    go s.remotePinning(cid)

    return cid, nil
}

// ResolveContent 获取内容，优先 S3 缓存，回退 IPFS 网关
func (s *IPFSService) ResolveContent(ctx context.Context, cid string) (io.ReadCloser, error) {
    // 优先从 S3 缓存读取（低延迟）
    reader, err := s.s3Backup.Get(ctx, "ipfs-cache/"+cid)
    if err == nil {
        return reader, nil
    }

    // 回退到 IPFS 网关
    return s.backend.Get(ctx, cid)
}
```

---

## 8. 订阅上链

### 8.1 链上数据结构

```solidity
// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

contract CreatorSubscriptions {

    struct SubscriptionRecord {
        bytes32 tenantId;       // 租户标识 (keccak256 of uuid)
        address subscriber;     // 订阅者钱包地址
        bytes32 planId;         // 订阅方案标识
        uint256 amount;         // 支付金额 (最小单位，如分)
        string  currency;       // 货币代码
        uint256 startTime;      // 订阅开始时间
        uint256 endTime;        // 订阅结束时间
        bytes32 paymentRef;     // 链下支付单号哈希
    }

    struct ContentPurchase {
        bytes32 tenantId;       // 租户标识
        address buyer;          // 购买者钱包地址
        bytes32 contentId;      // 内容标识 (keccak256 of uuid)
        uint256 amount;         // 支付金额
        string  currency;       // 货币代码
        uint256 timestamp;      // 购买时间
        bytes32 contentHash;    // 内容哈希（用于证明内容存在性）
    }

    // 事件
    event SubscriptionCreated(
        bytes32 indexed tenantId,
        address indexed subscriber,
        bytes32 planId,
        uint256 startTime,
        uint256 endTime
    );

    event ContentPurchased(
        bytes32 indexed tenantId,
        address indexed buyer,
        bytes32 indexed contentId,
        uint256 amount
    );

    // 存储
    mapping(bytes32 => SubscriptionRecord[]) public tenantSubscriptions;
    mapping(bytes32 => ContentPurchase[]) public tenantPurchases;

    // 仅平台合约可调用
    address public platform;
    modifier onlyPlatform() {
        require(msg.sender == platform, "only platform");
        _;
    }

    function recordSubscription(SubscriptionRecord calldata record) external onlyPlatform {
        tenantSubscriptions[record.tenantId].push(record);
        emit SubscriptionCreated(
            record.tenantId,
            record.subscriber,
            record.planId,
            record.startTime,
            record.endTime
        );
    }

    function recordPurchase(ContentPurchase calldata purchase) external onlyPlatform {
        tenantPurchases[purchase.tenantId].push(purchase);
        emit ContentPurchased(
            purchase.tenantId,
            purchase.buyer,
            purchase.contentId,
            purchase.amount
        );
    }

    // 查询：验证某用户是否有某租户的有效订阅
    function hasActiveSubscription(
        bytes32 tenantId,
        address subscriber
    ) external view returns (bool) {
        SubscriptionRecord[] storage subs = tenantSubscriptions[tenantId];
        for (uint i = subs.length; i > 0; i--) {
            if (subs[i-1].subscriber == subscriber &&
                subs[i-1].endTime > block.timestamp) {
                return true;
            }
        }
        return false;
    }
}
```

### 8.2 集成方案：链下支付 + 异步上链

```
支付成功 → 本地数据库确认 → 异步上链（不阻塞用户体验）

┌──────────┐    ┌──────────┐    ┌──────────┐    ┌──────────┐
│ 用户支付  │    │ 支付网关  │    │  Go API  │    │ 区块链    │
│          │    │ (Stripe  │    │          │    │ (Polygon  │
│          │    │  等)     │    │          │    │  L2)     │
└────┬─────┘    └────┬─────┘    └────┬─────┘    └────┬─────┘
     │               │              │                │
     │ 1. 发起支付    │              │                │
     ├──────────────>│              │                │
     │               │              │                │
     │               │ 2. Webhook   │                │
     │               ├─────────────>│                │
     │               │              │                │
     │               │    3. 创建订阅记录              │
     │               │    orders.status='paid'        │
     │               │    subscriptions.status='active'│
     │               │              │                │
     │ 4. 即时生效    │              │                │
     │<──────────────────────────────│                │
     │  (订阅立即可用)               │                │
     │               │              │                │
     │               │              │ 5. 异步队列     │
     │               │              │ 写入上链任务    │
     │               │              │                │
     │               │              │ 6. Worker 执行  │
     │               │              ├───────────────>│
     │               │              │   交易提交      │
     │               │              │                │
     │               │              │ 7. 监听确认     │
     │               │              │<───────────────│
     │               │              │  tx confirmed  │
     │               │              │                │
     │               │   8. 更新 blockchain_records   │
     │               │      status='confirmed'        │
     │               │      tx_hash, block_number     │
```

**Go 端上链服务：**

```go
package blockchain

import (
    "context"
    "math/big"

    "github.com/ethereum/go-ethereum/ethclient"
)

type ChainRecorder struct {
    client       *ethclient.Client
    contractAddr string
    privateKey   string // 平台签名密钥，从 KMS 获取
    chainID      *big.Int
    db           *gorm.DB
}

// RecordSubscriptionAsync 异步将订阅记录上链
func (cr *ChainRecorder) RecordSubscriptionAsync(record *BlockchainRecord) {
    // 写入队列（Redis Stream / RabbitMQ）
    cr.enqueue("blockchain:subscription", record)
}

// Worker 消费队列，执行上链
func (cr *ChainRecorder) ProcessQueue(ctx context.Context) {
    for {
        record := cr.dequeue("blockchain:subscription")
        if record == nil {
            continue
        }

        // 构造交易
        tx, err := cr.buildSubscriptionTx(record)
        if err != nil {
            record.Status = "failed"
            record.Metadata = jsonEncode(map[string]string{"error": err.Error()})
            cr.db.Save(record)
            continue
        }

        // 发送交易
        err = cr.client.SendTransaction(ctx, tx)
        if err != nil {
            record.Status = "failed"
            cr.db.Save(record)
            continue
        }

        record.TxHash = tx.Hash().Hex()
        record.Status = "submitted"
        cr.db.Save(record)

        // 等待确认（独立 goroutine）
        go cr.waitForConfirmation(ctx, record)
    }
}
```

---

## 9. 广告系统

### 9.1 广告插槽类型

```
┌──────────────────────────────────────────────────────────┐
│                    页面布局                                │
│                                                           │
│  ┌──────────────────────────────────────────────────┐    │
│  │           [BANNER] header_banner                  │    │
│  └──────────────────────────────────────────────────┘    │
│                                                           │
│  ┌──────────────────────────────────────────────────┐    │
│  │  文章正文段落 1                                    │    │
│  │  文章正文段落 2                                    │    │
│  │  文章正文段落 3                                    │    │
│  ├──────────────────────────────────────────────────┤    │
│  │           [INLINE] inline_after_p3                │    │
│  ├──────────────────────────────────────────────────┤    │
│  │  文章正文段落 4                                    │    │
│  │  文章正文段落 5                                    │    │
│  │  文章正文段落 6                                    │    │
│  ├──────────────────────────────────────────────────┤    │
│  │           [INLINE] inline_after_p6                │    │
│  ├──────────────────────────────────────────────────┤    │
│  │  ...更多段落...                                   │    │
│  └──────────────────────────────────────────────────┘    │
│                                                           │
│  ┌──────────────────────────────────────────────────┐    │
│  │           [NATIVE] native_recommendation          │    │
│  │  推荐内容卡片（与站点风格一致）                     │    │
│  └──────────────────────────────────────────────────┘    │
│                                                           │
│  ┌ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ┐    │
│  │ [INTERSTITIAL] 翻页/加载时全屏广告（可关闭）       │    │
│  └ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ┘    │
└──────────────────────────────────────────────────────────┘
```

| 插槽类型 | 标识前缀 | 位置 | 尺寸 |
|---------|---------|------|------|
| Banner | `header_banner`, `footer_banner` | 页首/页尾 | 728x90, 320x50(移动端) |
| Inline | `inline_after_pN` | 文章段落之间 | 自适应宽度 |
| Interstitial | `interstitial_page`, `interstitial_load` | 翻页/加载时全屏 | 全屏覆盖 |
| Native | `native_recommendation`, `native_sidebar` | 推荐区/侧栏 | 与站点风格一致 |

### 9.2 广告提供商集成

```go
package ad

// AdProvider 广告提供商接口
type AdProvider interface {
    // RenderSlot 生成广告 HTML 代码
    RenderSlot(slot *AdSlot, ctx *AdContext) (string, error)

    // TrackImpression 记录展示
    TrackImpression(slotID string, ctx *AdContext) error

    // TrackClick 记录点击
    TrackClick(slotID string, ctx *AdContext) error
}

// AdSenseProvider Google AdSense 集成
type AdSenseProvider struct {
    PublisherID string // ca-pub-xxxxx
}

func (p *AdSenseProvider) RenderSlot(slot *AdSlot, ctx *AdContext) (string, error) {
    return fmt.Sprintf(`<ins class="adsbygoogle"
        style="display:block"
        data-ad-client="%s"
        data-ad-slot="%s"
        data-ad-format="auto"
        data-full-width-responsive="true"></ins>
    <script>(adsbygoogle = window.adsbygoogle || []).push({});</script>`,
        p.PublisherID, slot.ExternalSlotID), nil
}

// CustomAdProvider 自定义广告（创作者自行管理）
type CustomAdProvider struct{}

func (p *CustomAdProvider) RenderSlot(slot *AdSlot, ctx *AdContext) (string, error) {
    config := slot.Config
    // config 中包含创作者自定义的 HTML/图片/链接
    return fmt.Sprintf(`<div class="custom-ad" data-slot="%s">
        <a href="%s" target="_blank" rel="sponsored nofollow">
            <img src="%s" alt="%s" />
        </a>
    </div>`, slot.SlotName, config.ClickURL, config.ImageURL, config.AltText), nil
}

// PlatformAdProvider 平台广告网络
type PlatformAdProvider struct {
    apiEndpoint string
}

func (p *PlatformAdProvider) RenderSlot(slot *AdSlot, ctx *AdContext) (string, error) {
    // 从平台广告服务获取匹配的广告
    ad, err := p.fetchAd(slot, ctx)
    if err != nil {
        return "", err
    }
    return ad.HTML, nil
}
```

### 9.3 广告注入 Markdown 渲染

在现有模板引擎的 Markdown 渲染流水线中注入广告：

```go
package render

import (
    "fmt"
    "strings"
)

// AdInjector 在 Markdown 渲染后的 HTML 中注入广告
type AdInjector struct {
    adService *ad.AdService
}

// InjectAds 在渲染后的 HTML 中插入广告
func (ai *AdInjector) InjectAds(
    html string,
    tenantID uint64,
    contentPricing *ContentPricing,
) (string, error) {
    if !contentPricing.AdEnabled {
        return html, nil
    }

    // 获取该租户配置的广告插槽
    slots, err := ai.adService.GetActiveSlots(tenantID)
    if err != nil {
        return html, err
    }

    // 按段落分割 HTML
    paragraphs := strings.Split(html, "</p>")
    var result strings.Builder

    for i, p := range paragraphs {
        result.WriteString(p)
        if i < len(paragraphs)-1 {
            result.WriteString("</p>")
        }

        // 检查是否有配置在此段落后插入的广告
        slotName := fmt.Sprintf("inline_after_p%d", i+1)
        if slot, ok := findSlot(slots, slotName); ok {
            adHTML, err := ai.adService.RenderSlot(slot, &ad.AdContext{
                TenantID:  tenantID,
                ContentID: contentPricing.ContentID,
                Position:  i + 1,
            })
            if err == nil {
                result.WriteString(adHTML)
            }
        }
    }

    // 注入 header/footer banner
    if slot, ok := findSlot(slots, "header_banner"); ok {
        headerAd, _ := ai.adService.RenderSlot(slot, nil)
        return headerAd + result.String(), nil
    }

    return result.String(), nil
}

// InjectAdsByConfig 根据 content_pricing.ad_slots JSON 配置注入
// ad_slots 示例: [{"after_paragraph": 3, "slot": "inline_1"}, {"after_paragraph": 6, "slot": "inline_2"}]
func (ai *AdInjector) InjectAdsByConfig(html string, adSlots []AdSlotConfig, tenantID uint64) string {
    paragraphs := splitParagraphs(html)

    for _, slotCfg := range adSlots {
        if slotCfg.AfterParagraph > 0 && slotCfg.AfterParagraph <= len(paragraphs) {
            adHTML, err := ai.adService.RenderSlotByName(tenantID, slotCfg.Slot)
            if err == nil {
                // 在指定段落后插入广告
                idx := slotCfg.AfterParagraph
                paragraphs = append(paragraphs[:idx+1], paragraphs[idx:]...)
                paragraphs[idx] = adHTML
            }
        }
    }

    return strings.Join(paragraphs, "\n")
}
```

---

## 10. 实施路线图

### Phase 1: 多租户基础（第 1-3 周）

| 任务 | 交付物 | 优先级 |
|------|--------|--------|
| 设计并创建 `tenants` 表 | DDL + GORM Model | P0 |
| 现有表添加 `tenant_id` 列 | 数据库迁移脚本 | P0 |
| 实现 TenantMiddleware | 租户解析中间件 | P0 |
| 实现 GORM 租户作用域 | `ScopeByTenant` + Callback | P0 |
| 创建 `tenant_user_roles` 表 | 多租户角色体系 | P0 |
| Config 结构扩展 | `PlatformConfig` 新增字段 | P1 |
| 租户 CRUD API | `/api/v1/tenant/*` 端点 | P1 |
| 默认租户迁移工具 | 将现有数据关联到默认租户 | P1 |

### Phase 2: 自定义域名 + Caddy（第 4-5 周）

| 任务 | 交付物 | 优先级 |
|------|--------|--------|
| 创建 `tenant_domains` 表 | DDL + Model | P0 |
| Caddy on_demand_tls 配置 | Caddyfile + 部署脚本 | P0 |
| 域名验证服务（DNS TXT/CNAME） | `DomainService` | P0 |
| `/internal/domain-check` 端点 | Caddy ask 回调 | P0 |
| 域名管理 API | CRUD + 验证状态查询 | P1 |
| 自动 SSL 证书签发集成 | Caddy Admin API 调用 | P1 |

### Phase 3: 订阅方案 + 内容定价（第 6-8 周）

| 任务 | 交付物 | 优先级 |
|------|--------|--------|
| 创建 `subscription_plans` 表 | DDL + Model | P0 |
| 创建 `content_pricing` 表 | DDL + Model | P0 |
| 创建 `tenant_payment_configs` 表 | 支付配置管理 | P0 |
| 订阅方案 CRUD API | 创作者自定义订阅方案 | P0 |
| 内容定价 API | 单篇/订阅/免费/广告模式 | P0 |
| 支付集成（Stripe） | 支付流程 + Webhook | P1 |
| 内容访问权限中间件 | 根据订阅等级控制访问 | P0 |

### Phase 4: 内容加密 + 水印（第 9-12 周）

| 任务 | 交付物 | 优先级 |
|------|--------|--------|
| 创建 `encrypted_assets` 表 | DDL + Model | P0 |
| 首尾移除加密服务 | `EncryptionService` | P0 |
| 密钥管理服务集成 | KMS 客户端 | P0 |
| 文本水印（零宽字符） | `TextWatermarker` | P1 |
| 图片水印（可见+DCT） | `ImageWatermarker` | P1 |
| 视频水印（帧级） | `VideoWatermarker` | P2 |
| 加密信封 API | 解密令牌签发 | P0 |

### Phase 5: WASM 客户端 + 存储扩展（第 13-16 周）

| 任务 | 交付物 | 优先级 |
|------|--------|--------|
| WASM 解密模块（Rust） | `decryptor.wasm` | P0 |
| WASM 图片渲染器 | Canvas 渲染 + 反截图 | P0 |
| WASM 视频播放器 | WebGL 渲染 | P1 |
| WASM 文本渲染器 | Canvas 文字排版 | P1 |
| JS SDK（加载器+认证） | `@platform/sdk` npm 包 | P0 |
| StorageBackend 接口 | S3 + Local 实现 | P0 |
| IPFS 存储后端 | IPFS 上传/Pin/网关 | P1 |
| 存储路由策略 | 按内容类型+定价选择后端 | P1 |

### Phase 6: 区块链 + 广告 + 优化（第 17-20 周）

| 任务 | 交付物 | 优先级 |
|------|--------|--------|
| Solidity 合约开发 | `CreatorSubscriptions.sol` | P1 |
| 合约部署（Polygon 测试网→主网）| 合约地址 + ABI | P1 |
| 异步上链服务 | `ChainRecorder` Worker | P1 |
| 创建 `blockchain_records` 表 | DDL + Model | P1 |
| 创建 `ad_configs` 表 | DDL + Model | P1 |
| 广告插槽管理 API | 创作者配置广告 | P1 |
| 广告注入渲染管线 | `AdInjector` | P1 |
| AdSense / 自定义广告集成 | Provider 实现 | P2 |
| 性能优化：缓存/CDN | Redis 缓存 + CDN 预热 | P1 |
| 监控告警 | Prometheus + Grafana | P2 |
| 多租户管理后台前端 | 平台 Admin Dashboard | P2 |

---

## 附录 A: 配置结构扩展

在现有 `config.Config` 基础上新增字段：

```go
type Config struct {
    Server      ServerConfig      `yaml:"server"`
    Database    DatabaseConfig    `yaml:"database"`
    JWT         JWTConfig         `yaml:"jwt"`
    Storage     StorageConfig     `yaml:"storage"`
    ContentFile ContentFileConfig `yaml:"content_file"`
    Media       MediaConfig       `yaml:"media"`
    Security    SecurityConfig    `yaml:"security"`
    Comment     CommentConfig     `yaml:"comment"`
    Cache       CacheConfig       `yaml:"cache"`
    Template    TemplateConfig    `yaml:"template"`

    // ====== 新增多租户相关配置 ======
    Platform    PlatformConfig    `yaml:"platform"`
    Encryption  EncryptionConfig  `yaml:"encryption"`
    IPFS        IPFSConfig        `yaml:"ipfs"`
    Blockchain  BlockchainConfig  `yaml:"blockchain"`
    Caddy       CaddyConfig       `yaml:"caddy"`
}

type PlatformConfig struct {
    Domain       string `yaml:"domain"`         // 平台主域名，如 "platform.com"
    AdminEmail   string `yaml:"admin_email"`
    MaxTenants   int    `yaml:"max_tenants"`     // 最大租户数，0=不限
    DefaultPlan  string `yaml:"default_plan"`    // 新租户默认方案
    SignupEnabled bool  `yaml:"signup_enabled"`  // 是否开放注册
}

type EncryptionConfig struct {
    KMSProvider  string `yaml:"kms_provider"`    // "local"|"aws_kms"|"vault"
    KMSEndpoint  string `yaml:"kms_endpoint"`
    MasterKeyID  string `yaml:"master_key_id"`
    HeadTailStore string `yaml:"head_tail_store"` // "db"|"kms"
}

type IPFSConfig struct {
    APIEndpoint   string `yaml:"api_endpoint"`    // 如 "http://127.0.0.1:5001"
    GatewayURL    string `yaml:"gateway_url"`     // 如 "https://ipfs.io"
    PinningEnabled bool  `yaml:"pinning_enabled"`
    RemotePinning  struct {
        Provider string `yaml:"provider"`         // "pinata"|"infura"
        APIKey   string `yaml:"api_key"`
    } `yaml:"remote_pinning"`
}

type BlockchainConfig struct {
    Enabled    bool   `yaml:"enabled"`
    Chain      string `yaml:"chain"`              // "polygon"|"arbitrum"|"base"
    RPCURL     string `yaml:"rpc_url"`
    ContractAddr string `yaml:"contract_addr"`
    PrivateKey string `yaml:"private_key"`         // 建议从环境变量注入
    QueueDriver string `yaml:"queue_driver"`       // "redis"|"rabbitmq"
}

type CaddyConfig struct {
    AdminAPI     string `yaml:"admin_api"`         // 如 "http://127.0.0.1:2019"
    OnDemandAsk  string `yaml:"on_demand_ask"`     // 内部验证端点
}
```

配置文件示例 (`config.yaml`)：

```yaml
platform:
  domain: "platform.com"
  admin_email: "admin@platform.com"
  max_tenants: 0
  default_plan: "free"
  signup_enabled: true

encryption:
  kms_provider: "vault"
  kms_endpoint: "http://127.0.0.1:8200"
  master_key_id: "cms-master-key"
  head_tail_store: "kms"

ipfs:
  api_endpoint: "http://127.0.0.1:5001"
  gateway_url: "https://gateway.pinata.cloud"
  pinning_enabled: true
  remote_pinning:
    provider: "pinata"
    api_key: "${PINATA_API_KEY}"

blockchain:
  enabled: true
  chain: "polygon"
  rpc_url: "https://polygon-rpc.com"
  contract_addr: "0x..."
  private_key: "${BLOCKCHAIN_PRIVATE_KEY}"
  queue_driver: "redis"

caddy:
  admin_api: "http://127.0.0.1:2019"
  on_demand_ask: "http://127.0.0.1:8080/internal/domain-check"

storage:
  driver: "s3"
  s3:
    bucket: "platform-assets"
    region: "ap-east-1"
    endpoint: "https://s3.ap-east-1.amazonaws.com"
```
