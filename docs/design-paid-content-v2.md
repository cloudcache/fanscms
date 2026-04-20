# 付费内容 V2 设计文档

## 背景

当前 access-check 是 V1 简化版：只判断"访客有没有任何 active subscription"，不区分等级和单篇购买。需要支持：

1. **按等级可见** — 创作者自定义等级体系，高等级可看低等级内容
2. **一次性付费** — 单篇内容独立定价购买

## 一、访客等级体系（per-creator tier）

### 核心概念

- 每个创作者**独立**定义自己的等级体系
- 等级是访客**相对于该创作者**的付费级别
- 高等级**包含**低等级的所有权限

```
创作者 A:  铜牌(tier_level=1) < 银牌(2) < 金牌(3) < 铂金(4)
创作者 B:  普通会员(1) < VIP(2)
```

### 数据库变更

```sql
-- Migration 017: visitor plan tier_level + content single pricing
ALTER TABLE visitor_plans
    ADD COLUMN tier_level INT UNSIGNED NOT NULL DEFAULT 0 AFTER access_filter;
```

- `tier_level = 0` — 无等级（通用订阅，任何订阅即可见）
- `tier_level = 1,2,3...` — 等级从低到高
- 创作者在创建 plan 时设置 tier_level

### Markdown 标记映射

| 标记 | 含义 | 判定逻辑 |
|------|------|---------|
| `<!-- paid -->` | 任意有效订阅可见 | visitor_subscriptions 有 active 记录 |
| `<!-- paid tier=silver -->` | 银牌及以上可见 | 访客订阅的 plan.tier_level >= silver 的 tier_level |

### SSG Build 处理

build 阶段不做 access 判定（静态生成），只做内容分割：
- `<!-- paid -->` 区块 → 生成 blur 版和 full 版
- `<!-- paid tier=xxx -->` 区块 → 同上，额外在 manifest.json 记录所需 tier_level

```json
// public/@slug/manifest.json 中的 page entry
{
  "path": "/posts/advanced-go",
  "content_id": 123,
  "access": "paid",
  "required_tier_level": 2,
  "has_paid_once_blocks": false
}
```

### Access-Check 改造（Router → Server）

```
GET /api/v1/internal/router/access-check
  ?tenant_id=X
  &content_id=Y
  &required_tier=2        // 新增：内容要求的最低 tier_level（从 manifest 读取）
  &has_paid_once=false     // 新增：是否含一次性付费区块
```

判定逻辑（按优先级）：
1. 创作者本人 → 放行
2. 管理员 → 放行
3. `required_tier = 0`（通用订阅）→ 有任何 active subscription → 放行
4. `required_tier > 0`（等级） → 访客订阅的 plan.tier_level >= required_tier → 放行
5. `has_paid_once = true` → 检查 content_purchases 表 → 放行
6. 均不满足 → 拒绝（返回 blur 版）

### 前端改动

**创作者设置页 (visitor-plans/page.tsx)**：
- 创建/编辑 VisitorPlan 时新增 `tier_level` 字段
- UI 说明：等级数值越大越高，高等级自动包含低等级的内容访问权

**编辑器右键菜单 (MarkdownEditor.tsx)**：
- 从后端查询创作者的 VisitorPlan 列表
- 按 tier_level 排序显示

## 二、一次性付费（单篇购买）

### 核心概念

- 创作者可以为单篇内容设置一次性购买价格
- 访客无需订阅，直接付费解锁该篇内容
- 购买后永久可见（不受订阅状态影响）

### 数据库变更

```sql
-- contents 表：单篇定价
ALTER TABLE contents
    ADD COLUMN single_price DECIMAL(10,2) DEFAULT NULL AFTER pricing_rule,
    ADD COLUMN single_currency VARCHAR(8) DEFAULT 'CNY' AFTER single_price;

-- 内容购买记录表（独立于 orders，更轻量）
CREATE TABLE IF NOT EXISTS content_purchases (
    id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id   BIGINT UNSIGNED NOT NULL,
    content_id  BIGINT UNSIGNED NOT NULL,
    user_id     BIGINT UNSIGNED NOT NULL,
    order_id    BIGINT UNSIGNED NULL,          -- 关联到 orders 表（可选）
    amount      DECIMAL(10,2)  NOT NULL,
    currency    VARCHAR(8)     DEFAULT 'CNY',
    status      VARCHAR(20)    DEFAULT 'completed',  -- completed | refunded
    purchased_at DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    created_at  DATETIME(3)    NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    UNIQUE KEY uk_content_user (tenant_id, content_id, user_id),
    INDEX idx_cp_user (user_id, tenant_id),
    CONSTRAINT fk_cp_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

### API 端点

| 方法 | 路径 | 说明 |
|------|------|------|
| PUT | `/creator/contents/:id/pricing` | 创作者设置单篇价格 |
| GET | `/site/:slug/content/:id/price` | 读者查看单篇价格 |
| POST | `/site/:slug/content/:id/purchase` | 读者购买单篇内容 |
| GET | `/site/:slug/content/:id/purchased` | 检查是否已购买 |

### 购买流程

```
读者访问付费内容 → 看到 blur 版 + 价格信息
  ↓
点击"购买" → POST /site/:slug/content/:id/purchase
  ↓
后端创建 order (source='content_purchase')
  ↓
支付（Stripe/PayPal/x402）
  ↓
支付回调 → 更新 order.status = paid
          → 插入 content_purchases 记录
  ↓
再次访问 → access-check 检查 content_purchases → 放行 full 版
```

### 前端改动

**编辑器 (MarkdownEditor.tsx)**：
- 插入 `<!-- paid_once -->` 时，在内容元数据 sidebar 出现"单篇定价"输入框
- 如果内容包含 `<!-- paid_once -->` 但未设价格，保存时提示

**内容编辑页 sidebar**：
- 新增"单篇定价"区域（价格 + 货币）
- 仅当内容 markdown 中包含 `<!-- paid_once -->` 时显示

**读者端**：
- blur 版下方显示价格 + 购买按钮
- 已购买 → 自动显示 full 版

## 三、Migration 文件

```sql
-- 017_paid_content_v2.sql

-- 1. visitor_plans 新增 tier_level
ALTER TABLE visitor_plans
    ADD COLUMN tier_level INT UNSIGNED NOT NULL DEFAULT 0 AFTER access_filter;

-- 2. contents 新增单篇定价
ALTER TABLE contents
    ADD COLUMN single_price DECIMAL(10,2) DEFAULT NULL AFTER pricing_rule,
    ADD COLUMN single_currency VARCHAR(8) DEFAULT 'CNY' AFTER single_price;

-- 3. 内容购买记录表
CREATE TABLE IF NOT EXISTS content_purchases (
    id           BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id    BIGINT UNSIGNED NOT NULL,
    content_id   BIGINT UNSIGNED NOT NULL,
    user_id      BIGINT UNSIGNED NOT NULL,
    order_id     BIGINT UNSIGNED NULL,
    amount       DECIMAL(10,2)  NOT NULL,
    currency     VARCHAR(8)     DEFAULT 'CNY',
    status       VARCHAR(20)    DEFAULT 'completed',
    purchased_at DATETIME(3)    NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    created_at   DATETIME(3)    NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    UNIQUE KEY uk_content_user (tenant_id, content_id, user_id),
    INDEX idx_cp_user (user_id, tenant_id),
    CONSTRAINT fk_cp_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

## 四、Go Model 变更

```go
// plangate/model.go — VisitorPlan 新增
TierLevel uint `gorm:"default:0" json:"tier_level"` // 0=通用, 1+=等级从低到高

// content/model.go — Content 新增
SinglePrice    *float64 `gorm:"type:decimal(10,2)" json:"single_price,omitempty"`
SingleCurrency string   `gorm:"type:varchar(8);default:CNY" json:"single_currency"`

// 新文件: content_purchase/model.go
type ContentPurchase struct {
    ID          uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
    TenantID    uint64    `json:"tenant_id"`
    ContentID   uint64    `json:"content_id"`
    UserID      uint64    `json:"user_id"`
    OrderID     *uint64   `json:"order_id,omitempty"`
    Amount      float64   `gorm:"type:decimal(10,2)" json:"amount"`
    Currency    string    `gorm:"type:varchar(8);default:CNY" json:"currency"`
    Status      string    `gorm:"type:varchar(20);default:completed" json:"status"`
    PurchasedAt time.Time `json:"purchased_at"`
    CreatedAt   time.Time `json:"created_at"`
}
```

## 五、Access-Check V2 判定流程

```
access-check(tenant_id, content_id, user_id, required_tier, has_paid_once)
  │
  ├── 创作者本人? → allowed (creator)
  ├── 管理员? → allowed (admin)
  │
  ├── has_paid_once && content_purchases 有记录? → allowed (purchased)
  │
  ├── required_tier == 0?
  │     └── visitor_subscriptions 有 active? → allowed (subscriber)
  │
  ├── required_tier > 0?
  │     └── visitor_subscriptions JOIN visitor_plans
  │         WHERE tier_level >= required_tier AND status='active'
  │         → allowed (tier_qualified)
  │
  └── denied (no_access)
```

## 六、实施步骤

### Phase 1：等级体系
1. Migration 017（visitor_plans.tier_level）
2. 后端 VisitorPlan model + API（CRUD 加 tier_level）
3. 前端创作者设置页加 tier_level
4. 编辑器右键菜单从后端读 plans
5. SSG build manifest 写入 required_tier_level
6. Access-check V2（等级判定）

### Phase 2：一次性付费
1. Migration 017（contents.single_price + content_purchases 表）
2. 后端 ContentPurchase model + 定价/购买 API
3. 前端编辑页 sidebar 单篇定价
4. 读者端购买流程
5. Access-check V2（购买记录判定）
