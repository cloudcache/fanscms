# RBAC 能力抽象与创作者计划联动测试计划

日期: 2026-04-08  
关联规格: `docs/rbac-capability-plan-implementation-spec.md`

---

## 1. 测试范围

- 能力字典与角色/计划能力映射的 CRUD 与数据完整性。
- `GET /api/v1/creator/permissions` 下发能力正确性。
- 后端能力拦截（action）与配额拦截（quota）组合行为。
- 前端菜单/按钮显示与后端权限一致性（API 层校验为主）。

---

## 2. 测试环境

- API 基础地址: `http://localhost:8080/api/v1`
- 依赖工具: `bash`, `curl`, `jq`
- 账号准备:
  - `SUPER_ADMIN_TOKEN`（能力管理接口）
  - `CREATOR_TOKEN_FREE`（free 计划创作者）
  - `CREATOR_TOKEN_PRO`（pro 计划创作者）

---

## 3. 用例矩阵

## 3.1 数据层（DB / 迁移）

| ID | 用例 | 预期 |
|---|---|---|
| RBAC-DB-01 | 迁移后表存在：`capability_catalog/role_capabilities/creator_plan_capabilities` | 表存在、索引存在 |
| RBAC-DB-02 | `capability_catalog.code` 唯一约束 | 重复写入失败 |
| RBAC-DB-03 | `role_capabilities` 唯一约束 | 同 role+capability 重复失败 |
| RBAC-DB-04 | `creator_plan_capabilities` 唯一约束 | 同 plan+capability 重复失败 |

## 3.2 管理接口

| ID | 接口 | 用例 | 预期 |
|---|---|---|---|
| RBAC-API-01 | `GET /admin/capabilities` | 按 layer 过滤 | 返回仅该 layer |
| RBAC-API-02 | `POST /admin/capabilities` | 创建新能力 | `code=0` 且可查询 |
| RBAC-API-03 | `PUT /admin/capabilities/:code` | 更新状态为 inactive | 查询状态变更 |
| RBAC-API-04 | `PUT /admin/roles/:role/capabilities` | allow+deny 同时含同 code | 400 |
| RBAC-API-05 | `PUT /admin/creator-plans/:id/capabilities` | 设置计划能力 | creator 权限下发变化 |

## 3.3 Creator 权限下发

| ID | 接口 | 用例 | 预期 |
|---|---|---|---|
| RBAC-PERM-01 | `GET /creator/permissions` | free 计划查询 | 返回 menus/actions/quota |
| RBAC-PERM-02 | `GET /creator/permissions` | pro 计划查询 | 能力集合大于 free |
| RBAC-PERM-03 | `GET /creator/permissions?include_quota=false` | 关闭 quota 返回 | quota 字段为空或不返回 |
| RBAC-PERM-04 | `GET /creator/permissions` | 非 creator 角色访问 | 403 |

## 3.4 业务拦截

| ID | 接口 | 场景 | 预期 |
|---|---|---|---|
| RBAC-GATE-01 | `POST /creator/domains` | free 达到上限后再新增 | 40310 + feature=custom_domains |
| RBAC-GATE-02 | `PUT /creator/site/design` | free 提交 custom_css | 40310 + feature=custom_branding |
| RBAC-GATE-03 | `PUT /creator/payment-settings` | plan 无 custom_payment | 40310 + feature=custom_payment |
| RBAC-GATE-04 | 高权限角色 | admin 执行 creator action | 通过（若 scope 合法） |

---

## 4. 脚本映射

- 脚本: `scripts/tests/rbac_capability_e2e.sh`
- 覆盖关系:
  - RBAC-API-01~05
  - RBAC-PERM-01~04
  - RBAC-GATE-01~03

DB 结构用例（RBAC-DB-01~04）由 SQL/迁移检查脚本或 DBA 校验执行，不放入 API 脚本。

---

## 5. 执行命令

```bash
bash scripts/tests/rbac_capability_e2e.sh
```

可选环境变量:

- `BASE_URL`（默认 `http://localhost:8080/api/v1`）
- `SUPER_ADMIN_TOKEN`
- `CREATOR_TOKEN_FREE`
- `CREATOR_TOKEN_PRO`
- `PLAN_ID_PRO`（用于计划能力写入测试）

