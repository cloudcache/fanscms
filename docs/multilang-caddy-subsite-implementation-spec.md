# 多语言子站 + Caddy 动态集成实现规格（V1）

更新时间：2026-04-08  
状态：`Implementation Ready`

---

## 1. 目标与范围

本规格用于落地以下能力：

1. 多语言能力双门控：`PlanFeatures.multi_language` + capability。
2. 创作者可配置站点多语言入口（默认语言、自动检测、语言首页映射）。
3. Builder 生成根入口 `index.html`，按固定优先级做语言跳转。
4. Caddy 动态绑定域名到租户静态目录（不再反代 frontend）。
5. SSL 采用 `on_demand_tls + ask`，并提供风险管控链路。

不在本期范围：

1. Creator 后台页面 UI（先完成后端 API 与构建网关闭环）。
2. DNS 真实校验实现（保留 TODO，接口预留）。

---

## 2. 数据模型与配置变更

## 2.1 套餐能力（features JSON）

`creator_plans.features` 新增布尔字段：

```json
{
  "multi_language": false
}
```

语义：

1. `false`：仅允许单语言站点配置。
2. `true`：允许多语言配置与语言入口切换。

## 2.2 Tenant settings JSON（复用现有 settings）

`tenants.settings.localization` 结构：

```json
{
  "localization": {
    "enabled": true,
    "supported_languages": ["zh", "en"],
    "default_language": "zh",
    "auto_detect": true,
    "home_slugs": {
      "zh": "home-zh",
      "en": "home-en"
    }
  }
}
```

字段约束：

1. `supported_languages` 至少 1 项，元素唯一，格式如 `zh` / `en` / `zh-CN`。
2. `default_language` 必须属于 `supported_languages`。
3. 每个 `supported_languages[i]` 在 `home_slugs` 中必须有对应 slug。
4. `home_slugs[lang]` 必须为当前 tenant 下已发布页面 slug（`type='page'`、`status='published'`）。

## 2.3 Capability 扩展

新增 capability：

1. `menu.creator.settings.localization`（可选菜单能力，供前端展示）
2. `action.site.localization.update`（核心行为授权）

---

## 3. API 设计

## 3.1 GET /api/v1/creator/site/localization

说明：读取当前创作者租户的多语言配置；无配置时返回默认单语言配置（由租户 `language` 回填）。

响应 `data`：

```json
{
  "enabled": false,
  "supported_languages": ["zh"],
  "default_language": "zh",
  "auto_detect": false,
  "home_slugs": {
    "zh": "home"
  }
}
```

## 3.2 PUT /api/v1/creator/site/localization

鉴权：

1. 登录 + 创作者租户上下文。
2. `RequireCapability("action.site.localization.update")`。
3. 套餐门控：`PlanFeatures.multi_language`。

请求体：

```json
{
  "enabled": true,
  "supported_languages": ["zh", "en"],
  "default_language": "zh",
  "auto_detect": true,
  "home_slugs": {
    "zh": "home-zh",
    "en": "home-en"
  }
}
```

业务规则：

1. 若套餐不支持 `multi_language`：
   - `supported_languages` 必须长度 1。
   - `enabled` 必须为 `false` 或与单语言语义一致。
2. `default_language` 不在列表中则 400。
3. 任意 `home_slugs[lang]` 缺失或 page 不存在则 400。
4. 保存成功后触发全量构建：`reason=localization_update`。

---

## 4. Builder 行为契约

## 4.1 输出结构

租户输出目录：

1. `<template.output_dir>/@<tenant_slug>/index.html`（入口文件）
2. `<template.output_dir>/@<tenant_slug>/<home_slug>/index.html`（语言首页）

## 4.2 根入口优先级（固定）

`index.html` 跳转选择优先级：

1. `query(lang)`：如 `/?lang=en`。
2. `cookie/localStorage`：键名 `site_lang`。
3. `Accept-Language`：浏览器语言头。
4. `default_language`：站点默认语言。

决策后映射至 `home_slugs[lang]`。

回退规则：

1. 语言未命中时，回退 `default_language`。
2. `default_language` 对应 slug 异常时，构建失败（阻止发布错误产物）。

---

## 5. Caddy 动态配置设计

## 5.1 路由行为

每个生效域名路由：

1. `/api/*` -> reverse proxy backend。
2. 其他路径 -> `root <template.output_dir>/@<tenant_slug>` + `try_files` + `file_server`。

说明：子站静态资源由 Caddy 直接托管，不经过 frontend。

## 5.2 DomainBinding 数据结构

Caddy Manager 内部使用：

```go
type DomainBinding struct {
  Domain     string
  TenantSlug string
}
```

`SyncDomains` 输入从数据库联表加载：

1. `tenant_domains.domain`
2. `tenant_domains.ssl_status='active'`
3. 关联 `tenants.slug`

## 5.3 on-demand TLS + ask

新增 Caddy 配置项：

1. `enabled`
2. `admin_api`
3. `backend_addr`
4. `public_root`
5. `on_demand_enabled`
6. `on_demand_ask_url`
7. `on_demand_rate_limit`
8. `on_demand_allowed_suffixes`

新增内部校验接口：

1. `GET /api/v1/internal/caddy/on-demand-check?domain=<host>`
2. 校验来源（内部 key/IP）
3. 校验后缀白名单
4. 校验 domain 是否在 `tenant_domains` 且状态允许
5. 返回 200（允许）或 403（拒绝）

审计：

1. 记录域名、来源、结果、拒绝原因（先日志，后续可入库）。

---

## 6. Migration 方案

新增 `migrations/013_multilang_localization_and_caddy.sql`：

1. 为 `creator_plans.features` 补 `multi_language` 默认值（缺失则补 `false`）。
2. 对高阶套餐（`pro/creator_pro/business/enterprise`）设置 `multi_language=true`。
3. 插入 capability：
   - `menu.creator.settings.localization`
   - `action.site.localization.update`
4. 给 `creator`/`editor`/`admin`/`super_admin` 赋予基线 allow（可按角色策略调整）。

---

## 7. 向后兼容与回滚

兼容：

1. 未设置 localization 的老租户维持单语言行为。
2. features 未含 `multi_language` 时默认 `false`。

回滚：

1. 接口代码可回退，不影响旧 `settings` JSON。
2. migration 使用幂等 `INSERT IGNORE` + JSON 检测，避免重复执行破坏。

---

## 8. 验收标准

1. `PUT /creator/site/localization` 能正确执行 capability + plan 双门控。
2. Builder 对多语言站点生成根入口并按优先级跳转。
3. Caddy 对域名静态托管到正确租户目录（不经过 frontend）。
4. `on_demand ask` 能拒绝非法域名并允许已绑定合法域名。
