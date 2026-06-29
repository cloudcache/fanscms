# 报告 11 · RBAC 职能化 + 创作者协作者 + 内容运营（精华/推荐/置顶）设计方案

> 状态：**设计文档（仅方案，未实现）**
> 范围：本文覆盖三块独立功能。每块可单独排期、单独上线。
> 决策依据（用户确认）：
> 1. 精华/推荐/置顶**创作者（管自己站）与平台管理员（管全局）都要**；
> 2. 作用域支持 **全局 / 一个或多个分类 / 一个或多个 tag**；
> 3. 本轮**先只出方案文档，不写代码**。
>
> **第二轮决策（已固化进本文）：**
> - **D1**：协作者**支持邀请未注册用户**（邮箱 + token，注册后自动入伙）→ 见 §B.3/§B.5。
> - **D2**：成员角色只有三档 **`admin`（站点管理员）/ `editor`（编辑）/ `author`（作者）** → 见 §B.3。
> - **D3**：平台运营作用域**不限于平台主站，而是面向全部租户的内容（跨租户聚合）** → 见 §C.2。
> - **D4**：精华/推荐/**置顶不靠改主题，而是在 build 时处理** → 见**全新 §C.4「构建期运营处理（详细设计）」**。
> - **D5**：财务数据**不脱敏**（finance 可见 PII）→ §A 第 5 岔路已关闭。

---

# Git 绑定（创作者 Git 同步）

> **✅ 已实现（修复既有断链 + 配置入口 + 安全加固；2026-06）**
>
> **现状勘察**：git 推送→克隆→构建的**执行链路本已实现**（`/webhooks/git`、`pkg/gitrepo` 真做 clone/fetch/checkout、build 执行器远程构建），但**用户侧绑定/配置入口只停留在设计文档**（无端点、无 UI）。更糟的是存在一个**既有断链**：迁移 `022` 把 git 配置从 `tenants` 拆到 `tenant_git_config` 并 DROP 了 `tenants.git_*` 列，而 `webhook.go` 仍读已删除的 `tenants.git_webhook_secret/git_sync_enabled` → **全新安装上 webhook 必 404**，功能端到端走不通。
>
> **本轮交付**：
> - **修断链**：`internal/build/webhook.go` 改读**规范表 `tenant_git_config`**（join tenants 校验未删除）。
> - **安全加固**：`verifySignature` 由「secret 为空则跳过校验」改为**空 secret 一律拒绝（fail closed）**；并在启用同步前强制要求已生成 secret——避免留下未鉴权的构建触发面（DoS/投毒）。
> - **配置服务**：`internal/tenant/git_config.go`（`GetGitConfig`/`SaveGitConfig`/`RotateGitWebhookSecret`/`MarkGitSynced`），写 `tenant_git_config`；启用同步需仓库地址 + 已有 secret。单测 `git_config_test.go`（默认值/启用前置校验/轮换/清空）全过。
> - **创作者端点**：`GET/PUT /creator/site/git`、`POST /creator/site/git/secret`（owner 作用域 via `getTenant`，能力 `action.git.config` 仅发 `creator`）。能力种子 → 迁移 `037` + init.sql。
> - **前端**：`/creator/settings/git` 页（仓库地址、分支、启用开关、Payload URL 复制、Secret 生成/轮换「仅显示一次」），创作者导航「Git 同步」入口（`menu.creator.settings.git` 门控）；`api.ts` + `GitConfig` 类型。`tsc` 通过。
> - **webhook 签名单测**：`internal/build/webhook_test.go`（空 secret 拒绝、GitHub HMAC 校验、GitLab token、无签名头拒绝）全过。
> - **MySQL 兼容**：init.sql + 037 在 **5.7.44 与 8.4.8** 均 `exit=0` 干净应用，`tenant_git_config` 表与 git 能力行均落库。
> - ⏳ 余项：私有仓库 deploy key（`tenant_git_config.deploy_key_enc` 列已留，UI/加密未接）；构建成功后回写 `last_synced_at/last_commit`（`MarkGitSynced` 已备，待 build 执行器调用）。

---

## 〇、现状核实（为什么要做）

| 主题 | 现状 | 结论 |
|---|---|---|
| 平台角色 | `roles` 种子：`super_admin / admin / editor / author / member`，迁移 003 追加 `creator`。`pkg/middleware/rbac.go` 的 `roleWeight` 同名 7 个。 | **`editor` 存在但仅作平台内容角色，无 `finance`（财务）角色。** |
| 能力系统 | `capability_catalog` + `role_capabilities` + `creator_plan_capabilities` 三表齐备；**创作者域**路由真实使用 `RequireCapability("action.xxx")`（见 `internal/tenant/handler.go`）。 | 创作者侧能力门控**是真的**；**后台（admin 侧）仍是扁平 `RequireRole("admin")`**，未按职能细分。 |
| 角色分配 | `internal/user`：`AdminUpdateUser`、`UpdateRoles(userID, roleIDs)`（多对多 `user_roles`）已存在。 | 角色可被管理员分配，**新增角色即可被指派**。 |
| 创作者协作者 | `collaborators` 仅是套餐配额数字；`internal/plangate/gate.go:195` 为 `// TODO: implement when collaborator system is built`；**无 `tenant_members` 成员表、无邀请流程**。 | 创作者**无法邀请某人当编辑**（确认缺口）。 |
| 内容运营 | `contents` 表**无 featured/recommended/pinned 任何字段**；taxonomy 仅 `categories`/`tags`（均 `tenant_id` 隔离）+ `content_categories`/`content_tags`。 | 加精华/推荐/置顶**完全没有**，更无按分类/tag 维度（确认缺口）。 |

---

# A. 财务角色 + 后台 RBAC 职能化

> **✅ 已实现（finance 角色 + 财务端点能力门控；2026-06）**
> - 迁移 `035_finance_role_and_admin_caps.sql` + init.sql：新增 `finance` 角色、`admin.action.finance.read/export`、`admin.action.withdrawal.review`、`admin.action.content.moderate/write` 能力，并发给 finance/editor。
> - 中间件 `pkg/middleware/admincap.go`：`RequireAdminCapability(code)` + 启动期 `InitAdminCapabilities(db)` 缓存（main.go 已接）；admin/super_admin 自动放行（向后兼容）。`finance` 加入 `roleWeight`（权重=1，正交角色，仅靠能力获权）。单测 `admincap_test.go` 通过。
> - 路由切换：钱包/收益/充值列表 + 订单 → `admin.action.finance.read`；提现列表 → finance.read；提现批准/拒绝 → `admin.action.withdrawal.review`（保留职责分离：创作者无此能力）。
> - 前端：用户管理新增「财务」角色可选/标签；`admin/layout.tsx` 放行 finance 并仅展示资金类菜单（后端才是真正边界）。`tsc` 通过。
> - ⏳ 余项：editor 的后台内容审核 UI（能力已种子，后台内容审核路由未切换——editor 目前经创作者域管理内容，且与 B 协作者的租户归属相关）；finance 导出报表 UI。

## A.1 目标
- 新增 **`finance`（财务）** 角色：能看/导出资金数据、审批提现、查订单/充值/收益，但**不能**改内容、改用户角色、改系统配置。
- 把后台扁平的 `RequireRole("admin")` 升级为**按能力门控**，使 `editor`/`finance` 等职能角色可被精确授权（admin/super_admin 仍默认全通）。
- **不破坏现状**：admin/super_admin 自动拥有全部后台能力；本次只是把"谁能进财务端点"从"角色名"改成"能力"，并给 finance 角色发对应能力。

## A.2 数据模型（迁移：`migrations/034_finance_role_and_admin_caps.sql`）

```sql
-- 1) 新增 finance 角色
INSERT IGNORE INTO roles (name, description) VALUES
    ('finance', '财务：查看资金/订单/收益、审批提现，不可改内容与权限');

-- 2) 登记后台（admin 域）能力到 capability_catalog（layer=action, scope=global）
INSERT IGNORE INTO capability_catalog (code, name, layer, resource, operation, scope, description) VALUES
    -- 财务域
    ('admin.action.finance.read',        '查看资金数据',   'action', 'finance',     'read',    'global', '钱包/订单/充值/收益列表与详情'),
    ('admin.action.finance.export',      '导出资金数据',   'action', 'finance',     'export',  'global', '导出对账/报表'),
    ('admin.action.withdrawal.review',   '审批提现',       'action', 'withdrawal',  'review',  'global', '提现批准/拒绝'),
    -- 内容运营域（编辑）
    ('admin.action.content.moderate',    '内容审核/运营',  'action', 'content',     'moderate','global', '隐藏/恢复/审核/精选等'),
    ('admin.action.content.write',       '后台编辑内容',   'action', 'content',     'write',   'global', '后台代编辑/发布'),
    -- 高危（仅 super_admin）
    ('admin.action.rbac.manage',         '管理角色与能力', 'action', 'rbac',        'manage',  'global', '改用户角色/能力映射'),
    ('admin.action.system.config',       '系统配置',       'action', 'system',      'config',  'global', '平台级配置');

-- 3) 角色 → 能力映射
INSERT IGNORE INTO role_capabilities (role_name, capability_code, effect) VALUES
    -- finance：只给资金域
    ('finance', 'admin.action.finance.read',      'allow'),
    ('finance', 'admin.action.finance.export',    'allow'),
    ('finance', 'admin.action.withdrawal.review', 'allow'),
    -- editor：给内容运营域（与现有创作者域能力叠加）
    ('editor',  'admin.action.content.moderate',  'allow'),
    ('editor',  'admin.action.content.write',     'allow');
-- 注：admin / super_admin 不逐条登记，由中间件"超级通行"判定（见 A.3）。
```

> 说明：`capability_catalog` 现有唯一键是 `code`，新 code 用 `admin.` 前缀与创作者域 `action.`/`menu.` 区分，避免污染创作者能力树。

## A.3 鉴权中间件（`pkg/middleware/rbac.go` 扩展）

新增一个**后台能力**中间件（与创作者域的 `tenant.RequireCapability` 并列，但作用于平台角色）：

```go
// RequireAdminCapability 校验当前用户的平台角色是否拥有某后台能力。
// super_admin / admin 视为拥有全部后台能力（向后兼容）。
func RequireAdminCapability(code string) gin.HandlerFunc {
    return func(c *gin.Context) {
        roles := rolesFromContext(c)                 // []string，来自 JWT/用户
        if hasAnyRole(roles, "super_admin", "admin") {
            c.Next(); return
        }
        if capStore.RoleHasCapability(roles, code) { // 查 role_capabilities 缓存
            c.Next(); return
        }
        c.AbortWithStatusJSON(403, gin.H{"error": "forbidden", "need": code})
    }
}
```

- `capStore` 在启动时一次性把 `role_capabilities` 装入内存 map（`role_name -> set<code>`），变更时失效即可（量极小）。
- **高危操作单独收紧**：`withdrawal approve/reject`、`rbac.manage`、`system.config` 仍可叠加 `RequireRole("super_admin")` 做双保险（与现状一致）。

## A.4 路由改造对照（不改 handler 逻辑，仅换门控）

| 端点 | 现状 | 改为 |
|---|---|---|
| `GET /admin/wallets*`、`/creator-earnings`、`/recharge-orders` | `RequireRole("admin")` | `RequireAdminCapability("admin.action.finance.read")` |
| `GET /admin/orders`、`/subscription-products`(只读) | `RequireRole("admin")` | `admin.action.finance.read` |
| `POST/PUT /admin/subscription-products*` | `RequireRole("admin")` | `admin.action.finance.export` 或保留 admin（产品配置属管理，不发 finance） |
| 提现批准/拒绝 | `RequireRole("super_admin")` | `RequireAdminCapability("admin.action.withdrawal.review")` + 保留 super_admin 双保险 |
| 内容隐藏/恢复/审核 | `RequireRole("admin")` | `admin.action.content.moderate` |
| `/admin/audit-logs` | `RequireRole("admin")` | 保留 admin（审计属管理） |
| 角色/能力变更 | `RequireRole("super_admin")` | `admin.action.rbac.manage`（仅 super_admin 持有） |

> 迁移策略：**逐文件替换**，admin/super_admin 行为完全不变（中间件超级通行），所以可灰度、可回退。

## A.5 前端
- 用户管理页角色多选里出现 `finance`（自动，来自 `/roles`）。
- 后台侧边栏按能力裁剪：`finance` 用户只看到「财务/订单/提现/收益」菜单（基于 `role_capabilities` 下发的 `menu.*`，可后续补 `menu.admin.finance.*` 能力）。
- 前端仅"隐藏不可见菜单"，**真正鉴权在后端**。

## A.6 工作量 / 风险
- 工作量：**中**（1 个迁移 + 1 个中间件 + 缓存装载 + 约 20 处路由替换 + 前端菜单裁剪）。
- 风险：**低**。中间件对 admin/super_admin 放行，纯增量；可逐端点切换。
- 测试：中间件单测（finance 能进财务、不能进内容；editor 反之；admin 全通）。

---

# B. 创作者协作者（邀请某用户当编辑）

> **✅ 已完整实现（基座 + 前端 + 内容访问桥；2026-06）**
> - ✅ **已完成（安全、自包含）**：迁移 `036_tenant_members.sql` + init.sql（`tenant_members` / `tenant_member_invites` + 能力种子 `menu.creator.members`/`action.collaborator.read|manage`）；`internal/collab`（model/repo/service/handler）：邀请（**支持未注册邮箱** + token + 邮件 logMailer 回退）、接受（**校验账号邮箱==邀请邮箱**防 token 盗用）、成员列表/改角色/移除、撤销邀请、`/me/tenants` 切站列表；`collaborators` 配额接通 `plangate/gate.go`（成员+待接受邀请计数）。路由：`/creator/members*`、`/creator/invites*`（owner，能力门控）、公开 `GET /invite/:token`、认证 `POST /invite/accept`、`GET /me/tenants`。单测 `internal/collab/service_test.go` 全通过。
> - ✅ **Slice 2a 前端已完成（owner/受邀人管理闭环可用）**：`/creator/team`（邀请[支持未注册邮箱]、成员列表、改角色、移除、撤销邀请）+ 创作者导航「团队协作」入口（能力 `menu.creator.members` 门控）+ `/invite/accept`（校验邀请、未登录引导登录/注册并预填邮箱、邮箱不符提示、接受）。`api.ts`/类型已补。`tsc` 通过。**owner 邀请 → 受邀人接受 → 成为 active 成员 → `/me/tenants` 可见** 全链路可用。
> - ✅ **Slice 2b 内容访问桥已完成（受邀成员可按租户内角色真正编辑站主内容）**：
>   - **勘清架构**：创作者内容 CRUD 实际在 **`/creator/contents`**（`internal/creator`，creatorGroup），已天然按租户隔离——`GetByUUIDForTenant(active tenant)` 保证**跨租户取不到内容**。
>   - **`internal/collab/middleware.go::CreatorAccess(db)`**（替换 `RequireCreator` + 原 inline 解析）：解析**生效租户**（自有站 / 经 `X-Tenant-ID` 的受邀站 / 平台 admin override）+ **成员角色**入上下文；对受邀成员**将请求角色覆盖为其成员角色**——这关键地**杜绝了"平台 creator 被邀为 author 却拿到宿主站 creator 能力"的越权**（能力/角色检查自此用成员角色）。8 个单测覆盖（owner/editor/author 成员/挂起/非成员/无站/平台 admin/bootstrap）全过。
>   - `getCreatorTenantID` 改用上下文生效租户；`canAccessContent` 按成员角色判定（owner/admin/editor 改全站，author 仅改自己），并**修复了既有隐患**（平台 role=creator 的站主权重<editor 时本无法编辑他人内容）。批量删/改状态已逐条走 `canAccessContent`。
>   - **前端**：`api.ts` 在 `/creator/*` 请求带 `X-Tenant-ID`（来自 `active_tenant_id`）+ `setActiveTenant/getActiveTenant`；`SiteSwitcher` 站点切换器（自有站 + 受邀站，`/me/tenants` 现含自有站）已挂创作者顶栏。`tsc` 通过。
>   - ⚠️ **诚实保留**：鉴权决策已单测覆盖；但端到端跨租户隔离回归**建议在 MySQL staging 跑一次集成用例**（本机为 sqlite，不替代）。

## B.1 目标
- 创作者可邀请用户（按 email）加入**自己的租户**，**支持邀请未注册用户**（D1）：邮箱 + token，受邀人注册后自动入伙。
- 成员三档角色（D2）：
  - **`admin`（站点管理员）**：管该租户全部内容 + 成员 + 站点设置；**不可**删除站点 / 转移所有权 / 改账单订阅（这些仍归 owner）。
  - **`editor`（编辑）**：可编辑发布该租户**任意**内容；不可管成员/设置。
  - **`author`（作者）**：仅管 `author_id = 自己` 的内容。
- 受套餐配额 `collaborators` 限制（接通 `plangate/gate.go:195` 的 TODO）。
- 被邀请者登录后可在「我协作的站点」间切换，进入后按其在该租户的角色获得能力。

## B.2 核心难点（必须先认清）
当前模型假设 **"一个用户 = 拥有 0/1 个自己的租户"**；租户上下文（`pkg/tenantctx` + gormtenant 插件）按"所有者"解析。协作者意味着 **"一个用户可属于多个非自有租户，且在每个租户里角色不同"**。因此需要：
1. **成员表**（用户↔租户↔角色）；
2. **租户上下文解析**改为"当前活跃租户 = 自有租户 ∪ 受邀租户"，并校验成员身份；
3. **内容鉴权**：`editor` 成员可改该租户内容，`author` 成员仅改 `author_id = 自己` 的内容。

## B.3 数据模型（迁移：`migrations/035_tenant_members.sql`）

```sql
CREATE TABLE IF NOT EXISTS tenant_members (
    id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id   BIGINT UNSIGNED NOT NULL,
    user_id     BIGINT UNSIGNED NOT NULL,
    role        ENUM('admin','editor','author') NOT NULL DEFAULT 'author',
    status      ENUM('active','suspended','revoked') NOT NULL DEFAULT 'active',
    invited_by  BIGINT UNSIGNED NOT NULL,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_tenant_user (tenant_id, user_id),
    KEY idx_member_user (user_id),
    KEY idx_member_tenant (tenant_id),
    CONSTRAINT fk_member_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CONSTRAINT fk_member_user   FOREIGN KEY (user_id)   REFERENCES users(id)   ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
-- 注：成员"待接受"阶段不进本表——见 invites。只有接受后才落 tenant_members(active)。

-- 邀请（D1：支持未注册邮箱）。已注册/未注册统一走 token；注册后自动入伙。
CREATE TABLE IF NOT EXISTS tenant_member_invites (
    id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id   BIGINT UNSIGNED NOT NULL,
    email       VARCHAR(255) NOT NULL,
    role        ENUM('admin','editor','author') NOT NULL DEFAULT 'author',
    token       VARCHAR(64) NOT NULL,           -- 随机不可猜，发邮件链接
    status      ENUM('pending','accepted','revoked','expired') NOT NULL DEFAULT 'pending',
    expires_at  DATETIME NOT NULL,
    accepted_at DATETIME NULL,
    accepted_by BIGINT UNSIGNED NULL,           -- 接受时落具体 user_id
    invited_by  BIGINT UNSIGNED NOT NULL,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_invite_token (token),
    KEY idx_invite_tenant (tenant_id),
    KEY idx_invite_email (email)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

## B.4 接口（创作者域，归在 `internal/tenant` 或新 `internal/collab`）

| 方法 | 路由 | 能力 | 说明 |
|---|---|---|---|
| GET | `/creator/members` | `action.collaborator.read`(新) | 列出本站成员+待接受邀请 |
| POST | `/creator/members/invite` | `action.collaborator.manage`(新) | body `{email, role}`；**先查配额** `gate.CanUseFeature(tenant,"collaborators")`，超额拒绝；发邮件（复用 J2 的 `Mailer`） |
| DELETE | `/creator/members/:id` | `action.collaborator.manage` | 移除成员 / 撤销邀请 |
| PUT | `/creator/members/:id/role` | `action.collaborator.manage` | 改成员角色 |
| GET | `/invite/:token` | 公开 | 校验 token 有效性，返回站点名+角色+邀请邮箱（供接受页展示） |
| POST | `/invite/:token/accept` | 认证用户 | 已登录用户接受：校验 token、`invite.email` 与当前账号一致（或允许任意登录账号，按 §B.5 决策）→ 落 `tenant_members(active)`，置 invite `accepted` |
| GET | `/me/tenants` | 认证用户 | 「我拥有的 + 我协作的」租户列表，供前端切站 |

**未注册用户接受流程（D1）**：
1. 创作者邀请 email（未注册）→ 落 `tenant_member_invites(pending)` + 发邮件含 `…/invite/<token>`。
2. 受邀人点链接 → 前端 `/invite/accept?token=` → 若未登录，引导**注册/登录**（注册表单预填 invite.email）。
3. 注册/登录成功后调 `POST /invite/:token/accept` → 校验通过则落 `tenant_members(active)`，invite 置 `accepted`。
4. 校验项：token 未过期、status=pending；**注册邮箱必须等于 invite.email**（防止 token 泄露被他人占用）。

新增创作者能力登记到 `capability_catalog`，并发给 `creator`（站主默认可管协作者）：
```sql
INSERT IGNORE INTO capability_catalog (code,name,layer,resource,operation,scope,quota_key,description) VALUES
 ('action.collaborator.read','查看协作者','action','collaborator','read','tenant',NULL,''),
 ('action.collaborator.manage','管理协作者','action','collaborator','manage','tenant','collaborators','邀请/移除/改角色');
INSERT IGNORE INTO role_capabilities (role_name,capability_code,effect) VALUES
 ('creator','action.collaborator.read','allow'),
 ('creator','action.collaborator.manage','allow');
```

## B.5 租户上下文与内容鉴权改造（关键）
1. **活跃租户解析**：登录态新增"当前租户"（header `X-Tenant-ID` 或会话）。解析时校验：`tenant.owner_id == user` **或** `tenant_members(tenant_id,user_id,status=active)` 存在；否则 403。
2. **gormtenant 插件**：活跃租户写入 `tenantctx`，DB 查询自动按 `tenant_id` 收敛——协作者读写自动落在该租户，**无需逐 handler 改 SQL**。
3. **内容写权限**（service 层细化）：
   - 站主(owner) / `admin` 成员 / `editor` 成员：可改该租户**任意**内容；
   - `author` 成员：仅当 `content.author_id == user`。
   - **成员/设置管理**（邀请、改角色、站点设置）：owner 与 `admin` 成员可做；`editor`/`author` 不可。
   - **账单/订阅/删除站点/转移所有权**：仅 owner。
4. **配额接通** `plangate/gate.go:195`：
   ```go
   case "collaborators":
       var n int64
       db.Model(&TenantMember{}).Where("tenant_id=? AND status IN ('invited','active')", tenantID).Count(&n)
       return f.Collaborators < 0 || int(n) < f.Collaborators
   ```

## B.6 前端
- 创作者设置新增「团队 / 协作者」页：成员列表、邀请（email+角色）、改角色、移除、待接受邀请。
- 顶部站点切换器（拥有的+协作的）。
- 邀请接受页 `/invite/accept?token=...`。

## B.7 工作量 / 风险
- 工作量：**大**（2 迁移 + 成员 CRUD + 邀请/邮件 + 上下文解析改造 + 内容鉴权细化 + 前端团队页+切站器）。
- 风险：**中高**——触及租户上下文与鉴权核心路径，需重点测试"协作者越权/串租户"。
- 建议**最后做**，且单独一轮 review。

---

# C. 内容运营：精华 / 推荐 / 置顶（按全局 / 多分类 / 多 tag）

> **✅ 已实现（创作者侧 + 构建注入；2026-06）**
> - 后端：`internal/curation`（model/repo/service/handler）+ 迁移 `034_content_curations.sql` + init.sql 表与能力种子 + 路由 `/creator/contents/:id/curations`、`/creator/curations[/reorder]` 与 `/admin/...` 平台版。能力 `action.curation.manage` 发给 creator/editor。单测 `internal/curation/service_test.go` 通过。
> - **构建注入（D4，已按"front matter 参数 + weight"重做）**：curation 在 build 时落为**每篇内容的属性**——置顶→`weight`（Hugo/Go SSG 列表按权重原生排序，pinned 浮顶），精华/推荐/置顶→`featured/recommended/pinned` 参数。**两条引擎线都消费**：
>   - **Hugo 线**：`internal/build/content_exporter.go` 把 `weight`/`featured`/`recommended`/`pinned` 写进每篇内容 front matter；`executor.go` 用 `LoadContentCurationParams` 给 prefetch 记录补属性。Hugo 用 `weight` 原生排序，主题用 `.Params.featured` 渲染徽标/高亮，**CSS 随主题**。
>   - **Go SSG 线**：`render` 包给 `ContentRecord`/`PageSummary`/`PageContext` 加 `Weight`+`Featured/Recommended/Pinned`；list/index 用 `sortByWeight` 排序，单页 `stampCurationParams` 注入 `.Params`。
>   - 作用域：全局精华/推荐/置顶 → 页面级参数（list/index/单页通用）；按分类/tag 的置顶 → Go SSG 分类/标签页按 `pinnedScope` 逐 term 排序（DB 构建时）。`data/curations.json` 作为可选富数据保留。
>   - 单测 `internal/render/curation_test.go`（`sortByWeight`/`stampCurationParams`/…）通过。
> - 前端：`api.ts`（creator/admin get+set）+ 类型 `CurationItem/CurationEntry` + 组件 `CurationModal.tsx`，已接入创作者内容列表「运营」按钮（桌面+移动）。`tsc --noEmit` 通过。
> - ⏳ 余项：平台聚合构建（跨租户 `/discover/*`，§C.4.4，框架已留）；reorder 拖拽面板 UI（API 已具备）；admin 平台运营前端入口；**默认主题加 `.Params.featured`/`.Pinned` 徽标样式**（CSS 随主题——基础已就绪，按主题补样式即可）。
> - ⚠️ 注：`internal/render` 另有 `.Paginate/.Site.GetPage`、`internal/build` Hugo E2E 既有失败（与本功能无关，前者原被编译失败掩盖），已单列待办。

## C.1 目标
- **创作者**对**自己站点**的内容、**平台管理员**对**平台聚合**的内容，都可设置三种运营标记：
  - `featured`（精华/精选）
  - `recommended`（推荐）
  - `pinned`（置顶）
- **作用域**：每条标记可指定
  - `global`（全站/全平台），或
  - 一个或多个**分类**（`category`），或
  - 一个或多个 **tag**。
- 同一篇内容可同时有多条标记（如：在分类 A 置顶 + 全局精华）。
- 运营结果在**构建/模板**侧可被取用（首页精选区、分类页置顶等）。

## C.2 设计选型：带作用域的"精选条目表"（非布尔列）
因为要"按某个/多个分类或 tag"，单纯在 `contents` 加 3 个布尔列无法表达作用域。采用**精选条目表** `content_curations`：一行 = (内容, 类型, 作用域)。

```sql
-- 迁移：migrations/036_content_curations.sql
CREATE TABLE IF NOT EXISTS content_curations (
    id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    content_id  BIGINT          NOT NULL,
    -- owner：区分"创作者站内运营"与"平台全局运营"
    owner_type  ENUM('creator','platform') NOT NULL,
    tenant_id   BIGINT UNSIGNED NOT NULL DEFAULT 0,   -- creator 运营时=站点；platform 运营=0
    kind        ENUM('featured','recommended','pinned') NOT NULL,
    -- 作用域
    scope_type  ENUM('global','category','tag') NOT NULL,
    scope_id    INT             NULL,                 -- creator 运营：本站 category.id / tag.id；global 时 NULL
    scope_key   VARCHAR(128)    NULL,                 -- platform 运营：跨租户按 slug 匹配（见 D3）；creator 运营冗余存 slug 便于构建
    sort_order  INT             NOT NULL DEFAULT 0,   -- 同一作用域内排序（置顶用）
    starts_at   DATETIME        NULL,                 -- 可选：定时上/下架运营位
    ends_at     DATETIME        NULL,
    created_by  BIGINT UNSIGNED NOT NULL,
    created_at  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    -- 同一(内容,owner,租户,类型,作用域)唯一，避免重复精选
    UNIQUE KEY uk_curation (content_id, owner_type, tenant_id, kind, scope_type, scope_id, scope_key),
    KEY idx_curation_lookup (owner_type, tenant_id, kind, scope_type, scope_id, sort_order),
    KEY idx_curation_content (content_id),
    CONSTRAINT fk_curation_content FOREIGN KEY (content_id) REFERENCES contents(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

设计要点：
- **多分类/多 tag = 多行**：在分类 3、7 置顶 → 写 2 行（scope_type=category, scope_id=3/7）。前端一次提交、后端拆成多行 upsert。
- `owner_type` 区分创作者与平台运营，**互不覆盖**（创作者在自己站设的精华，与平台首页推荐互不影响）。
- **创作者运营**：`owner_type='creator'`，`tenant_id=站点`，受 gormtenant 隔离自动只看本站；`scope_id` 指向本站 `categories.id`/`tags.id`，`scope_key` 冗余存其 slug（供构建直接用）。
- **平台运营（D3：面向全部租户）**：`owner_type='platform'`，`tenant_id=0`，走 admin 能力。
  - `global` 作用域 = **全部租户所有已发布内容**的平台精选池。
  - `category`/`tag` 作用域 = **按 `scope_key`(slug) 跨租户匹配**——因为分类/tag 是租户内隔离的（同名 slug 在不同租户是不同行），平台维度只能按 slug 归并（如所有租户的 `tech` tag 聚成一个平台话题）。故平台运营**不存 scope_id，只存 scope_key**。
  - 被运营的 `content_id` 可来自任意租户（该表不强制 content 与 tenant_id 同租户；平台行 tenant_id=0 仅表示"平台所有者"）。
- `starts_at/ends_at` 给运营位"定时上下架"，可选先不接 UI（接 UI 后由构建期按当前时间过滤）。

## C.3 接口

### 创作者域（管自己站，能力 `action.curation.manage`，发给 creator/editor）
| 方法 | 路由 | 说明 |
|---|---|---|
| GET | `/creator/contents/:id/curations` | 查某篇的运营标记 |
| PUT | `/creator/contents/:id/curations` | 整体设置：body `{ items:[{kind, scope_type, scope_id}], ... }`，后端 diff 后增删 |
| GET | `/creator/curations?kind=featured&scope_type=category&scope_id=3` | 列某作用域下的精选（用于排序面板） |
| PUT | `/creator/curations/reorder` | body `{kind,scope_type,scope_id, ordered_content_ids:[...]}` 更新 `sort_order` |

### 平台域（管全局，能力 `admin.action.content.moderate`）
| 方法 | 路由 | 说明 |
|---|---|---|
| GET/PUT | `/admin/contents/:id/curations` | `owner_type=platform, tenant_id=0`；作用域用 `scope_key`(slug)，**不用 scope_id** |
| GET | `/admin/curations?...` / `PUT /admin/curations/reorder` | 平台精选排序（跨租户聚合，见 §C.4.4） |

能力登记：
```sql
INSERT IGNORE INTO capability_catalog (code,name,layer,resource,operation,scope,description) VALUES
 ('action.curation.manage','内容运营(精华/推荐/置顶)','action','curation','manage','tenant','创作者站内运营');
INSERT IGNORE INTO role_capabilities (role_name,capability_code,effect) VALUES
 ('creator','action.curation.manage','allow'),
 ('editor','action.curation.manage','allow');
-- 平台侧复用 A 节的 admin.action.content.moderate
```

## C.4 构建期运营处理（详细设计，D4）

**原则（D4）**：运营效果**不依赖修改主题模板**，而是在 build 期对"喂给 Hugo 的内容"做处理，使**任意主题**用其原生排序/列表能力即可呈现置顶/精选/推荐。后端是唯一真相源，主题零改动是底线；主题若愿意做更漂亮的展示位则是"锦上添花"，非必需。

### C.4.0 现有构建链回顾（先对齐落点）
`internal/render/ssg.go` 把每条内容物化为 Hugo content 树的一个文件（带 front matter）+ goldmark 正文；build worker 跑 `hugo` 生成静态站。**运营处理的注入点 = 物化 front matter 的那一步之前**——即给每篇内容计算"运营附加 front matter"，以及生成站点级 `data/` 文件。

### C.4.1 三种运营标记 × 构建期实现机制

| 标记 | 期望效果 | 构建期机制（主题零改） | 备注 |
|---|---|---|---|
| **pinned 置顶** | 在某列表（全站列表 / 某分类 / 某 tag）里排到最前 | 写 **Hugo 排序权重** front matter | Hugo 列表默认排序为 `weight ↑ → date ↓`，设了 weight 的页天然排在最前。见 C.4.2 |
| **featured 精华** | 进入"精选"集合，可在专门列表页展示 | build 把内容**额外归入一个生成的 Hugo taxonomy `featured`**（term=作用域）；Hugo 自动产出 `/featured/<term>/` 列表页 | 用 Hugo 内置 taxonomy → 自动有列表页，无需主题新模板 |
| **recommended 推荐** | 同上，独立"推荐"集合 | 生成 taxonomy `recommended`（term=作用域） | 同上 |

> 关键洞见：**置顶 = 排序权重；精华/推荐 = 生成 taxonomy**。两者都是 Hugo 原生能力，任何主题都自带 `_default/list.html` / `taxonomy.html`，因此**零主题改动即可见**。

### C.4.2 置顶 → 排序权重（含"按作用域"的难点与解法）

Hugo 的页面权重有两类：
- **全局权重** front matter `weight: N`：影响该页出现在**所有**列表里的排序。
- **分项权重** front matter `<taxonomy>_weight: N`（如 `categories_weight`、`tags_weight`）：影响该页在**该 taxonomy 的 term 列表**里的排序。

映射规则（build 期对每篇内容计算）：

| 置顶作用域 | 写入的 front matter | 效果 |
|---|---|---|
| `global` | `weight: <序号>`（如 10,20,30…） | 全站列表（首页/section）置顶 |
| `category`（一个或多个 term） | `categories_weight: <序号>` | 在**所有所属分类**的列表里置顶 |
| `tag` | `tags_weight: <序号>` | 在所属 tag 列表里置顶 |

**已知限制（必须诚实记录）**：Hugo 的 `<taxonomy>_weight` 是**单值**——一篇内容在"分类 A 与分类 B"只能用同一个 categories_weight，**无法对 A、B 给不同名次**。
- 95% 场景（同一篇在多个分类都希望靠前）该限制无影响。
- 若确需"分类 A 第 1、分类 B 第 5"这种**逐 term 独立排序**：回退到 C.4.3 的 **data 文件方案**（`data/curations.json` 里按 term 存有序 id 列表），由一个**我们随主题分发的可选 partial** 渲染该 term 列表。此为唯一需要主题协作的边角场景，默认不启用。

权重序号生成：取 `content_curations.sort_order`，build 期归一化为 `(sort_order+1)*10`（留间隙便于插入）；未参与置顶的页不写 weight（Hugo 视为 0/未设 → 排在有 weight 的之后，按 date）。

### C.4.3 精华/推荐 → 生成 taxonomy + data 文件（双写）

build 期对每篇内容追加 taxonomy 词条到 front matter，并在站点 `hugo.toml` 注入 taxonomy 定义：

```toml
# build 期合并进生成的 hugo 配置
[taxonomies]
  category = "categories"
  tag      = "tags"
  featured = "featured"      # 新增
  recommended = "recommended" # 新增
```

front matter 示例（某篇"全局精华 + 在 tech 分类推荐"）：
```yaml
featured: ["global"]            # term：global / cat:<slug> / tag:<slug>
recommended: ["cat:tech"]
featured_weight: 10             # 精选集合内排序
recommended_weight: 20
```
- term 命名约定：`global` / `cat:<slug>` / `tag:<slug>`，使"按分类/tag 的精选"成为 taxonomy 的不同 term，Hugo 自动产出 `/featured/cat-tech/` 等列表页。
- **同时**生成站点级 `data/curations.json`（富信息，给愿意做首页精选区的主题用，可选）：
```jsonc
{
  "featured":    { "global": [ {"title","url","excerpt","cover","date"}, ... ],
                   "cat:tech": [ ... ] },
  "recommended": { "global": [ ... ] },
  "pinned":      { "global": [ ... ], "cat:tech": [ ... ], "tag:go": [ ... ] }
}
```
主题零改 → 用 `/featured/<term>/` 原生列表页即可；主题愿意美化 → `range $.Site.Data.curations.featured.global`。

### C.4.4 平台聚合构建（D3：跨租户）

平台运营（owner_type=platform）需要一次**跨租户聚合构建**，产物落到**平台主站**（或独立的"发现/discover"站点）：
1. 新增一个 **平台聚合 build 任务**（与单租户 build 并列）：查询 `content_curations(owner_type='platform')` + 对应 `content_id`（可跨租户）。
2. 因内容来自不同租户，**正文/URL 需用各自租户的已发布产物**——聚合站只做**索引/卡片**（标题、摘要、封面、跳转到源租户站点的绝对 URL），不重渲染正文。即生成 `data/platform_curations.json` + 由 Hugo 生成 `/discover/featured/<term>/` 等聚合列表页（卡片含跨站外链）。
3. `category`/`tag` 作用域按 `scope_key`(slug) 跨租户归并：同名 slug 的内容聚到同一平台 term。
4. 触发：任一租户内容发布/下线，或平台运营变更 → 标记聚合站 dirty → 重建（可低频/定时，聚合站对实时性要求低）。

### C.4.5 增量与触发
- **创作者运营变更** → 仅该租户站 dirty → 复用现有单租户增量 build。
- **平台运营变更 / 跨租户内容状态变更** → 平台聚合站 dirty。
- 运营写操作后由 service 发构建事件（复用现有 RabbitMQ build 流水线 + `dirty` 机制），**不新增构建系统**。
- `starts_at/ends_at` 若启用：构建期按"当前时间"过滤生效条目；并需一个定时任务在边界时刻触发重建（与"定时发布"调度器可共用，属二期）。

### C.4.6 落点小结（实现时改哪里）
| 文件/模块 | 改动 |
|---|---|
| `internal/render/ssg.go`（物化 front matter 处） | 注入 `weight`/`<tax>_weight`/`featured`/`recommended` 等运营 front matter |
| build 配置生成处 | 注入 `featured`/`recommended` taxonomy 定义 |
| `internal/render`（站点数据生成） | 产出 `data/curations.json` |
| 新增 平台聚合 build 任务 | 产出 `data/platform_curations.json` + `/discover/*` 聚合页 |
| 新增 `internal/curation`（service/repo） | CRUD + reorder + 供构建查询 + 发 dirty 事件 |

> 结论：**置顶纯靠 build 期 front-matter 权重，精华/推荐靠 build 期生成 taxonomy**——主题零改动即生效；`data/curations.json` 作为可选富数据供主题美化。唯一需主题协作的是"同篇在不同 term 要不同名次"的边角场景。

## C.5 前端
- **创作者**：文章编辑页/列表加「运营」操作——弹窗选择 `精华/推荐/置顶` × 作用域（全局 / 选择分类(多选) / 选择 tag(多选)）；另设「精选排序」面板（拖拽 `sort_order`）。
- **管理员**：内容管理列表加同款运营操作（owner=platform）+ 平台精选排序页。

## C.6 工作量 / 风险
- 工作量：**中**（1 迁移 + curation CRUD/reorder + **构建期 front-matter/taxonomy 注入** + 平台聚合 build 任务 + 前端运营弹窗与排序）。**主题零改动**（D4），无主题工作量。
- 风险：**中**——后端独立可验证；不确定性集中在"build 期 front-matter 注入"与"平台聚合构建"两处，建议先用一个 fixture 站点验证 Hugo 的 `weight`/`<tax>_weight`/生成 taxonomy 行为符合预期。
- 可**先做**（相对独立，价值直观）。

---

## 三、实施顺序建议（供排期参考）

| 阶段 | 内容 | 体量 | 依赖 | 备注 |
|---|---|---|---|---|
| 1 | **C 内容运营** | 中 | 无 | 相对独立、价值直观；后端 + build 期注入（主题零改），创作者侧先行、平台聚合随后 |
| 2 | **A 财务角色/后台 RBAC 细分** | 中 | 无 | 纯增量、可灰度、低风险 |
| 3 | **B 协作者** | 大 | 触及租户上下文+鉴权核心 | 单独一轮，完工后补一次安全 review |

## 四、跨功能注意事项
- **能力 code 命名空间**：创作者域沿用 `action.*/menu.*`，后台域用 `admin.*` 前缀，避免两套能力树混淆。
- **能力缓存**：`role_capabilities` 装内存 map，变更后失效；目前数据量极小，启动全量加载即可。
- **gormtenant 隔离**：`content_curations`、`tenant_members` 都带 `tenant_id`，需评估是否纳入插件标记表（C 的 platform 行用 tenant_id=0 需确认插件对 0 的处理）。
- **审计**：提现审批、角色变更、平台运营变更建议写 `audit_logs`（表已存在）。
- **测试缺口提醒**：现有测试用 sqlite+AutoMigrate，**不跑 init.sql/migrations**——以上迁移需在 MySQL staging 实测。

---

## 五、设计岔路 —— 已决策（第二轮，全部关闭）
1. **B 协作者邀请** → ✅ **支持邀请未注册用户**（邮箱 + token，注册后自动入伙）。见 §B.3/§B.5。
2. **B 成员角色集** → ✅ 三档 **`admin` / `editor` / `author`**。见 §B.1/§B.3。
3. **C 平台运营作用域** → ✅ **面向全部租户（跨租户聚合）**，不限于平台主站；`category/tag` 按 slug 跨租户归并。见 §C.2/§C.4.4。
4. **C 主题展示位** → ✅ **不改主题，build 期处理**（置顶=front-matter 权重；精华/推荐=生成 taxonomy）。详见 §C.4。
5. **A finance PII** → ✅ **不脱敏**，finance 可见 PII。

> 全部岔路已关闭，三块均可进入实现阶段。建议实现顺序仍为 **C → A → B**（见上「三、实施顺序建议」）。
