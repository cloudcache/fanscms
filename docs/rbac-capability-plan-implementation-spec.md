# RBAC 能力抽象与创作者计划联动实施规格

日期: 2026-04-08  
状态: Ready for Implementation（文档确认后编码）

---

## 1. 目标与范围

本规格用于先行实施以下能力：

1. 平台能力抽象：统一 `菜单权限 / 数据权限 / 操作权限`。  
2. RBAC 联动：在现有 `roleWeight + RequireRole` 基础上增加能力粒度鉴权。  
3. 创作者计划联动：把 Creator Plan 的 feature/quota 与能力系统统一判定。  

不在本期范围：

- 替换全部历史权限逻辑（采用增量接入）。
- 重构管理员体系（admin/super_admin 仍走现有主线，计划仅影响 creator 域）。

---

## 2. 现状与约束

- 现有角色检查：`pkg/middleware/rbac.go`（`RequireRole`, `RequireCreator`）。
- 现有计划门控：`internal/plangate/gate.go`（`CanUseFeature`, `CheckQuota`）。
- 现有 Creator 菜单：前端静态 `NAV_ITEMS`（`frontend/src/app/creator/layout.tsx`）。
- 约束：保持向后兼容，先“并行判定”再“完全替换”。

统一判定公式：

`Allow = RoleBase ∩ Capability ∩ DataScope ∩ PlanFeature ∩ Quota`

---

## 3. 数据库规划

## 3.1 新增表：`capability_catalog`

用途：能力字典主表（菜单/数据/操作统一编码）。

字段建议：

- `id` BIGINT UNSIGNED PK AI
- `code` VARCHAR(128) NOT NULL UNIQUE  
- `name` VARCHAR(128) NOT NULL
- `layer` ENUM('menu','data','action') NOT NULL
- `resource` VARCHAR(64) NOT NULL
- `operation` VARCHAR(64) NOT NULL
- `scope` ENUM('self','tenant','global','all') NULL
- `quota_key` VARCHAR(64) NULL
- `description` TEXT NULL
- `status` ENUM('active','inactive') NOT NULL DEFAULT 'active'
- `created_at` TIMESTAMP
- `updated_at` TIMESTAMP

索引建议：

- `uk_capability_code (code)`
- `idx_capability_layer_resource (layer, resource)`
- `idx_capability_status (status)`

## 3.2 新增表：`role_capabilities`

用途：角色基线能力（允许/拒绝）。

字段建议：

- `id` BIGINT UNSIGNED PK AI
- `role_name` VARCHAR(64) NOT NULL
- `capability_code` VARCHAR(128) NOT NULL
- `effect` ENUM('allow','deny') NOT NULL DEFAULT 'allow'
- `created_at` TIMESTAMP
- `updated_at` TIMESTAMP

约束建议：

- `uk_role_capability (role_name, capability_code)`
- 外键：`capability_code -> capability_catalog.code`

## 3.3 新增表：`creator_plan_capabilities`

用途：创作者计划附加能力矩阵（allow/deny），用于细粒度区分不同 plan。

字段建议：

- `id` BIGINT UNSIGNED PK AI
- `plan_id` INT UNSIGNED NOT NULL
- `capability_code` VARCHAR(128) NOT NULL
- `effect` ENUM('allow','deny') NOT NULL DEFAULT 'allow'
- `created_at` TIMESTAMP
- `updated_at` TIMESTAMP

约束建议：

- `uk_plan_capability (plan_id, capability_code)`
- 外键：`plan_id -> creator_plans.id`
- 外键：`capability_code -> capability_catalog.code`

## 3.4 迁移文件规划

- `010_capability_catalog.sql`
  - 建表 `capability_catalog`, `role_capabilities`, `creator_plan_capabilities`
  - 初始化核心能力字典与默认角色能力
- `011_seed_plan_capabilities.sql`
  - 将现有 `creator_plans.features` 映射为初始 `creator_plan_capabilities`
  - 保留 features，不删除

回滚策略：

- 回滚仅删除新表与新索引，不触碰旧 `creator_plans.features` 数据。

---

## 4. 能力编码规划（首批）

命名规范：

- 菜单：`menu.{domain}.{module}.{page}`
- 数据：`data.{resource}.{verb}.{scope}`
- 操作：`action.{resource}.{verb}`

首批能力（建议）：

- `menu.creator.contents.list`
- `menu.creator.taxonomy`
- `menu.creator.settings.design`
- `menu.creator.settings.navigation`
- `menu.creator.settings.domain`
- `menu.creator.settings.billing`
- `menu.creator.settings.payment`
- `menu.creator.themes.marketplace`
- `menu.creator.visitor_plans`
- `data.content.read.tenant`
- `data.domain.read.tenant`
- `data.payment_settings.read.tenant`
- `action.content.publish`
- `action.domain.create`
- `action.domain.delete`
- `action.domain.verify`
- `action.design.update`
- `action.navigation.update`
- `action.payment.custom_config`
- `action.theme.install_paid`
- `action.visitor_plan.create`
- `action.visitor_plan.update`
- `action.visitor_plan.delete`
- `action.build.priority`

---

## 5. 接口与路由规划

## 5.1 Creator：权限下发接口

### GET `/api/v1/creator/permissions`

用途：前端动态菜单、按钮权限、配额提示统一来源。

请求参数：

- `include_quota`（query，可选，bool，默认 `true`）
- `include_denied`（query，可选，bool，默认 `false`）

响应示例：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "plan": {
      "id": 2,
      "name": "Pro",
      "slug": "pro"
    },
    "menus": [
      "menu.creator.settings.domain",
      "menu.creator.settings.payment"
    ],
    "actions": [
      "action.domain.create",
      "action.navigation.update"
    ],
    "data_scopes": {
      "content": "tenant",
      "domain": "tenant"
    },
    "quota": {
      "custom_domains": { "current": 1, "limit": 1, "allowed": false },
      "visitor_plans": { "current": 0, "limit": 3, "allowed": true }
    }
  }
}
```

## 5.2 Admin：能力字典管理

### GET `/api/v1/admin/capabilities`

参数：

- `layer`：`menu|data|action`
- `resource`：字符串
- `status`：`active|inactive`
- `page`，`per_page`

### POST `/api/v1/admin/capabilities`

请求体：

```json
{
  "code": "action.import.execute",
  "name": "执行导入任务",
  "layer": "action",
  "resource": "import",
  "operation": "execute",
  "scope": "tenant",
  "quota_key": null,
  "description": "创作者执行导入任务",
  "status": "active"
}
```

### PUT `/api/v1/admin/capabilities/:code`

可更新字段：`name/status/description/scope/quota_key`

## 5.3 Admin：角色能力管理

### GET `/api/v1/admin/roles/:role/capabilities`

路径参数：

- `role`：`member|creator|editor|admin|super_admin`

### PUT `/api/v1/admin/roles/:role/capabilities`

请求体：

```json
{
  "allows": ["action.domain.create", "menu.creator.settings.domain"],
  "denies": ["action.payment.custom_config"]
}
```

规则：

- 同一 capability 在 `allows` 与 `denies` 同时出现 -> 400。
- `deny` 优先级高于 `allow`。

## 5.4 Admin：计划能力管理

### GET `/api/v1/admin/creator-plans/:id/capabilities`

### PUT `/api/v1/admin/creator-plans/:id/capabilities`

请求体：

```json
{
  "allows": ["menu.creator.settings.payment", "action.payment.custom_config"],
  "denies": ["action.theme.install_paid"]
}
```

说明：

- 本接口仅处理细粒度能力；配额仍由 `features` 中 quota 字段提供。

---

## 6. 参数与校验规则

通用校验：

- `capability code`：`^[a-z][a-z0-9_.]{2,127}$`
- `role`：枚举值校验
- `layer`：`menu|data|action`
- `scope`：`self|tenant|global|all`
- `effect`：`allow|deny`
- 数组长度：单次更新 `allows/denies` 各最多 500

安全约束：

- `creator` 端接口不得返回 `admin.*` 能力码。
- `plan` 不得授予超出角色上限的能力（例如 creator 不可获得 global admin 数据权限）。

---

## 7. 服务与中间件规划

建议新增模块：`internal/capability`

核心组件：

- `Repository`：读写能力表与映射表。
- `Evaluator`：合并角色能力、计划能力、quota、scope 进行判定。
- `Middleware`：
  - `RequireCapability(code string)`
  - `RequireAnyCapability(codes ...string)`

推荐接入点（首批）：

- `POST /creator/domains` -> `action.domain.create`
- `DELETE /creator/domains/:id` -> `action.domain.delete`
- `POST /creator/domains/:id/verify` -> `action.domain.verify`
- `PUT /creator/site/design` -> `action.design.update` + `custom_branding`
- `PUT /creator/site/navigation` -> `action.navigation.update`
- `PUT /creator/payment-settings` -> `action.payment.custom_config` + `custom_payment`
- `POST /creator/themes/install/:id` -> `action.theme.install_paid`（仅付费主题）

---

## 8. 前端联动规划

目标文件：`frontend/src/app/creator/layout.tsx`

改造点：

1. `NAV_ITEMS` 增加 `permissionCode` 字段。  
2. 页面加载时调用 `GET /creator/permissions`。  
3. 菜单仅显示 `menus` 中存在的项。  
4. 按钮动作用 `actions` 控制禁用与升级提示。  

配额提示：

- 统一使用后端返回的 `quota` 数据，不再在前端硬编码 free/pro 判断。

---

## 9. 路由注册规划

新增 Handler：`internal/capability/handler.go`

注册位置：

- `adminGroup`：
  - `GET/POST /admin/capabilities`
  - `PUT /admin/capabilities/:code`
  - `GET/PUT /admin/roles/:role/capabilities`
  - `GET/PUT /admin/creator-plans/:id/capabilities`
- `creatorGroup`：
  - `GET /creator/permissions`

---

## 10. 实施顺序（编码前冻结）

1. 完成 migration SQL（010/011）与 seed 映射脚本。  
2. 完成 capability 模块（repository/evaluator/middleware）。  
3. 完成 handler 与路由注册。  
4. 接入首批高风险接口。  
5. 前端 creator 菜单与按钮联动。  
6. 回归测试与灰度开关。  

---

## 11. 测试计划（最小集）

- 单元测试：
  - capability 计算优先级（deny 覆盖 allow）。
  - 角色上限约束（creator 无法获得 admin 能力）。
  - 配额 + 能力联合判定。
- 集成测试：
  - `GET /creator/permissions` 返回与 plan 一致。
  - Free 计划创建域名被拒绝，Pro 可通过。
  - 菜单可见性与实际接口权限一致（前后端一致性）。

---

## 12. 验收标准

- 能力字典可维护，角色与计划可独立配置。  
- Creator 侧菜单与按钮由权限下发驱动。  
- 关键接口完成能力门控且不破坏现有行为。  
- 与 `plangate` 的 quota/feature 判定一致，无冲突分支。  
