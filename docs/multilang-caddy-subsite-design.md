# 多语言子站 + Caddy 动态集成设计（V1）

更新时间：2026-04-08  
状态：`Ready for Review`  
目标：基于已确认决策给出可执行变更方案（先评审，后编码）。

---

## 1. 已确认决策

1. 多语言能力采用“双门控”：
   - `PlanFeatures.multi_language`：套餐能力门控。
   - capability catalog：行为授权门控。  
2. 根入口语言优先级固定为：  
   `query(lang)` > `cookie/localStorage` > `Accept-Language` > `default_language`。  
3. 入口策略采用 Builder 生成根 `index.html`（方案 A），不在 Caddy 写复杂语言重定向。  
4. SSL 采用 `on_demand_tls + ask`，并增加风险管控（域名白名单、速率限制、审计）。

---

## 2. 需求结论（按你的要求归纳）

### 2.1 必须满足

1. 默认语言不能硬编码，必须来自**创作者站点设置**。  
2. 只有当“创作者套餐允许多语言”且站点配置启用多语言时，才允许配置多语言默认入口。  
3. 不能每个站点手工写 Caddy；必须平台统一自动集成。  
4. Caddy 的路由应与 `username/tenant` 绑定，`root/path/language` 都应具备租户维度的动态能力。  
5. 要考虑 SSL 自动签发与续期（而不是手动证书）。
6. 根路径 `/` 的默认访问目标必须明确、可配置、可预测。

### 2.2 当前系统与需求的冲突点

1. 目前 Caddy Manager 只维护 `domain -> reverse_proxy(frontend)`，并未静态托管子站。  
2. 多语言默认入口逻辑未形成“站点配置 -> 构建 -> 网关”的一致闭环。  
3. `VerifyDomain` 仍是 TODO（仅改状态，不做真实 DNS 校验）。  
4. SSL 自动化是“active 域名集合 + ACME policy”粗粒度策略，缺少 on-demand ask 校验链路。

---

## 3. 影响分析（变更面）

### 3.1 数据模型

- 现状：`tenants.settings` 为 JSON，可承载站点级扩展配置。  
- 建议：优先复用 `settings.localization`（避免新列迁移风险），新增结构：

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

说明：
- `default_language` 决定 `/` 的回退语言。
- `auto_detect=true` 时根路径可按浏览器语言跳转；未命中则回退默认语言。
- `home_slugs` 显式声明语言首页 slug，避免“猜 slug”不稳定。

### 3.2 套餐与权限（RBAC + Plan）

- 现状 `PlanFeatures` 无多语言开关。  
- 建议新增：
  - `features.multi_language: bool`
  - capability：`action.site.localization.update`
  - 可选 menu capability：`menu.creator.settings.localization`

门控规则（确定）：
1. `multi_language=false` 时，站点仅允许单语言（`supported_languages` 必须是长度 1）。  
2. `multi_language=true` 才允许保存多语言配置。  
3. 即使套餐允许，也必须具备 capability 才能更新（例如 `action.site.localization.update`）。

### 3.3 后端 API

新增（推荐）：
- `GET /api/v1/creator/site/localization`
- `PUT /api/v1/creator/site/localization`

请求示例：
```json
{
  "enabled": true,
  "supported_languages": ["zh", "en"],
  "default_language": "zh",
  "auto_detect": true,
  "home_slugs": { "zh": "home-zh", "en": "home-en" }
}
```

校验规则：
- `default_language` 必须在 `supported_languages` 内。
- `home_slugs[lang]` 必须存在且属于该租户已发布页面。

### 3.4 构建器（Builder）

构建输出契约建议固定为：
- 租户静态根：`<output>/@<slug>/`
- 根入口：`<output>/@<slug>/index.html`
- 语言页：`<output>/@<slug>/<home_slug>/index.html`

构建时行为（确定）：
1. 读取 `settings.localization`。  
2. 生成根入口页 `index.html` 并执行优先级：
   - 先读 `query(lang)`；
   - 再读 `cookie/localStorage`；
   - 再读 `Accept-Language`；
   - 最后回退 `default_language`。  
3. 将目标语言映射到 `home_slugs[lang]`，跳转到对应首页。  
4. 若默认语言或首页 slug 缺失，构建失败并输出可读错误。

### 3.5 Caddy 动态集成

#### 核心目标
- 不手工改每个站点 Caddy。  
- 按域名自动绑定到对应租户静态根目录。  
- `/api/*` 走 backend；其余静态资源走子站目录。

#### 管理器数据结构（建议）
当前 `map[string]struct{}` 升级为：

```go
type DomainBinding struct {
  Domain          string
  TenantSlug      string
  DefaultLanguage string
  AutoDetect      bool
  HomeSlugMap     map[string]string
}
```

`SyncDomains` 数据源改为联表（`tenant_domains` + `tenants.settings`）。

#### 路由行为（每个域名自动生成）
1. `/api/*` -> `backend:8080`
2. `/` -> 静态根的 `index.html`（由 Builder 负责语言选择）
3. 其余 -> `root /public/@<tenant_slug>` + `try_files` + `file_server`

> 实现建议：优先让 Builder 输出确定性 `index.html` 处理语言入口，Caddy 仅做稳定静态托管与 API 分流，降低网关逻辑复杂度。

### 3.6 SSL 自动化（确定为 on-demand）

当前是“active 域名列表 + ACME”，升级为：

1. 默认支持平台二级域名：`{username}.{platform_domain}`。  
2. 增加 `on_demand_tls + ask`：
   - 新增校验端点（示例）：`GET /api/v1/internal/caddy/on-demand-check?domain=...`
   - 仅当域名存在于 `tenant_domains` 且状态允许时返回 200。  
3. 风险管控：
   - 仅允许匹配白名单后缀（平台主域及受控自定义域）。
   - 对 ask 端点做 IP 限制（仅 Caddy 节点）与速率限制。
   - 写入证书申请审计日志（domain/source/result/reason）。
4. 继续保留 active 域名全量同步作为兜底缓存，避免数据库短时不可用导致签发抖动。

---

## 4. 方案分期（建议）

### Phase A（P0，先打通正确性）

1. 站点多语言配置 API + 校验。  
2. Builder 按配置生成根入口默认语言跳转。  
3. Caddy 动态域名 -> 静态根目录路由（不再把子站流量反代 frontend）。
4. `PlanFeatures.multi_language` + capability 双门控接入保存链路。

验收标准：
- 任一域名无需手工改 Caddy，验证后自动可访问对应子站。
- `/` 入口命中已确认优先级策略并可回退默认语言。

### Phase B（P1，自动化与安全增强）

1. 域名真实 DNS 校验（替换 `VerifyDomain` TODO）。  
2. on-demand TLS + ask 接口 + 限流审计 + IP 防护。  
3. 异常回滚策略（Caddy reload 失败不影响在线配置）。

### Phase C（P2，运营与体验）

1. Creator 后台新增“多语言入口配置页”。  
2. Admin 审计页可查看域名绑定、证书状态、入口语言配置。

---

## 5. 风险与回滚

### 5.1 风险

1. Caddy 动态 reload 失败导致域名路由未更新。  
2. 站点配置错误（默认语言对应 slug 不存在）导致首页不可达。  
3. 多实例部署下静态目录不同步导致“有路由无文件”。

### 5.2 控制

1. Caddy 更新前做配置校验，失败不替换当前生效配置。  
2. 保存 localization 配置时做“slug 存在 + 已发布”校验。  
3. 明确静态目录共享策略（NFS/S3/对象存储挂载）。

### 5.3 回滚

1. 保留旧 Caddy 配置快照，一键回滚。  
2. localization 配置变更保留版本历史。  
3. Builder 失败不覆盖已发布产物（已有原子替换机制）。

---

## 6. 预估改动文件（编码阶段）

- `internal/tenant/service.go`
- `internal/tenant/handler.go`
- `internal/tenant/model.go`（仅 DTO/JSON 结构）
- `internal/plangate/model.go` / `internal/plangate/gate.go`
- `internal/tenant/handler_capabilities.go`
- `internal/caddy/caddy.go`
- `cmd/server/main.go`（SyncDomains 数据加载）
- `internal/render/ssg.go`
- `frontend/src/app/creator/settings/*`（新增 localization 页面）
- `internal/domain/*`（如新增 ask 校验与审计逻辑）
- `config/*.yaml`（caddy on-demand ask 与限流参数）
- migration（如新增审计表或证书申请日志表）

---

> 结论：当前实现与“平台级自动化多租户子站 + 多语言默认入口 + 零手工 Caddy + 自动 SSL”仍有结构差距；本 V1 方案已固化你的 4 项决策，可作为下一步编码与测试基线。
