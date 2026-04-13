# Cloudflare SaaS + R2 发布 + 付费内容模糊显示设计（V1）

日期：2026-04-10  
状态：Draft（先评审，后编码）  
分支：`codex/fixed`

---

## 1. 背景与目标

当前子站发布链路依赖本地 `public/@tenant` + Caddy 动态配置，反复出现证书与路由稳定性问题。  
本设计目标是把“域名证书、静态发布、付费门控”统一迁移到 Cloudflare 边缘体系，并满足：

1. Builder 产物直接发布到 Cloudflare R2（而非仅本地目录）。
2. 未付费用户访问付费内容时显示“模糊正文预览”，不是 404 或仅订阅提示。
3. 平台子域名和租户自定义域名都走 Cloudflare SaaS Custom Hostnames 自动证书。
4. 保留可灰度、可回滚路径，避免一次性大切换。

---

## 2. 设计原则

1. 控制面与数据面分离：`cms-server` 负责“域名/构建/权限决策”，Cloudflare 负责“证书/边缘分发”。
2. 先兼容再替换：通过 `edge.provider` 配置支持 `caddy | cloudflare`，先灰度后默认。
3. 不牺牲租户隔离：域名、发布版本、内容访问都严格绑定 `tenant_id`。
4. 付费门控“体验优先 + 安全可控”：匿名可看模糊预览，完整内容仅授权可得。

---

## 3. 总体架构

```mermaid
flowchart LR
  A["Creator Publish"] --> B["Builder Render"]
  B --> C["Build Artifact (local tmp)"]
  C --> D["Upload to Cloudflare R2"]
  D --> E["Publish Pointer Switch (DB + KV)"]
  E --> F["Cloudflare Worker"]
  F --> G["R2 Static Objects"]
  F --> H["cms-server Access Check API"]
  I["Domain Bind/Verify"] --> J["cms-server Domain Service"]
  J --> K["Cloudflare Custom Hostnames API"]
  K --> F
```

---

## 4. 范围定义

### 4.1 In Scope

1. 新增 Cloudflare Provider（域名绑定、证书状态同步、回滚）。
2. Builder 发布目标抽象，支持 R2。
3. 受限内容双版本产物（`blur/full`）与边缘鉴权分发。
4. 管理端可观察性：域名状态、证书状态、发布版本状态。

### 4.2 Out of Scope（V1 不做）

1. Cloudflare Workers 中完整 SSR（仅静态对象 + 轻鉴权）。
2. 旧主题自动改造为“高级加密防抓取”方案（先做模糊预览方案）。
3. 一次性移除 Caddy（先保留 fallback）。

---

## 5. 配置设计

新增配置块（示例）：

```yaml
edge:
  provider: "cloudflare" # caddy | cloudflare

cloudflare:
  api_token: "${CF_API_TOKEN}"
  zone_id: "${CF_ZONE_ID}"
  account_id: "${CF_ACCOUNT_ID}"
  platform_domain: "263x.com"
  edge_hostname: "edge.263x.com"   # SaaS fallback origin/CNAME target
  worker_route: "*/*"
  worker_name: "cms-edge-router"
  custom_hostname_fallback_origin: "edge.263x.com"
  custom_hostname_validation_method: "txt"
  webhook_secret: "${CF_WEBHOOK_SECRET}"
  enable_custom_hostnames: true
  enable_worker_routing: true
  enable_cache_purge: true

r2:
  enabled: true
  bucket: "cms-sites"
  endpoint: "https://${CF_ACCOUNT_ID}.r2.cloudflarestorage.com"
  access_key_id: "${R2_ACCESS_KEY_ID}"
  secret_access_key: "${R2_SECRET_ACCESS_KEY}"
  public_base_url: "https://pub.263x.com" # 可选（若走公开桶/CDN）
  prefix: "sites"
```

说明：
1. `edge.provider` 是总开关，防止把 Cloudflare 与 Caddy 混用造成覆盖冲突。
2. `platform_domain` 用于默认子域名（`{sub}.263x.com`）策略。
3. R2 建议私有桶 + Worker 读取，不直接公开桶根目录。

---

## 6. 数据模型变更

## 6.1 `tenant_domains` 扩展字段

新增字段：

1. `provider` varchar(20) 默认 `caddy`（后续可为 `cloudflare`）。
2. `provider_ref` varchar(128)（Cloudflare custom hostname id）。
3. `provider_status` varchar(32)（`pending/initializing/active/failed/deleted`）。
4. `cert_status` varchar(32)（`pending/active/failed/expiring`）。
5. `cert_error` text（最近失败原因）。
6. `last_synced_at` datetime。

## 6.2 新增发布表

### `tenant_releases`

1. `id`
2. `tenant_id`
3. `build_job_id`
4. `storage_provider` (`local|r2`)
5. `storage_prefix`（例如 `sites/tenant-2/releases/20260410-120001/`）
6. `manifest_json`
7. `status` (`uploading|ready|published|failed|rolled_back`)
8. `published_at`

### `tenant_publish_pointer`

1. `tenant_id`（unique）
2. `active_release_id`
3. `updated_at`

用途：实现原子切换与快速回滚，不依赖目录 rename。

---

## 7. Builder 发布设计（R2）

## 7.1 发布接口抽象

新增接口：

```go
type PublishTarget interface {
    UploadDir(ctx context.Context, tenantID uint64, buildID string, localDir string) (prefix string, manifest PublishManifest, err error)
    Promote(ctx context.Context, tenantID uint64, releaseID uint64) error
    Rollback(ctx context.Context, tenantID uint64, toReleaseID uint64) error
}
```

实现：
1. `LocalTarget`：保持现有本地行为。
2. `R2Target`：上传到 R2，写入 manifest，更新 `tenant_publish_pointer`。

## 7.2 R2 key 规划

```text
sites/tenant-{id}/releases/{build_job_id}/
  manifest.json
  public/...                # 普通公开文件
  protected/blur/...        # 未付费可见模糊版
  protected/full/...        # 付费完整版
  assets/...
```

## 7.3 增量发布

1. Builder 计算文件哈希，仅上传变更对象。
2. manifest 记录 `path -> etag/hash/cache-control`。
3. 发布成功后触发 Cloudflare Cache Tag purge（`tenant:{id}`）。

---

## 8. 付费内容“模糊显示”方案

## 8.1 内容产物策略

对于含付费区块（`<!-- paid -->`）的文章，构建两份页面：

1. `blur` 版本：保留结构与段落，但付费区块输出“模糊化正文”。
2. `full` 版本：完整正文，仅授权访问。

## 8.2 模糊化规则（V1）

1. 标题、目录、前导摘要正常显示。
2. 付费段落按句保留长度轮廓并字符脱敏（例如汉字替换为 `█`，英文替换为 `•`），再叠加 CSS `filter: blur(4px)`。
3. 不返回“订阅后可见”整页阻断，改为内嵌轻提示条（非强中断）。

说明：V1 的目标是“体验上可预览”，不是抗逆向加密方案。

## 8.3 边缘访问决策

Worker 请求流程：

1. 根据 `Host` 解析 `tenant_id`。
2. 判断请求资源是否受保护页面。
3. 校验访问令牌（短期 JWT/签名 token）并检查订阅状态缓存。
4. 通过则返回 `protected/full/*`，否则返回 `protected/blur/*`。

订阅校验来源：

1. 优先读取 edge 缓存（KV，短 TTL）。
2. 缓存 miss 时回源 `cms-server` 鉴权接口。

---

## 9. Cloudflare 域名与证书集成设计

## 9.1 域名生命周期

1. 创作者添加域名 -> `tenant_domains` 记录 `pending`。
2. 后端生成 TXT/CNAME 验证信息。
3. 验证通过后调用 Cloudflare Custom Hostnames API 创建 hostname。
4. Cloudflare 回调/轮询证书状态，更新 `provider_status + cert_status`。
5. `active` 后才进入流量切换。

## 9.2 签发范围

允许签发的域名来源：

1. 平台配置域名体系（如 `app.263x.com`、`www.263x.com`、`*.263x.com`）。
2. 后台已创建并验证通过的租户自定义域名。

拒绝策略：

1. 未验证域名不得进入签发。
2. 跨租户冲突（同域名）直接拒绝并返回冲突错误。

## 9.3 回滚与失败自动恢复

1. 若 Cloudflare API 调用失败：事务回滚 DB 状态，不改线上路由。
2. 若证书失败：保留上一个 `active` 绑定，不覆盖。
3. 后台支持“重试签发”与“强制解绑”。

---

## 10. API 设计（新增/调整）

## 10.1 域名控制面

1. `POST /api/v1/creator/domains/:id/provision`  
   - 触发 Cloudflare hostname 创建/重试。
2. `GET /api/v1/creator/domains/:id/status`  
   - 返回验证、证书、provider 状态。
3. `POST /api/v1/internal/cloudflare/webhook`  
   - 接收 Cloudflare hostname/ssl 状态事件（签名校验）。

## 10.2 发布控制面

1. `GET /api/v1/creator/releases`（构建产物列表）
2. `POST /api/v1/creator/releases/:id/promote`
3. `POST /api/v1/creator/releases/:id/rollback`

## 10.3 边缘鉴权

1. `GET /api/v1/internal/edge/access-check?tenant_id=&path=`  
   - Worker 回源校验用户对目标内容是否拥有 full 权限。

---

## 11. 前端与体验变更

1. 创作者域名页新增字段：`provider_status/cert_status/最后同步时间/失败原因`。
2. 创作者构建页新增：`发布目标(local/r2)`、`release id`、`promote/rollback` 操作。
3. 内容页前端组件保留 `PaywallBanner`，但默认展示“模糊正文 + 非阻断提示”。
4. 管理端增加 Cloudflare 集成状态总览（API token 健康、回调延迟、失败率）。

---

## 12. 安全与风控

1. Cloudflare API Token 最小权限化（Custom Hostnames + Workers + Cache Purge）。
2. Worker -> cms-server 内部鉴权接口使用 HMAC 签名头，禁止公网滥用。
3. 域名操作限流（租户维度 + IP 维度）。
4. 审计日志记录：域名创建、验证、签发、失败、回滚、发布切换。
5. R2 对象默认私有，禁止目录列表。

---

## 13. 分阶段实施建议

### Phase 1（P0）

1. 抽象 `edge.provider` 与 `PublishTarget`。
2. 接入 R2 上传 + `tenant_releases` + publish pointer。
3. Worker 按 tenant 从 R2 提供基础静态站点（无付费分流）。

### Phase 2（P1）

1. 接入 Custom Hostnames 全链路（创建/状态同步/回滚）。
2. 平台域名 + 默认子域名 + 租户自定义域名统一托管。

### Phase 3（P1）

1. 付费内容双版本构建（blur/full）。
2. Worker 边缘鉴权分流 + 短 TTL 缓存。

### Phase 4（P2）

1. 全量迁移租户到 Cloudflare provider。
2. Caddy 降级为可选 fallback（默认关闭）。

---

## 14. 测试计划（设计期）

## 14.1 单元测试

1. R2 上传 manifest 生成、增量哈希比较、失败重试。
2. 域名冲突检测、provider 状态迁移、回滚逻辑。
3. 付费区块 blur/full 渲染一致性。

## 14.2 集成测试

1. 发布任务 -> R2 -> promote -> 边缘可访问。
2. 自定义域名验证通过 -> 签发 active -> 可访问。
3. 证书失败时自动回滚，线上旧站不受影响。

## 14.3 端到端测试

1. 未登录/未付费访问受限文章：看到模糊内容，不是 404。
2. 已付费访问同链接：返回完整内容。
3. 切换版本后 60s 内全网命中新内容（含 cache purge 校验）。

---

## 15. 待评审决策点

1. 付费 full 鉴权令牌采用哪种形态：
   - A. Worker 回源实时校验（实现简单，回源成本高）
   - B. 短期签名 token + 边缘离线校验（性能更好，设计复杂）
2. R2 是否采用“私有桶 + Worker 唯一出口”（推荐）或“公开桶 + 规则限制”。
3. `app/www/platform` 是否全部纳入 Cloudflare provider 自动管理（推荐），避免静态绑定与动态绑定双轨冲突。

---

## 16. 结论

该方案把“域名证书不稳定、发布路径分裂、付费体验割裂”三类问题合并治理：  
用 Cloudflare 接管证书与边缘路由，用 R2 接管发布产物存储，用 `blur/full` 双版本实现付费预览体验。  
建议先按 Phase 1 做最小闭环，再逐步替换现网 Caddy 数据面。
