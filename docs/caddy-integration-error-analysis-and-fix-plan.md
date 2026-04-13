# Caddy 集成专项：错误分析与修复方案（V1）

日期：2026-04-10  
状态：Ready for Review  
分支：`codex/fixed`

---

## 1. 问题摘要（现网表现）

已复现/已观察的主要问题：

1. 域名证书签发不稳定，曾出现仅 `platform.263x.com` 可签发，`app/www` 持续失败。
2. Caddy 配置一度被“清空 HTTP servers”，80/443 都不可访问。
3. `on-demand-check` 出现 404/403 抖动，导致 TLS 握手 `internal error`。
4. 后台与 Caddy 配置存在“谁接管路由”的不确定性（Caddyfile vs cms-server `/load`）。
5. 新增/变更租户时触发高频 reload，放大故障影响面。

---

## 2. 根因分析（设计 + 代码）

## R1. 全局块模式下“配置补推缺失”导致无监听（核心根因）

在“Caddyfile 仅保留全局块”的模式下，80/443 监听依赖 `cms-server` 通过 `/load` 下发 `apps.http.servers.srv0`。  
但当前系统没有“Caddy 重启后自动补推”机制：

1. Caddy 重启/重载后，运行态 `/load` 配置会消失。
2. `cms-server` 仅在启动时 `SyncDomains` 一次，或少量业务事件触发增量同步。
3. 若此后无触发事件，就会长期停留在 `servers = null`，80/443 不监听。

这解释了“已经没有手工站点配置，仍然不监听端口”的现象。

关联代码：
1. [cmd/server/main.go](/Users/chenliliang/Documents/cms/cmd/server/main.go)
2. [internal/caddy/caddy.go](/Users/chenliliang/Documents/cms/internal/caddy/caddy.go)

---

## R2. 启动同步是“单点失败即全盘失败”

`cmd/server/main.go` 启动时汇总静态+动态域名后调用一次 `SyncDomains`。  
若其中任意域名冲突/异常，会导致整体 `/load` 失败，无法做到“部分成功 + 局部告警”。

当前 `buildConfig` 冲突直接 `return error`：
1. 静态绑定与动态绑定 tenant_slug 不一致时中断。

关联代码：
1. [cmd/server/main.go](/Users/chenliliang/Documents/cms/cmd/server/main.go)
2. [internal/caddy/caddy.go](/Users/chenliliang/Documents/cms/internal/caddy/caddy.go)

补充：当前 `platform_subdomain` 仅禁用了 `www`，未禁用 `app`。  
若某租户设置了 `app`，会与静态绑定 `app.<platform_domain>` 冲突，触发全局同步失败。

---

## R3. 请求路径触发域名变更（高频 reload 风暴）

`getTenant` 相关请求链路里会调用 `ensurePlatformSubdomainBinding`，进而 `AddDomainBinding`。  
这意味着普通访问请求也会触发配置重载，导致：

1. 频繁 `/load`。
2. 竞争窗口放大（并发请求下更明显）。
3. 故障时影响放大（每个请求都在打失败路径）。

关联代码：
1. [internal/tenant/handler.go](/Users/chenliliang/Documents/cms/internal/tenant/handler.go)

---

## R4. reload 缺乏生产级保护

当前 `http.Client` 无超时、无重试、无熔断、无退避；`/load` 故障会直接向上暴露。  
虽有“内存回滚”（避免污染 `bindings`），但缺少：

1. 失败速率控制。
2. 持续失败降级策略。
3. 指标与事件持久化。

关联代码：
1. [internal/caddy/caddy.go](/Users/chenliliang/Documents/cms/internal/caddy/caddy.go)

---

## R5. 域名状态机语义不统一

目前多个路径把 `verifying/provisioning` 与 `active` 混用：

1. 启动同步包含 `('active','verifying','provisioning')`。
2. ask 校验也接受这三种状态。
3. 解析租户站点时 `GetByDomain` 仅接受 `active`。

结果是：
1. 有些域名被纳入证书流程，但业务解析仍不可用。
2. 状态语义不一致导致排障困难。

关联代码：
1. [cmd/server/main.go](/Users/chenliliang/Documents/cms/cmd/server/main.go)
2. [internal/caddy/ask.go](/Users/chenliliang/Documents/cms/internal/caddy/ask.go)
3. [internal/tenant/service.go](/Users/chenliliang/Documents/cms/internal/tenant/service.go)

---

## R6. ask 安全策略不够稳健

当前风险点：
1. token 放 query string（易泄露在日志/代理层）。
2. `c.ClientIP()` 依赖 trusted proxies，当前未显式 `SetTrustedProxies`。
3. 缺少专用内网 header/mTLS 方案。

关联代码：
1. [cmd/server/main.go](/Users/chenliliang/Documents/cms/cmd/server/main.go)
2. [internal/caddy/ask.go](/Users/chenliliang/Documents/cms/internal/caddy/ask.go)

---

## R7. 文档与实现漂移

部署文档中仍存在旧范式，容易造成操作层误配：
1. “手工 Caddyfile 全量托管”与“cms-server 动态托管”并存描述。
2. 历史参数和示例未统一到单一控制面。

关联文档：
1. [docs/deployment.md](/Users/chenliliang/Documents/cms/docs/deployment.md)
2. [docs/multi-tenant-platform-architecture.md](/Users/chenliliang/Documents/cms/docs/multi-tenant-platform-architecture.md)

---

## 3. 目标状态（修复后）

## 3.1 单控制面原则

生产仅允许 `cms-server` 管理 Caddy 路由：
1. Caddyfile 仅保留全局块（`admin/email/on_demand ask` 等）。
2. 所有 host 路由由 `cms-server -> /load` 生成。
3. 即使动态域名失败，也必须保证“基础静态绑定路由”先成功下发，确保 80/443 可监听。

## 3.2 事件驱动 + Reconcile 双保险

1. 事件驱动：租户状态变更、域名验证成功、域名删除时触发增量同步。
2. 定时 reconcile：每 N 分钟做一次 DB -> Caddy 收敛，修复漂移。

## 3.3 明确域名状态机

建议统一：
1. `pending`：未验证，不进路由/证书。
2. `verifying`：仅 DNS 校验过程，不进业务路由。
3. `provisioning`：证书申请中，不进业务路由（可选是否进 ask）。
4. `active`：唯一可路由、可解析、可签发受管状态。
5. `failed`：失败，等待重试或人工修复。

---

## 4. 修复路线（按优先级）

## P0（立即执行，阻断级）

1. 固化单控制面：
   - 移除运行路径对手工 Caddyfile 站点规则依赖，文档明确“仅全局块”。
2. 启动同步改造：
   - 先加载静态绑定并确保成功。
   - 动态域名按条并入，冲突域名跳过并告警，不中断全局。
   - 首次同步失败时自动重试并降级到“仅静态绑定”配置，保证端口监听存在。
   - 增加“启动后后台补推任务”：在 Caddy 未就绪时持续重试，直到首个成功。
3. 去掉请求路径 `AddDomainBinding`：
   - 删除 `ensurePlatformSubdomainBinding` 的请求时副作用。
   - 改为事件驱动（站点更新/域名 verify 成功/域名删除）。
4. reload 保护：
   - Admin API client 超时（如 3s）。
   - 指数退避重试（2~3 次）。
   - 熔断窗口（连续失败后短暂拒绝新 reload）。
5. ask 安全加固：
   - token 改 header（`X-Caddy-Ask-Token`），兼容 query 一段过渡期后下线。
   - 明确 `SetTrustedProxies`，建议仅信任内网反向代理。
   - `on_demand_allowed_ips` 默认仅 `127.0.0.1/::1`（或专用内网）。

## P1（上线后尽快）

1. 引入冲突与同步事件落库（可视化修复）。
2. 增加后台“Caddy 域名健康页”：冲突、失败次数、最近成功时间。
3. 定时 reconcile + 手动一键 reconcile。
4. 统一状态机语义到 `active` 受管（或明确 `provisioning` 的独立受管语义并全链路一致）。
5. 文档清理：删除旧 wildcard/旧 on_demand 参数示例，提供唯一部署手册。

## P2（演进）

1. 抽象边缘 provider（为 Cloudflare 迁移做准备）。
2. 支持域名控制面幂等任务化，减少同步抖动。

---

## 5. 具体改动清单（文件级）

## 5.1 后端代码

1. [internal/caddy/caddy.go](/Users/chenliliang/Documents/cms/internal/caddy/caddy.go)
   - 新增 reload 超时/重试/熔断。
   - `SyncDomains` 返回结构化结果（success/skipped/conflict）。
   - 冲突改为“记录并跳过”，不再全局失败。
2. [cmd/server/main.go](/Users/chenliliang/Documents/cms/cmd/server/main.go)
   - 启动同步拆成静态优先 + 动态增量并入。
   - 设置 trusted proxies。
   - ask token 从 query 迁移到 header。
3. [internal/tenant/handler.go](/Users/chenliliang/Documents/cms/internal/tenant/handler.go)
   - 删除请求路径 `ensurePlatformSubdomainBinding`。
   - 保留事件路径（UpdateSite/VerifyDomain/DeleteDomain）触发同步。
4. [internal/caddy/ask.go](/Users/chenliliang/Documents/cms/internal/caddy/ask.go)
   - 强化 IP + suffix + token 策略。
   - 明确 `active` 语义（按最终决策统一）。

## 5.2 测试

1. [internal/caddy/caddy_test.go](/Users/chenliliang/Documents/cms/internal/caddy/caddy_test.go)
   - 新增“冲突跳过不失败”“静态优先成功”测试。
   - 新增 reload 超时/重试/熔断测试。
2. [internal/caddy/ask_test.go](/Users/chenliliang/Documents/cms/internal/caddy/ask_test.go)
   - 新增 header token、trusted proxy、active-only 场景测试。

## 5.3 文档

1. [docs/deployment.md](/Users/chenliliang/Documents/cms/docs/deployment.md)
2. [docs/deployment-docker-server-builder.md](/Users/chenliliang/Documents/cms/docs/deployment-docker-server-builder.md)
3. [docs/multi-tenant-platform-architecture.md](/Users/chenliliang/Documents/cms/docs/multi-tenant-platform-architecture.md)

---

## 6. 数据迁移脚本（建议）

建议新增迁移：`migrations/016_caddy_sync_observability.sql`

```sql
CREATE TABLE IF NOT EXISTS caddy_sync_events (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  event_type VARCHAR(32) NOT NULL COMMENT 'startup_sync|event_sync|reconcile|manual',
  status VARCHAR(16) NOT NULL COMMENT 'success|partial|failed',
  success_count INT NOT NULL DEFAULT 0,
  skipped_count INT NOT NULL DEFAULT 0,
  conflict_count INT NOT NULL DEFAULT 0,
  error_message TEXT NULL,
  detail_json JSON NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX idx_caddy_sync_created_at (created_at),
  INDEX idx_caddy_sync_status (status)
);

CREATE TABLE IF NOT EXISTS caddy_domain_conflicts (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  domain VARCHAR(255) NOT NULL,
  static_tenant_slug VARCHAR(64) NULL,
  dynamic_tenant_slug VARCHAR(64) NULL,
  source VARCHAR(32) NOT NULL COMMENT 'startup|event|reconcile',
  resolved TINYINT(1) NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_caddy_conflict_open (domain, resolved),
  INDEX idx_caddy_conflict_created_at (created_at)
);
```

---

## 7. 回归测试计划（关键用例）

## 7.1 单元测试

1. 冲突域名仅跳过，不影响其他域名下发。
2. Caddy `/load` 超时时触发重试；超过阈值触发熔断。
3. 熔断恢复后可继续同步。
4. ask header token 正常/异常路径。
5. `active` 状态语义一致性（路由、ask、解析一致）。

## 7.2 集成测试

1. 启动时静态绑定始终可用（`app/www/platform`）。
2. 动态新增域名成功进入路由；删除后从路由移除。
3. VerifyDomain 成功后触发事件同步，不依赖访问请求。
4. 定时 reconcile 能修复“DB 与 Caddy 漂移”。

## 7.3 线上验收（操作脚本）

1. 检查 Caddy 当前路由：
   - `curl -s http://127.0.0.1:2019/config/apps/http/servers/srv0/routes`
2. 检查 ask：
   - `curl -H "X-Caddy-Ask-Token:***" "http://127.0.0.1:8080/api/v1/internal/caddy/on-demand-check?domain=platform.xxx.com"`
3. 检查事件表与冲突表是否有新记录。

---

## 8. 安全与运维要求

1. 禁止 query token 长期使用，过渡期后移除。
2. 生产必须配置 trusted proxies（不允许默认全信任）。
3. ask 仅允许内网/本机来源。
4. 同步失败率、冲突数、熔断状态纳入监控告警。

---

## 9. 追溯矩阵（需求 -> 设计 -> 代码 -> 验证）

| 需求 | 设计策略 | 代码变更 | 验证用例 |
|---|---|---|---|
| 单控制面 | Caddyfile 仅全局块，cms-server 唯一路由控制 | `cmd/server/main.go`, `internal/caddy/caddy.go` | 启动后仅 `/load` 生效 |
| 启动不全盘失败 | 冲突跳过 + 告警 + 部分成功 | `internal/caddy/caddy.go` | 冲突域名存在时其余域名可用 |
| 去除请求副作用 | 事件驱动 + reconcile | `internal/tenant/handler.go` | 普通访问不触发 reload |
| reload 稳定性 | timeout/retry/circuit breaker | `internal/caddy/caddy.go` | Caddy 暂时不可用可恢复 |
| 状态机统一 | active-only（或统一 provisioning 语义） | `cmd/server/main.go`, `ask/service` | 状态一致性测试 |
| ask 安全 | header token + trusted proxies + IP allowlist | `cmd/server/main.go`, `internal/caddy/ask.go` | 非白名单来源拒绝 |
| 文档一致性 | 唯一部署手册 | `docs/*.md` | 运维按文档一次部署成功 |

---

## 10. 结论

本次问题不是“单点环境异常”，而是控制面、状态机、同步策略和安全边界多项耦合导致的系统性脆弱。  
按本方案先完成 P0，可显著降低证书与域名故障概率；再做 P1 的可观测与 reconcile，可把 Caddy 集成从“可用”提升到“可运维”。
6. 保留子域名冲突预防：
   - `platform_subdomain` 禁用保留词：`www/app/api/admin`（可配置）。
   - 更新站点子域名前先校验是否与 `static_bindings` 冲突。
7. 增加周期 reconcile（例如每 30s~60s）：
   - 检测 Caddy 当前配置中是否存在 `apps.http.servers.srv0`。
   - 若缺失则自动全量补推。
