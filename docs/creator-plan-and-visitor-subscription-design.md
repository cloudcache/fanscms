# 创作者计划 & 访客订阅体系 设计文档

> 版本: v1.0
> 日期: 2026-04-05
> 状态: **等待评审**

---

## 0. 现状分析

### 现有系统
当前 `subscription_products` 表 + `orders` + `subscriptions` 是一个**平台级**的订阅体系：
- Admin 创建订阅产品（basic/silver/gold/platinum tier）
- 用户购买 → 获得 tier → 控制内容可见性
- **问题**：这套体系没有区分「admin 对创作者的计划」和「创作者对其访客的计划」

### 目标架构（双层订阅）

```
┌─────────────────────────────────────────────────────┐
│  Layer 1: 平台 → 创作者 (Creator Plans)              │
│  Admin 定义创作者等级，控制功能权限                      │
│  例: Free / Pro / Business / Enterprise              │
└─────────────────────────┬───────────────────────────┘
                          │ 创作者选择/购买计划
                          ▼
┌─────────────────────────────────────────────────────┐
│  Layer 2: 创作者 → 访客 (Visitor Plans)              │
│  创作者自定义自己的读者订阅计划，控制内容访问            │
│  例: 免费 / 月度会员 / 年度会员 / 终身会员             │
│  ※ 仅当创作者计划允许时才能启用                        │
└─────────────────────────────────────────────────────┘
```

---

## 1. Layer 1: 创作者计划 (Creator Plans)

### 1.1 概念

Admin 定义的是**创作者等级**，即 creator 购买/被分配的「套餐」，决定该创作者站点可以使用哪些功能。

### 1.2 计划功能维度

| 功能维度 | Free | Pro | Business | Enterprise |
|---|---|---|---|---|
| 存储空间 | 500MB | 5GB | 50GB | 不限 |
| 自定义域名 | - | 1个 | 3个 | 不限 |
| 自定义支付渠道 | - | - | 支持 | 支持 |
| 自定义广告 | - | - | 支持 | 支持 |
| 自定义站点 Logo/导航 | - | 支持 | 支持 | 支持 |
| 自定义页面 | - | 3个 | 不限 | 不限 |
| 访客订阅计划（创作者自定义） | - | 3个计划 | 10个计划 | 不限 |
| 主题市场付费主题 | - | 支持 | 支持 | 支持 |
| API 访问 | - | - | 支持 | 支持 |
| 优先构建队列 | - | - | 支持 | 支持 |
| 协作者 | - | - | 3人 | 不限 |

### 1.3 数据表: `creator_plans`

```sql
CREATE TABLE creator_plans (
    id          INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    name        VARCHAR(64)  NOT NULL,              -- "Free", "Pro", "Business"
    slug        VARCHAR(64)  NOT NULL UNIQUE,        -- "free", "pro", "business"
    description TEXT,

    -- 定价
    price           DECIMAL(10,2) NOT NULL DEFAULT 0,
    currency        VARCHAR(8) NOT NULL DEFAULT 'CNY',
    billing_cycle   ENUM('monthly','quarterly','yearly','lifetime','free') NOT NULL DEFAULT 'free',
    trial_days      INT UNSIGNED NOT NULL DEFAULT 0,

    -- 功能权限 (JSON)
    -- 存储每个维度的限制值，null/缺省=不限
    features    JSON NOT NULL COMMENT '{"storage_mb":500,"custom_domains":0,"visitor_plans":0,"custom_pages":0,"collaborators":0,"custom_payment":false,"custom_ads":false,"custom_branding":false,"paid_themes":false,"api_access":false,"priority_build":false}',

    -- 展示
    sort_order      INT UNSIGNED NOT NULL DEFAULT 0,
    is_default      TINYINT(1) NOT NULL DEFAULT 0,  -- 新创作者默认计划
    highlight       TINYINT(1) NOT NULL DEFAULT 0,  -- 推荐标记
    status          ENUM('active','inactive','archived') NOT NULL DEFAULT 'active',

    created_at  TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

### 1.4 数据表: `creator_plan_subscriptions`

创作者对计划的订阅记录（替代现有 `subscriptions` 表中 admin→creator 的部分）。

```sql
CREATE TABLE creator_plan_subscriptions (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id       BIGINT UNSIGNED NOT NULL,
    plan_id         INT UNSIGNED NOT NULL,
    order_id        BIGINT UNSIGNED,                -- 关联支付订单（free 计划为 NULL）

    status          ENUM('active','trialing','grace_period','expired','canceled','past_due','suspended') NOT NULL DEFAULT 'active',
    started_at      TIMESTAMP NOT NULL,
    expires_at      TIMESTAMP NULL,                  -- NULL = 永不过期
    canceled_at     TIMESTAMP NULL,
    trial_ends_at   TIMESTAMP NULL,

    created_at  TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,

    INDEX idx_tenant (tenant_id),
    INDEX idx_plan (plan_id),
    FOREIGN KEY (tenant_id) REFERENCES tenants(id),
    FOREIGN KEY (plan_id) REFERENCES creator_plans(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

### 1.5 Tenant 表变更

```sql
ALTER TABLE tenants
    ADD COLUMN plan_id INT UNSIGNED DEFAULT NULL AFTER plan,
    ADD COLUMN plan_expires_at TIMESTAMP NULL AFTER plan_id;
-- plan 字段保留作为快速查询缓存 (free/pro/business/enterprise)
-- plan_id + plan_expires_at 为权威来源
```

---

## 2. Layer 2: 访客订阅计划 (Visitor Plans)

### 2.1 概念

创作者可以定义自己的读者/访客订阅计划。访客购买后获得对该创作者付费内容的访问权。

### 2.2 数据表: `visitor_plans`

```sql
CREATE TABLE visitor_plans (
    id              INT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id       BIGINT UNSIGNED NOT NULL,

    name            VARCHAR(128) NOT NULL,           -- "月度会员"
    slug            VARCHAR(128) NOT NULL,
    description     TEXT,

    -- 定价
    price           DECIMAL(10,2) NOT NULL DEFAULT 0,
    currency        VARCHAR(8) NOT NULL DEFAULT 'CNY',
    billing_cycle   ENUM('monthly','quarterly','yearly','lifetime','free') NOT NULL DEFAULT 'monthly',
    trial_days      INT UNSIGNED NOT NULL DEFAULT 0,

    -- 访问范围
    -- "all" = 全部付费内容, "tagged" = 指定标签/分类内容
    access_scope    ENUM('all','tagged') NOT NULL DEFAULT 'all',
    access_filter   JSON COMMENT '{"category_ids":[1,2],"tag_ids":[3,4]}',

    -- 展示
    sort_order      INT UNSIGNED NOT NULL DEFAULT 0,
    highlight       TINYINT(1) NOT NULL DEFAULT 0,
    status          ENUM('active','inactive','archived') NOT NULL DEFAULT 'active',

    created_at  TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,

    UNIQUE KEY uk_tenant_slug (tenant_id, slug),
    INDEX idx_tenant_status (tenant_id, status),
    FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

### 2.3 数据表: `visitor_subscriptions`

```sql
CREATE TABLE visitor_subscriptions (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id       BIGINT UNSIGNED NOT NULL,       -- 哪个创作者的站点
    user_id         BIGINT UNSIGNED NOT NULL,       -- 哪个访客
    plan_id         INT UNSIGNED NOT NULL,           -- 哪个访客计划
    order_id        BIGINT UNSIGNED,

    status          ENUM('active','trialing','grace_period','expired','canceled','past_due') NOT NULL DEFAULT 'active',
    started_at      TIMESTAMP NOT NULL,
    expires_at      TIMESTAMP NULL,
    canceled_at     TIMESTAMP NULL,
    trial_ends_at   TIMESTAMP NULL,

    created_at  TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,

    INDEX idx_user_tenant (user_id, tenant_id),
    INDEX idx_tenant_plan (tenant_id, plan_id),
    FOREIGN KEY (tenant_id) REFERENCES tenants(id),
    FOREIGN KEY (user_id) REFERENCES users(id),
    FOREIGN KEY (plan_id) REFERENCES visitor_plans(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

---

## 3. 功能权限检查逻辑

### 3.1 创作者权限检查 (Plan Feature Gate)

```go
package plangate

// CanUseFeature checks if the tenant's current creator plan allows a feature.
// Called when creator attempts to: add domain, create visitor plan, upload media, etc.
func (g *Gate) CanUseFeature(ctx context.Context, tenantID uint64, feature string) (bool, error)

// CheckQuota checks if the tenant has remaining quota for a countable feature.
// e.g. CheckQuota(ctx, tenantID, "custom_domains") → (allowed, current, limit, err)
func (g *Gate) CheckQuota(ctx context.Context, tenantID uint64, feature string) (bool, int, int, error)
```

Features 字段解析：
- 数值型 (`storage_mb`, `custom_domains`, `visitor_plans`, `custom_pages`, `collaborators`): 0 = 不可用, -1 = 不限, N = 上限
- 布尔型 (`custom_payment`, `custom_ads`, `custom_branding`, `paid_themes`, `api_access`, `priority_build`): true/false

### 3.2 访客内容访问检查

```go
// CanAccessContent checks if a visitor can access a specific content on a creator's site.
// Resolution:
//   1. content.visibility == "public" → always allowed
//   2. content.visibility == "login_required" → logged in?
//   3. content.visibility == "subscribed" → has any active visitor_subscription for this tenant?
//   4. content.visibility == "tier_required" → has visitor_subscription matching content's access_policy?
func CanAccessContent(ctx context.Context, content *Content, userID uint64, tenantID uint64) bool
```

---

## 4. API 设计

### 4.1 Admin: Creator Plans Management

| Method | Path | Description |
|---|---|---|
| GET | `/admin/creator-plans` | 列出所有创作者计划 |
| POST | `/admin/creator-plans` | 创建创作者计划 |
| PUT | `/admin/creator-plans/:id` | 更新创作者计划 |
| PUT | `/admin/creator-plans/:id/status` | 变更计划状态 |
| GET | `/admin/creator-plans/:id/subscribers` | 查看计划订阅者列表 |
| POST | `/admin/tenants/:id/assign-plan` | 手动分配计划给创作者 |

#### POST /admin/creator-plans 请求体

```json
{
  "name": "Pro",
  "slug": "pro",
  "description": "适合个人创作者的进阶计划",
  "price": 99.00,
  "currency": "CNY",
  "billing_cycle": "monthly",
  "trial_days": 14,
  "features": {
    "storage_mb": 5120,
    "custom_domains": 1,
    "visitor_plans": 3,
    "custom_pages": 3,
    "collaborators": 0,
    "custom_payment": false,
    "custom_ads": false,
    "custom_branding": true,
    "paid_themes": true,
    "api_access": false,
    "priority_build": false
  },
  "sort_order": 1,
  "highlight": true
}
```

#### POST /admin/tenants/:id/assign-plan 请求体

```json
{
  "plan_id": 2,
  "reason": "活动赠送 Pro 计划"
}
```

### 4.2 Public: Creator Plans (价格页)

| Method | Path | Description |
|---|---|---|
| GET | `/creator-plans` | 列出已激活的创作者计划（公开价格页） |

### 4.3 Creator: 自身计划 & 访客计划管理

| Method | Path | Description |
|---|---|---|
| GET | `/creator/plan` | 查看当前计划及功能权限 |
| POST | `/creator/plan/subscribe` | 购买/升级创作者计划 |
| POST | `/creator/plan/cancel` | 取消创作者计划 |
| GET | `/creator/visitor-plans` | 列出我的访客订阅计划 |
| POST | `/creator/visitor-plans` | 创建访客订阅计划 |
| PUT | `/creator/visitor-plans/:id` | 更新访客订阅计划 |
| PUT | `/creator/visitor-plans/:id/status` | 变更计划状态 |
| DELETE | `/creator/visitor-plans/:id` | 删除访客计划（无订阅者时）|
| GET | `/creator/visitor-plans/:id/subscribers` | 查看订阅者列表 |
| GET | `/creator/revenue` | 查看收入统计 |

#### POST /creator/visitor-plans 请求体

```json
{
  "name": "月度会员",
  "slug": "monthly-member",
  "description": "解锁全部付费文章",
  "price": 29.90,
  "currency": "CNY",
  "billing_cycle": "monthly",
  "trial_days": 7,
  "access_scope": "all",
  "sort_order": 0,
  "highlight": true
}
```

#### 功能权限拦截

创建访客计划时，后端检查：
1. `tenant.plan` 是否允许 `visitor_plans` 功能（features.visitor_plans > 0）
2. 已创建的活跃计划数量 < features.visitor_plans 限额（-1 = 不限）

### 4.4 Public: 访客订阅（面向读者）

| Method | Path | Description |
|---|---|---|
| GET | `/site/:slug/plans` | 查看创作者的访客订阅计划（公开）|
| POST | `/site/:slug/subscribe` | 访客购买创作者的订阅计划 |
| GET | `/subscriptions/me` | 查看我的所有订阅（平台+各创作者）|
| POST | `/subscriptions/:id/cancel` | 取消某个订阅 |

---

## 5. 与现有系统的兼容策略

### 5.1 现有 `subscription_products` 表

**保留不动**。现有的 `subscription_products` → `orders` → `subscriptions` 流程仍然可用于平台级别的通用订阅（如果有非创作者相关的付费功能）。

新的 `creator_plans` 和 `visitor_plans` 是独立的表，通过 `orders` 表的 `extra` JSON 字段区分订单来源类型：
```json
{"source": "creator_plan", "plan_id": 2}
{"source": "visitor_plan", "plan_id": 5, "tenant_id": 10}
```

### 5.2 现有 Tier 系统

现有的 `HasMinTier()` 逻辑从 `subscriptions.tier` 读取，这套逻辑迁移为：
- 平台内容可见性检查 → 仍用 `subscriptions` 表（平台级）
- 创作者站点内容可见性检查 → 使用 `visitor_subscriptions` 表（创作者级）

`Content.visibility` 的 `subscribed` 和 `tier_required` 在创作者站点上下文中，改为检查 `visitor_subscriptions`。

### 5.3 前端 admin 订阅产品页

现有 `/admin/products` 页面继续用于管理平台级订阅产品。新增：
- `/admin/creator-plans` 页面：管理创作者计划
- 创作者侧新增 `/creator/visitor-plans` 页面

---

## 6. 支付流程

### 6.1 创作者购买计划

```
Creator → POST /creator/plan/subscribe {plan_id, payment_channel}
         → 创建 order (extra: {source:"creator_plan", plan_id})
         → 返回 order_no + 支付链接

Payment Provider → POST /webhooks/payment
                 → ProcessPayment → 检测 extra.source == "creator_plan"
                 → 激活 creator_plan_subscriptions
                 → 更新 tenants.plan / plan_id / plan_expires_at
```

### 6.2 访客购买创作者订阅

```
Visitor → POST /site/:slug/subscribe {plan_id, payment_channel}
        → 校验: 创作者计划允许 visitor_plans
        → 创建 order (extra: {source:"visitor_plan", plan_id, tenant_id})
        → 返回 order_no + 支付链接

Payment Provider → POST /webhooks/payment
                 → ProcessPayment → 检测 extra.source == "visitor_plan"
                 → 激活 visitor_subscriptions
```

### 6.3 收入分成

创作者访客订阅的收入进入平台账户，按约定比例分成给创作者（此部分可后续实现结算系统，暂不在本期范围）。

---

## 7. 测试计划

### 7.1 创作者计划 (CP-xx)

| ID | 测试项 | 预期结果 |
|---|---|---|
| CP-01 | Admin 创建 Free/Pro/Business 计划 | 计划创建成功，features JSON 正确存储 |
| CP-02 | Admin 手动分配计划给创作者 | tenant.plan 更新，creator_plan_subscriptions 创建 |
| CP-03 | 创作者查看当前计划 | 返回计划详情 + 功能权限列表 |
| CP-04 | 创作者购买 Pro 计划（支付回调） | order paid → 订阅激活 → tenant.plan 更新 |
| CP-05 | Free 计划创作者尝试添加自定义域名 | 403: "当前计划不支持自定义域名" |
| CP-06 | Pro 计划创作者添加第 2 个域名 | 403: "已达自定义域名上限 (1)" |
| CP-07 | 创作者计划到期 | status → expired, 功能降级为 Free |
| CP-08 | Admin 列出计划订阅者 | 返回该计划所有创作者及其状态 |

### 7.2 访客订阅计划 (VP-xx)

| ID | 测试项 | 预期结果 |
|---|---|---|
| VP-01 | Free 创作者尝试创建访客计划 | 403: "当前计划不支持访客订阅" |
| VP-02 | Pro 创作者创建第 4 个访客计划 | 403: "已达访客计划上限 (3)" |
| VP-03 | 创作者创建月度/年度/终身计划 | 计划创建成功 |
| VP-04 | 公开页面查看创作者订阅计划 | 返回 active 计划列表 |
| VP-05 | 访客购买月度会员（支付回调） | visitor_subscriptions 创建，status=active |
| VP-06 | 已订阅访客访问付费内容 | 200: 内容返回 |
| VP-07 | 未订阅访客访问付费内容 | 403: 需要订阅 |
| VP-08 | 访客订阅到期 | status → expired, 内容访问被拒 |
| VP-09 | 创作者删除有订阅者的计划 | 400: "该计划仍有活跃订阅者，无法删除" |
| VP-10 | access_scope=tagged 内容访问 | 仅匹配标签/分类的内容可访问 |

### 7.3 功能权限门控 (FG-xx)

| ID | 测试项 | 预期结果 |
|---|---|---|
| FG-01 | 存储空间检查（上传超限） | 403 + 已用/上限数据 |
| FG-02 | 自定义品牌（Free 尝试改 Logo） | 403 |
| FG-03 | 优先构建队列（Business 触发构建） | build job priority 提升 |
| FG-04 | 计划升级后权限立即生效 | 新功能可用，无需等待 |
| FG-05 | 计划降级后超限资源保留但不可新增 | 已有域名保留，不可新增 |

---

## 8. 前端集成计划

### 8.1 Admin 侧

| 页面 | 路径 | 功能 |
|---|---|---|
| 创作者计划管理 | `/admin/creator-plans` | CRUD 计划，配置功能权限矩阵 |
| 站点管理（增强） | `/admin/tenants` | 增加「当前计划」列，快捷分配/变更计划 |

### 8.2 Creator 侧

| 页面 | 路径 | 功能 |
|---|---|---|
| 我的计划 | `/creator/settings/plan` | 查看当前计划、升级/降级、取消 |
| 访客订阅管理 | `/creator/monetization` | CRUD 访客计划、查看订阅者、收入统计 |
| 内容付费设置 | 内容编辑器 | visibility 增加"仅订阅者"选项 |

### 8.3 Public 侧

| 页面 | 路径 | 功能 |
|---|---|---|
| 创作者定价页 | `/pricing` (增强) | 显示创作者计划定价 |
| 创作者站点订阅 | `/:slug/membership` | 访客查看/购买创作者的订阅计划 |

### 8.4 集成测试

| ID | 场景 | 验证 |
|---|---|---|
| IT-01 | Admin 创建计划 → 前端列表正确显示 | UI 与 API 一致 |
| IT-02 | 创作者升级计划 → 功能立即可用 | 域名/访客计划操作成功 |
| IT-03 | 访客购买订阅 → 付费内容解锁 | 内容页从 paywall 变为完整显示 |
| IT-04 | 创作者降级 → 超限功能锁定 | 操作被拦截 + 友好提示 |
| IT-05 | 订阅到期 → 续费提醒 → 续费成功 | 全流程闭环 |

---

## 8.5 现有 Creator Settings 页面审查与改造计划

### 现状

| 页面 | 路径 | 前端状态 | 后端API | Plan门控 |
|---|---|---|---|---|
| 基本设置 | `/creator/settings` | ✅ 完整 | GET/PUT `/creator/site` | ❌ 无 |
| 外观设计 | `/creator/settings/design` | ✅ 完整 | PUT `/creator/site/design` | ⚠️ 仅前端检查(`plan==='free'`拒绝自定义CSS) |
| 导航菜单 | `/creator/settings/navigation` | ✅ 完整 | PUT `/creator/site/navigation` | ❌ 无 |
| 域名管理 | `/creator/settings/domain` | ✅ 完整 | CRUD `/creator/domains` | ⚠️ 仅前端检查(`creator_pro/enterprise`) |
| SEO设置 | `/creator/settings/seo` | ✅ 完整 | PUT `/creator/site/seo` | ❌ 无 |
| 社交链接 | `/creator/settings/social` | ✅ 完整 | PUT `/creator/site` | ❌ 无 |
| 集成分析 | `/creator/settings/integrations` | ⚠️ Analytics可用，Newsletter占位 | PUT `/creator/site` | ❌ 无 |
| **套餐管理** | `/creator/settings/billing` | ❌ **纯UI占位** | **无后端** | — |

### 问题清单

1. **billing 页面无后端**：升级按钮仅弹 `alert("支付功能即将上线")`，无任何 API 调用
2. **Feature gate 全在前端**：域名和自定义CSS的计划限制仅在前端 JS 判断，后端无拦截，API 可被直接调用绕过
3. **Plan 信息未透传**：后端 `GET /creator/site` 返回的 `plan` 字段是字符串（如 "free"），不含功能权限详情

### 改造方案

#### A. 后端 Feature Gate 拦截（Phase 2 plangate 包）

现有 handler 中以下操作需注入 plangate 检查：

| Handler | 操作 | Gate 检查 |
|---|---|---|
| `AddDomain` | POST `/creator/domains` | `plangate.CheckQuota(tenantID, "custom_domains")` |
| `UpdateDesign` | PUT `/creator/site/design` | 若含 `custom_css` → `plangate.CanUseFeature(tenantID, "custom_branding")` |
| 未来: `CreateVisitorPlan` | POST `/creator/visitor-plans` | `plangate.CheckQuota(tenantID, "visitor_plans")` |
| 未来: 媒体上传 | POST `/creator/upload` | `plangate.CheckQuota(tenantID, "storage_mb")` |

拦截返回格式：
```json
{
  "code": 40310,
  "message": "当前计划不支持自定义域名，请升级到 Pro 计划",
  "data": {
    "feature": "custom_domains",
    "current": 1,
    "limit": 1,
    "upgrade_url": "/creator/settings/billing"
  }
}
```

#### B. Creator Plan Info API（Phase 4）

新增 `GET /creator/plan` 返回当前计划详情 + 用量统计：
```json
{
  "plan": {
    "id": 2,
    "name": "Pro",
    "slug": "pro",
    "features": { "storage_mb": 5120, "custom_domains": 1, ... }
  },
  "usage": {
    "storage_mb": 234,
    "custom_domains": 1,
    "visitor_plans": 2,
    "custom_pages": 1
  },
  "subscription": {
    "status": "active",
    "started_at": "2026-03-01T00:00:00Z",
    "expires_at": "2026-04-01T00:00:00Z"
  }
}
```

#### C. Billing 页面改造（Phase 8）

| 改造项 | 描述 |
|---|---|
| 获取可用计划 | 调用 `GET /creator-plans`（公开）列出所有可购买计划 |
| 显示当前计划 | 调用 `GET /creator/plan` 显示当前计划 + 用量进度条 |
| 升级/降级 | 调用 `POST /creator/plan/subscribe` 发起支付流程 |
| 取消计划 | 调用 `POST /creator/plan/cancel`，显示确认弹窗 + 降级影响预览 |
| 账单历史 | 调用 `GET /creator/orders`（新增）显示支付历史 |

#### D. Settings 页面 Plan 提示增强（Phase 8）

在受 Plan 限制的页面添加统一的 Plan 提示组件：

```tsx
// 通用组件：当功能被计划限制时显示
<PlanGateNotice
  feature="custom_domains"
  current={usage.custom_domains}
  limit={plan.features.custom_domains}
  upgradePlan="Pro"
/>
// 渲染: "自定义域名已达上限 (1/1)，升级到 Pro 解锁更多 →"
```

受影响页面：
- **域名管理**：显示域名配额 + 升级提示
- **外观设计**：自定义CSS锁定时显示计划要求
- **集成**：Newsletter功能根据计划状态解锁（而非硬编码占位）
- **基本设置**：Logo/品牌自定义根据 `custom_branding` 门控

### 补充测试用例

| ID | 测试项 | 预期结果 |
|---|---|---|
| FG-06 | Free用户通过API直接调用POST /creator/domains | 后端拦截返回40310 |
| FG-07 | Free用户通过API提交custom_css | 后端拦截返回40310 |
| FG-08 | Billing页面加载所有可购买计划 | 列表与admin配置一致 |
| FG-09 | Billing页面显示当前用量进度条 | 存储/域名/计划数准确 |
| FG-10 | 计划到期后Settings页面降级提示 | 受限功能显示锁定+续费入口 |
| IT-06 | Creator域名页配额满后添加域名 | 前端显示提示+后端拦截双重保障 |
| IT-07 | Creator billing升级→域名页立即解锁 | 无需刷新，计划变更立即生效 |

---

## 9. 实施顺序

| 阶段 | 内容 | 依赖 |
|---|---|---|
| Phase 1 | Migration: creator_plans + creator_plan_subscriptions + visitor_plans + visitor_subscriptions + tenants 变更 | 无 |
| Phase 2 | GORM Models + plangate 功能权限检查包 | Phase 1 |
| Phase 2.5 | **后端 Feature Gate 注入**：在 AddDomain / UpdateDesign / Upload 等现有 handler 中接入 plangate 拦截 | Phase 2 |
| Phase 3 | Admin API: creator plans CRUD + assign-plan | Phase 2 |
| Phase 4 | Creator API: plan info (`GET /creator/plan`) + visitor plans CRUD + orders history | Phase 2, Phase 3 |
| Phase 5 | Public API: visitor subscribe + content access check 改造 | Phase 4 |
| Phase 6 | Payment webhook 扩展（识别 creator_plan / visitor_plan 订单） | Phase 3, Phase 4 |
| Phase 7 | 前端: Admin creator-plans 页 + tenants 增强 | Phase 3 |
| Phase 8 | 前端: **billing 页面改造** (计划列表+用量+升级/降级/取消) + **现有 settings 页面 PlanGate 提示组件** + Creator monetization 页 | Phase 4 |
| Phase 9 | 前端: Public pricing + membership 页 | Phase 5 |
| Phase 10 | 全链路测试（含 FG-06~10, IT-06~07） | Phase 1-9 |

---

## 10. 风险与注意事项

1. **向后兼容**：现有 `subscription_products` 和 `subscriptions` 保持不动，新旧系统并行。payment webhook 通过 `extra.source` 区分处理路径
2. **功能降级**：创作者计划过期后，不删除超限资源，但禁止新增操作。已有访客订阅仍继续有效直到过期
3. **并发安全**：创作者计划变更和访客订阅操作需要使用数据库事务
4. **支付分成**：本期不实现结算系统，仅记录订单数据。分成逻辑后续迭代
5. **定价页 SEO**：创作者计划公开页需支持 SSG 预渲染
6. **⚠️ 现有安全漏洞**：当前域名管理和自定义CSS的计划限制仅在前端 JS 中检查，后端无拦截。用户可通过直接调用 API 绕过限制。Phase 2.5 必须优先修复此问题
7. **Billing 页面重建**：现有 billing 页是硬编码的 UI 占位（Free/Pro/Enterprise 三栏），需完全重写为动态读取 `creator_plans` 数据
