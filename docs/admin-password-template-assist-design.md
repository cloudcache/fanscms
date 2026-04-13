# Admin 用户密码重置 + 模板协助方案（评审稿）

## 1. 背景与目标

本次需求包含两部分：

1. 后台支持管理员修改用户账号密码。
2. 后台支持管理员协助创作者修改其主题模板（接口 + 前端）。

当前阶段目标是**先评估并输出可执行方案**，不直接编码。

---

## 2. 现状评估

## 2.1 用户与密码

- 已有用户管理接口：`/api/v1/users`、`/api/v1/users/:id/status`、`/api/v1/users/:id/roles`  
  参考：`internal/user/handler.go`
- 密码仅在注册/登录流程处理，后台暂无“重置密码”能力。  
  参考：`internal/auth/service.go`、`pkg/utils/hash.go`
- 风险：Auth 的 refresh token 当前为内存 map，后台改密码后旧 refresh token 无统一吊销能力（已有技术债）。

## 2.2 模板编辑

- 创作者已有模板编辑：`/api/v1/creator/template-tree`、`/api/v1/creator/templates/*path`  
  参考：`internal/tenant/handler.go`（`ListTemplateFiles/ReadCreatorTemplate/WriteCreatorTemplate`）
- Admin 侧已有 `/api/v1/admin/templates/*path`，但这是“平台 active theme”编辑，且**不能切换主题**，也不是“按租户协助”。  
  参考：`internal/template/handler.go`
- 前端 `admin/templates` 页面目前含 mock fallback，不是完整租户协助链路。  
  参考：`frontend/src/app/admin/templates/page.tsx`

## 2.3 关键风险（必须在方案中处理）

1. **模板共享风险**：当前是直接改 `themes/<theme>/layouts`，多租户可能共用同一主题，单租户改动可能影响其他租户。  
2. **权限边界风险**：部分 `/admin/*` 路由历史上依赖“分组 + 前端入口”而非强制角色校验，需要在新功能中明确加固。  
3. **审计缺失**：`audit` 模块存在，但关键管理动作未形成闭环审计。

---

## 3. 设计原则

1. 管理动作可追溯：必须记录 `operator`、`target`、`reason`。
2. 密码信息零泄露：不得返回/记录明文密码。
3. 模板修改默认租户隔离：避免“误伤同主题其他租户”。
4. 优先复用现有代码路径：减少变更面，降低回归风险。

---

## 4. 方案设计

## 4.1 功能 A：Admin 重置用户密码

### 4.1.1 API 设计

- `PUT /api/v1/admin/users/:id/password`

请求体：

```json
{
  "new_password": "NewStrongPass123!",
  "reason": "用户工单 #12345"
}
```

返回体：

```json
{
  "code": 0,
  "message": "ok",
  "data": {
    "message": "password reset"
  }
}
```

### 4.1.2 后端处理

1. 角色校验：建议 `super_admin`（或 capability `action.user.password.reset`）。
2. 校验密码规则：沿用注册规则（`8~72`），并补充复杂度（可选）。
3. 更新用户字段：
   - `password`（bcrypt hash）
   - `login_fail_count = 0`
   - `locked_until = NULL`
4. 审计日志：
   - `action = user.password_reset`
   - `resource_type = user`
   - `resource_id = user_uuid`
   - `new_value` 仅记录策略与原因，不记录密码
5. 兼容当前技术债：先不承诺“全端即时踢下线”，在文档明确“access token 自然过期，refresh token 后续统一治理”。

### 4.1.3 前端设计（admin/users）

- 在用户操作菜单新增“重置密码”。
- 弹窗字段：
  - 新密码
  - 确认新密码
  - 操作原因（必填）
- 提交后提示成功/失败，禁止显示明文回显。

---

## 4.2 功能 B：Admin 协助创作者修改主题模板

## 4.2.1 推荐方案：租户隔离写入（推荐）

### 核心思路

当管理员对租户模板执行“写操作”时，先确保该租户拥有隔离主题目录（copy-on-write），再写入隔离目录，避免污染共享主题。

### 路由设计

- `GET /api/v1/admin/tenants/:id/template-tree`
- `GET /api/v1/admin/tenants/:id/templates/*path`
- `PUT /api/v1/admin/tenants/:id/templates/*path`

可选：

- `POST /api/v1/admin/tenants/:id/templates/isolate`（手动触发隔离）

### 写入流程

1. 读取租户当前 `theme_mode/theme_name`。
2. 如目标主题为共享主题，执行一次隔离复制：  
   `themes/<base_theme>` -> `themes/tenant-<tenant_id>-<base_theme>`。
3. 更新租户主题指向隔离主题（`theme_mode=custom` 或保留 mode + 新 theme_name）。
4. 写入模板文件（路径防穿越校验）。
5. 触发构建：`reason=template_edit`（tenant 维度）。
6. 写入审计：`action=tenant.template_assist_write`。

### 读取流程

- 优先读取租户当前主题目录（隔离后即隔离目录）。
- 不存在则返回明确错误与引导信息。

## 4.2.3 Admin 平台模板编辑支持主题切换（新增）

### 背景

现有 `admin/templates` 只编辑平台当前 active theme，运维无法按主题巡检/修复。

### 接口设计（复用现有 /admin/templates）

在现有接口上增加可选 query 参数 `theme`：

- `GET /api/v1/admin/templates?theme=<theme_name>`（文件树）
- `GET /api/v1/admin/templates/*path?theme=<theme_name>`（读文件）
- `PUT /api/v1/admin/templates/*path?theme=<theme_name>`（写文件）

行为：

1. 未传 `theme`：保持现有行为（active theme）。
2. 传 `theme`：在 `themes/<theme>/layouts` 上读写。
3. 统一路径防穿越校验。

### 前端设计（admin/templates）

1. 页面顶部新增“主题选择器”（数据源：`GET /api/v1/admin/themes`）。
2. 切换主题时刷新模板树并关闭旧文件标签。
3. 保存时携带 `theme` 参数。
4. 明确显示“当前编辑主题：xxx”，避免误改。

## 4.2.2 备选方案：直接写共享主题（不推荐）

- 优点：开发快。
- 缺点：会影响同主题其他租户，风险高，不建议上线。

---

## 4.3 权限模型建议

新增 capability（建议）：

- `menu.admin.users.password_reset`
- `action.user.password.reset`
- `menu.admin.tenants.template_assist`
- `action.tenant.template_assist.read`
- `action.tenant.template_assist.write`

建议默认角色：

- `super_admin`: 全部允许
- `admin`: 模板协助可允许；密码重置可按策略仅允许普通用户，不可改 `super_admin`

---

## 5. 数据与迁移

## 5.1 必选迁移

- 无强制新增表。

## 5.2 可选增强迁移（后续）

- `users.must_change_password`、`users.password_changed_at`  
  用于“下次登录强制改密”与安全审计增强。

---

## 6. 测试计划（实现后执行）

## 6.1 后端

1. `admin reset password` 成功路径。
2. 非授权角色调用返回 `403`。
3. 密码规则不合法返回 `400`。
4. 重置后可用新密码登录，旧密码失效。
5. 模板协助写入后仅目标租户生效（隔离验证）。
6. 路径穿越攻击（`../`）被拒绝。
7. 写入触发 build job（`template_edit`）。

## 6.2 前端

1. admin/users 重置密码弹窗校验与提交反馈。
2. admin 租户模板协助页面：文件树、读取、保存、错误提示。
3. 权限不足时按钮隐藏或禁用。

---

## 7. 交付拆分建议

## Phase 1（建议先做）

1. Admin 重置密码（后端 + 前端 + 审计）。
2. Admin 模板协助接口（read/write）+ 前端基础页。
3. 模板写入隔离机制（最低可用版本）。

## Phase 2

1. 密码重置后的 session 强化吊销（与 auth token 持久化方案联动）。
2. 模板协助 diff/回滚视图。
3. 更细粒度 capability 与审批流。

---

## 8. 评审决策点（请确认）

1. 密码重置权限是否限定 `super_admin`？
2. 模板协助是否必须启用“隔离写入（copy-on-write）”？（推荐：是）
3. 是否本期引入 `must_change_password` 字段？（推荐：否，后续增强）
4. 前端入口放置：  
   - `admin/users` 动作菜单加“重置密码”  
   - `admin/tenants` 动作菜单加“模板协助”
