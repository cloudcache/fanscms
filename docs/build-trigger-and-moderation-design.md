# Build 触发补全 + 内容审核体系 设计文档

> 版本: v1.0
> 更新日期: 2026-04-03

---

## 0. 自我评估：当前问题

### 0.1 Build 触发缺失

| 操作 | 是否触发 Build | 问题 |
|------|---------------|------|
| 内容发布 (admin `PUT /admin/contents/:id/status`) | ✅ 已触发 | — |
| 内容发布 (creator `PUT /creator/contents/:id/status`) | ✅ 已触发 | — |
| **模板编辑** (`PUT /creator/templates/*path`) | ❌ **未触发** | 编辑模板保存后站点不会更新 |
| **主题切换** (`PUT /creator/themes/activate`) | ❌ **未触发** | 切换主题后站点不会重建 |
| **Markdown 保存** (`PUT /creator/contents/:id/markdown`) | ❌ 未触发 (正确) | 草稿保存不应触发，发布时才触发 |
| Git Push Webhook | ✅ 已触发 | — |
| Build Rollback | ✅ 已触发 | — |

**结论**: 模板编辑和主题切换两个关键操作未触发 Build，用户反馈"编辑模板后站点不变"是真实 bug。

### 0.2 Build 触发缺少测试

当前 `internal/build/` 的测试覆盖:
- ✅ error_parser 单元测试 (8 cases)
- ✅ mq messages 单元测试 (6 cases)
- ✅ gitrepo 单元测试 (20 cases)
- ❌ **PublishBuild()** — 无测试
- ❌ **handler endpoints** (builds/notifications) — 无测试
- ❌ **webhook handler** — 无测试
- ❌ **集成测试**: 发布内容 → PublishBuild → build_jobs 记录 — 无测试

### 0.3 内容审核问题

**当前状态**: 创作者可以从 `draft` 直接跳到 `published`，无审核拦截。

**用户需求**:
1. Admin (主站) 侧: 配置主站内容和评论是否需要审核
2. Admin 对创作者全局: 配置所有创作者站点内容和评论是否需要审核
3. 特定站点: 单独设置审核要求、关闭站点、关闭特定内容访问 + 友好提示

**当前代码缺陷**:
- `allowedTransitions` 允许 `draft → published` (无条件)
- 评论审核是全局 `config.yaml` 配置 (`comment.moderation_required`)，无法按站点/内容粒度控制
- `tenants.status` 只有 `active`，缺少 `suspended`/`disabled` 等状态及友好提示

---

## 1. 设计方案

### 1.1 Build 触发补全

在 `WriteCreatorTemplate` 和 `ActivateTheme` 中接入 `buildPublisher`:

```
模板编辑保存 → buildPublisher.PublishBuild(tenantID, "template_edit")
主题切换    → buildPublisher.PublishBuild(tenantID, "theme_change", WithFullRebuild())
```

**实现涉及文件**:
- `internal/tenant/handler.go` — 新增 `buildPublisher` 字段，修改 `WriteCreatorTemplate` 和 `ActivateTheme`
- `cmd/server/main.go` — 传入 `buildPublisher` 给 tenant handler

### 1.2 审核体系架构

三层审核控制:

```
┌────────────────────────────────────────────────────────┐
│ Layer 1: 平台全局设置 (site_configs 表)                 │
│                                                        │
│  platform.content_moderation = true/false              │
│  platform.comment_moderation = true/false              │
│  creator.content_moderation_default = true/false       │
│  creator.comment_moderation_default = true/false       │
│                                                        │
│  管理入口: GET/PUT /admin/configs/:key                  │
│  权限: super_admin                                     │
└───────────────────────┬────────────────────────────────┘
                        │ 默认值下沉
                        ▼
┌────────────────────────────────────────────────────────┐
│ Layer 2: 站点级覆盖 (tenants 表新增字段)                │
│                                                        │
│  content_moderation  ENUM('inherit','required','off')   │
│  comment_moderation  ENUM('inherit','required','off')   │
│  status              ENUM('active','suspended','closed')│
│  suspend_reason      TEXT                               │
│                                                        │
│  管理入口: PUT /admin/tenants/:id/moderation            │
│  权限: admin+                                          │
└───────────────────────┬────────────────────────────────┘
                        │ 实际生效值 = resolve(平台默认, 站点覆盖)
                        ▼
┌────────────────────────────────────────────────────────┐
│ Layer 3: 内容级控制 (contents 表已有字段)               │
│                                                        │
│  status     = hidden                                    │
│  visibility = hidden                                    │
│  admin_note TEXT (新增) — 管理员关闭理由                  │
│                                                        │
│  管理入口: PUT /admin/contents/:id/status               │
│            PUT /admin/contents/:id/visibility           │
│  权限: admin+                                          │
└────────────────────────────────────────────────────────┘
```

### 1.3 审核决策逻辑

```go
// 内容发布审核判定
func needsContentModeration(platformCfg, tenant) bool {
    // 1. 站点被关闭 → 禁止发布
    if tenant.Status == "suspended" || tenant.Status == "closed" {
        return error("站点已被管理员关闭: " + tenant.SuspendReason)
    }

    // 2. 站点级覆盖
    switch tenant.ContentModeration {
    case "required": return true
    case "off":      return false
    case "inherit":  fallthrough
    default:
        // 3. 区分主站 vs 创作者站
        if tenant.ID == mainSiteTenantID {
            return platformCfg["platform.content_moderation"] == "true"
        }
        return platformCfg["creator.content_moderation_default"] == "true"
    }
}

// 评论审核判定 (同理)
func needsCommentModeration(platformCfg, tenant) bool {
    switch tenant.CommentModeration {
    case "required": return true
    case "off":      return false
    default:
        if tenant.ID == mainSiteTenantID {
            return platformCfg["platform.comment_moderation"] == "true"
        }
        return platformCfg["creator.comment_moderation_default"] == "true"
    }
}
```

### 1.4 状态机修改

**当前** (无审核):
```
draft → review → published
draft ────────→ published  ← 问题所在
```

**改为** (审核时拦截):
```
# 需要审核时:
draft → review → [管理员审核] → published
draft ────────→ review  (自动重定向，不允许跳过)

# 不需要审核时:
draft → published  (保持原样)
```

具体: 在 `UpdateStatus` 中，当创作者尝试 `draft → published` 且 `needsContentModeration() == true` 时:
- 自动将状态设为 `review` 而非 `published`
- 返回提示 "内容已提交审核，等待管理员审批"

管理员侧的 `review → published` 不受限。

### 1.5 站点关闭 + 友好提示

**tenant.status 扩展**:
- `active` — 正常
- `suspended` — 管理员临时冻结 (创作者看到提示，访客看到友好页面)
- `closed` — 管理员永久关闭

**tenant 新增字段**:
- `suspend_reason TEXT` — 关闭理由 (展示给创作者)
- `suspend_message TEXT` — 访客看到的友好提示 (默认: "该站点暂时无法访问")
- `content_moderation ENUM('inherit','required','off')` — 内容审核
- `comment_moderation ENUM('inherit','required','off')` — 评论审核

**行为**:

| tenant.status | 创作者登录 | 访客访问 | API 调用 | Build |
|---------------|-----------|---------|---------|-------|
| active | 正常 | 正常 | 正常 | 正常 |
| suspended | 可登录，看到提示 "您的站点已被暂停: {reason}" | 看到 `suspend_message` | 读取可用，写入被拦截 | 停止 |
| closed | 可登录，看到提示 | 看到 "该站点已关闭" | 全部拦截 | 停止 |

**内容级关闭**:
- `PUT /admin/contents/:id/status` → `hidden`
- 新增 `admin_note` 字段 → 管理员填写关闭理由
- 创作者看到: "该内容已被管理员隐藏: {admin_note}"
- 访客看到: 404

---

## 2. 数据库变更

### 2.1 Migration 007

```sql
-- =========================================================
-- Migration 007: 审核体系 + Build 触发
-- =========================================================

-- 1. tenants 表新增审核和管控字段
ALTER TABLE tenants
    ADD COLUMN content_moderation ENUM('inherit','required','off') NOT NULL DEFAULT 'inherit'
        COMMENT '内容审核: inherit=继承平台默认, required=强制审核, off=无需审核'
        AFTER per_page,
    ADD COLUMN comment_moderation ENUM('inherit','required','off') NOT NULL DEFAULT 'inherit'
        COMMENT '评论审核: 同上'
        AFTER content_moderation,
    ADD COLUMN suspend_reason TEXT NULL
        COMMENT '管理员关闭理由 (创作者可见)'
        AFTER comment_moderation,
    ADD COLUMN suspend_message TEXT NULL
        COMMENT '访客看到的友好提示'
        AFTER suspend_reason,
    MODIFY COLUMN status VARCHAR(20) NOT NULL DEFAULT 'active'
        COMMENT 'active|suspended|closed';

-- 2. contents 表新增管理员备注
ALTER TABLE contents
    ADD COLUMN admin_note TEXT NULL
        COMMENT '管理员隐藏/关闭理由 (创作者可见)'
        AFTER visibility;

-- 3. 平台全局审核配置 (种子数据)
INSERT INTO site_configs (config_key, config_value, value_type, description) VALUES
    ('platform.content_moderation', 'false', 'bool', '主站内容发布是否需要审核'),
    ('platform.comment_moderation', 'true', 'bool', '主站评论是否需要审核'),
    ('creator.content_moderation_default', 'false', 'bool', '创作者站点内容默认是否需要审核'),
    ('creator.comment_moderation_default', 'false', 'bool', '创作者站点评论默认是否需要审核')
ON DUPLICATE KEY UPDATE config_key = config_key;
```

### 2.2 ER 关系

```
site_configs (平台全局)
    platform.content_moderation = bool
    platform.comment_moderation = bool
    creator.content_moderation_default = bool
    creator.comment_moderation_default = bool
         │
         │ inherit
         ▼
tenants (站点级)
    content_moderation = inherit|required|off
    comment_moderation = inherit|required|off
    status = active|suspended|closed
    suspend_reason, suspend_message
         │
         │ 内容属于站点
         ▼
contents (内容级)
    status = draft|review|published|hidden|...
    admin_note = 管理员备注
```

---

## 3. API 变更

### 3.1 新增 API

| 端点 | 方法 | 说明 | 权限 |
|------|------|------|------|
| `/admin/tenants/:id/moderation` | PUT | 设置站点审核策略 | admin+ |
| `/admin/tenants/:id/suspend` | POST | 冻结/关闭站点 | admin+ |
| `/admin/tenants/:id/unsuspend` | POST | 恢复站点 | admin+ |
| `/admin/contents/:id/admin-note` | PUT | 设置管理员备注 (隐藏理由) | admin+ |

### 3.2 修改 API

| 端点 | 修改内容 |
|------|----------|
| `PUT /creator/contents/:id/status` | 增加审核拦截: 若需审核，`published` 自动改为 `review` |
| `PUT /creator/templates/*path` | 增加 `buildPublisher.PublishBuild()` |
| `PUT /creator/themes/activate` | 增加 `buildPublisher.PublishBuild()` |
| `POST /comments` | 评论审核改为按站点粒度判定 |
| `GET /site/:slug` | 检查 tenant.status，suspended/closed 返回友好提示 |
| `GET /site/:slug/contents` | 同上 |

### 3.3 请求/响应示例

**PUT /admin/tenants/:id/moderation**
```json
// Request
{
    "content_moderation": "required",
    "comment_moderation": "off"
}
// Response
{
    "code": 0,
    "data": {
        "id": 42,
        "content_moderation": "required",
        "comment_moderation": "off"
    }
}
```

**POST /admin/tenants/:id/suspend**
```json
// Request
{
    "status": "suspended",
    "reason": "违反平台内容政策第3条",
    "message": "该站点因违规暂时无法访问，如有疑问请联系管理员"
}
// Response
{
    "code": 0,
    "data": { "id": 42, "status": "suspended" }
}
```

**创作者发布时被拦截**
```json
// PUT /creator/contents/123/status  { "status": "published" }
// Response (审核模式下)
{
    "code": 0,
    "data": {
        "id": 123,
        "status": "review",
        "message": "内容已提交审核，等待管理员审批"
    }
}
```

**访客访问被冻结的站点**
```json
// GET /site/alice
{
    "code": 40301,
    "message": "该站点因违规暂时无法访问，如有疑问请联系管理员"
}
```

---

## 4. 涉及文件修改清单

| 文件 | 修改 |
|------|------|
| `internal/tenant/handler.go` | 新增 `buildPublisher` 字段；`WriteCreatorTemplate` / `ActivateTheme` 触发 Build；新增 suspend/moderation 端点；`PublicGetSite` 检查 status |
| `internal/tenant/model.go` | Tenant 新增 `ContentModeration`/`CommentModeration`/`SuspendReason`/`SuspendMessage` 字段 |
| `internal/tenant/service.go` | 新增 `SuspendTenant()`/`UnsuspendTenant()`/`UpdateModeration()` |
| `internal/content/service.go` | `UpdateStatus()` 增加审核拦截逻辑 |
| `internal/content/handler.go` | 传入审核判定依赖 |
| `internal/content/model.go` | Content 新增 `AdminNote` 字段 |
| `internal/comment/service.go` | `CreateComment()` 改为按站点粒度判定审核 |
| `internal/siteconfig/service.go` | 新增 `GetBool()` 快捷方法 |
| `cmd/server/main.go` | 传入 `buildPublisher` 给 tenant handler |
| `migrations/007_moderation.sql` | 新表字段 + 种子数据 |

---

## 5. 测试补全

### 5.1 Build 触发测试

| ID | 用例 | 预期 |
|----|------|------|
| BT-01 | 模板编辑后触发 Build | `WriteCreatorTemplate` 调用后，`build_jobs` 新增 reason=template_edit 记录 |
| BT-02 | 主题切换后触发 Build | `ActivateTheme` 调用后，`build_jobs` 新增 reason=theme_change, full_rebuild=true |
| BT-03 | 内容发布触发 Build | 状态变为 published → build_jobs 新增 reason=publish |
| BT-04 | 草稿保存不触发 Build | Markdown 保存 (draft) → 无 build_jobs 记录 |
| BT-05 | 站点冻结后不触发 Build | tenant.status=suspended → PublishBuild 返回错误或跳过 |

### 5.2 审核逻辑测试

| ID | 用例 | 预期 |
|----|------|------|
| MOD-01 | 全局审核=off, 站点=inherit → 创作者直接发布 | status 变为 published |
| MOD-02 | 全局审核=on, 站点=inherit → 创作者发布被拦截 | status 变为 review，返回提示 |
| MOD-03 | 全局审核=off, 站点=required → 创作者发布被拦截 | status 变为 review |
| MOD-04 | 全局审核=on, 站点=off → 创作者直接发布 | status 变为 published |
| MOD-05 | 管理员审核通过 review → published | status 变为 published，触发 Build |
| MOD-06 | 管理员驳回 review → hidden | status 变为 hidden |
| MOD-07 | 主站内容发布 (平台审核=on) | 拦截到 review |
| MOD-08 | 主站内容发布 (平台审核=off) | 直接 published |

### 5.3 站点管控测试

| ID | 用例 | 预期 |
|----|------|------|
| SUS-01 | 冻结站点 | tenant.status=suspended，suspend_reason 已设置 |
| SUS-02 | 访客访问冻结站点 | 返回 403 + suspend_message |
| SUS-03 | 创作者操作冻结站点 | 写入操作被拦截，读取正常 |
| SUS-04 | 解冻站点 | tenant.status=active，正常访问 |
| SUS-05 | 关闭特定内容 | contents.status=hidden + admin_note 已设置 |
| SUS-06 | 创作者查看被关闭的内容 | 看到 admin_note 理由 |

### 5.4 评论审核测试

| ID | 用例 | 预期 |
|----|------|------|
| CMT-01 | 站点评论审核=required | 评论状态 = pending |
| CMT-02 | 站点评论审核=off | 评论状态 = approved |
| CMT-03 | 站点=inherit, 全局=on | 评论状态 = pending |
| CMT-04 | 站点=inherit, 全局=off | 评论状态 = approved |

---

## 6. 实施阶段

### Step 1: Build 触发补全 (快速修复)
- 修改 `tenant/handler.go` 接入 buildPublisher
- 修改 `cmd/server/main.go` 传入 buildPublisher
- 补充 Build 触发测试

### Step 2: 数据库变更
- 创建 migration 007
- 更新 GORM model

### Step 3: 审核体系核心
- `internal/moderation/` 新包: 审核判定逻辑
- 修改 `content/service.go` UpdateStatus 增加拦截
- 修改 `comment/service.go` 按站点粒度判定

### Step 4: 站点管控 API
- 新增 suspend/unsuspend/moderation 端点
- 修改公共 API 检查 tenant.status

### Step 5: 测试
- 审核逻辑单元测试
- 站点管控集成测试
- Build 触发集成测试

---

请评审此设计文档，批准后我开始编码。
