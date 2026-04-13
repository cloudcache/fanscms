# 多语言子站 + Caddy 动态集成测试计划（V1）

更新时间：2026-04-08  
状态：`Ready`

---

## 1. 测试目标

验证以下链路：

1. 套餐能力 + capability 双门控正确生效。
2. 本地化配置接口校验完整、错误信息可追踪。
3. Builder 根入口语言跳转优先级符合约定。
4. Caddy 配置生成正确（静态托管、API 分流、on-demand TLS ask）。

---

## 2. 测试范围与分层

1. 单元测试（Go）：
   - `internal/plangate`
   - `internal/tenant`
   - `internal/render`
   - `internal/caddy`
2. 集成脚本（E2E，HTTP）：
   - `scripts/tests/multilang_subsite_e2e.sh`

---

## 3. 用例清单

## 3.1 Plan / Capability

1. `PLG-ML-01`：`ParseFeatures` 解析含 `multi_language=true`。
2. `PLG-ML-02`：free 套餐 `multi_language=false` 时多语言配置应拒绝。
3. `PLG-ML-03`：pro/business 套餐允许多语言配置。

## 3.2 Localization API

1. `LOC-API-01`：GET 返回默认单语言配置（无 settings.localization）。
2. `LOC-API-02`：PUT 成功保存合法多语言配置。
3. `LOC-API-03`：`default_language` 不在 `supported_languages` 返回 400。
4. `LOC-API-04`：`home_slugs` 缺语言映射返回 400。
5. `LOC-API-05`：page slug 非当前 tenant 或未发布返回 400。
6. `LOC-API-06`：无 capability 返回 40301。
7. `LOC-API-07`：套餐不支持 multi_language 返回 40310。

## 3.3 Builder Root Entry

1. `BLD-LOC-01`：多语言配置存在时生成根 `index.html`。
2. `BLD-LOC-02`：根入口脚本包含约定优先级（query/cookie/accept/default）。
3. `BLD-LOC-03`：缺失默认语言 slug 时构建报错。

## 3.4 Caddy Config / Ask

1. `CDY-01`：域名绑定路由生成 `file_server` + `root /public/@slug`。
2. `CDY-02`：`/api/*` 仍走 backend。
3. `CDY-03`：开启 on-demand 后带 `ask` URL 与 TLS policy。
4. `CDY-04`：ask 接口拒绝非法域名后缀。
5. `CDY-05`：ask 接口放行已绑定且 active 的域名。

---

## 4. 执行命令

单元测试：

```bash
go test ./internal/plangate ./internal/tenant ./internal/render ./internal/caddy ./cmd/server
```

E2E 脚本：

```bash
bash scripts/tests/multilang_subsite_e2e.sh
```

环境变量（E2E）：

1. `SUPER_ADMIN_TOKEN`
2. `CREATOR_TOKEN_FREE`
3. `CREATOR_TOKEN_PRO`
4. `BASE_URL`（默认 `http://localhost:8080/api/v1`）

---

## 5. 通过标准

1. 新增/修改单测全部通过。
2. E2E 脚本全部 case `PASS`。
3. 无回归失败（现有核心包测试不新增失败）。

---

## 6. 失败排查建议

1. 若 localization PUT 403：先查 `creator_plans.features.multi_language` 与 plan capability。
2. 若根入口不跳转：检查 tenant settings 中 `localization.home_slugs` 与对应 page 是否发布。
3. 若 Caddy 未生效：检查 `caddy.enabled`、`on_demand` 参数和 `/load` 响应。
