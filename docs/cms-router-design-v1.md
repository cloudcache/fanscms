# cms-router 设计文档 V1（边缘路由 + Caddy 简化 + 付费门控）

日期：2026-04-12  
状态：Draft（先评审，后编码）  
分支：`codex/fixed`  
前置：tenantfs 租户隔离（已完成）

---

## 1. 背景与目标

### 1.1 当前问题

1. **Caddy 集成脆弱**：全量 JSON `/load` 推送，一个域名冲突导致全部失败；`ensurePlatformSubdomainBinding` 在每个请求路径上触发 reload；Caddy 重启后丢失运行时配置。
2. **静态站点无访问门控**：SSG 输出完整 HTML 到 `public/@slug/`，Caddy 的 `file_server` 直接提供——付费内容裸露，任何人可读。
3. **职责混杂**：Caddy 同时承担 TLS termination、Host→tenant 路由、静态文件服务、`/api/*` 反向代理，导致配置生成逻辑极其复杂。

### 1.2 设计目标

1. 引入 `cms-router`（Go HTTP 服务），统一接管租户子站点请求的路由与访问决策。
2. Caddy 降级为 **TLS termination + 全量反向代理**，不再管理 per-domain 路由。
3. SSG 构建器对付费内容产出 `blur`（模糊预览）和 `full`（完整）两个版本，`cms-router` 根据用户订阅状态决定返回哪个。
4. 整套方案在单机单路径下完全可运行，为后续 R2/Cloudflare 迁移保留接口。

### 1.3 设计原则

1. **控制面/数据面分离**：`cms-server` 负责业务 CRUD 和订阅决策 API，`cms-router` 负责请求路由和文件分发。
2. **最小改动**：复用现有 `tenantfs`、`content.CheckAccess()`、`visitor_subscriptions` 表，不重建订阅模型。
3. **先走通再优化**：本阶段存储为本地 `public/@slug/`，路由决策为实时回源校验，后续再加缓存和 R2。

---

## 2. 总体架构

```
                    ┌──────────────────────────┐
                    │ Caddy (TLS termination)   │
                    │                          │
                    │ https://*  → proxy 9000  │
                    │ http://*   → proxy 9000  │
                    │ on_demand_tls { ask ... } │
                    └────────────┬─────────────┘
                                 │ 全部请求
                                 ▼
┌────────────────────────────────────────────────────────┐
│              cms-router (:9000)                         │
│                                                        │
│  1. Host → tenant 解析                                  │
│  2. 路径分类：/api/* | 静态资源 | 页面                   │
│  3. /api/* → 反向代理到 cms-server:8080                 │
│  4. 静态资源 → 直接读取 public/@slug/                   │
│  5. 页面 → 查 manifest → protected?                    │
│     5a. 非保护 → public/@slug/public/{path}            │
│     5b. 保护 → 回源校验订阅 → full/ 或 blur/            │
└──────────────┬─────────────────┬───────────────────────┘
               │                 │
               ▼                 ▼
    ┌──────────────┐   ┌─────────────────────┐
    │ cms-server   │   │ Local Filesystem    │
    │ (:8080)      │   │                     │
    │              │   │ public/@{slug}/     │
    │ - 业务API    │   │   manifest.json     │
    │ - 订阅校验   │   │   public/           │
    │ - on-demand  │   │   protected/blur/   │
    │   check      │   │   protected/full/   │
    └──────────────┘   └─────────────────────┘
```

---

## 3. 构建产物结构变更

### 3.1 现有结构

```
public/@alice/
  index.html
  posts/
    hello-world/index.html
    premium-article/index.html   ← 付费内容，完整 HTML 裸露
  assets/
    style.css
```

### 3.2 新结构

```
public/@alice/
  manifest.json                  ← 文件清单 + 元数据
  public/                        ← 公开内容（任何人可读）
    index.html
    posts/
      hello-world/index.html
    assets/
      style.css
    sitemap.xml
    robots.txt
    404.html
  protected/                     ← 受保护内容
    blur/                        ← 模糊预览版（匿名可读）
      posts/
        premium-article/index.html
    full/                        ← 完整版（订阅者可读）
      posts/
        premium-article/index.html
```

### 3.3 manifest.json

```json
{
  "tenant_id": 2,
  "slug": "alice",
  "build_id": "20260412-153000-a1b2c3",
  "built_at": "2026-04-12T15:30:00Z",
  "theme": "developer-blog",
  "entries": {
    "posts/hello-world/index.html": {
      "protected": false,
      "content_id": 10
    },
    "posts/premium-article/index.html": {
      "protected": true,
      "content_id": 42,
      "visibility": "subscription_required",
      "required_tier": "",
      "has_paid_blocks": true
    },
    "posts/mixed-article/index.html": {
      "protected": true,
      "content_id": 55,
      "visibility": "public",
      "has_paid_blocks": true
    },
    "index.html": {
      "protected": false
    }
  },
  "assets": [
    "assets/style.css",
    "assets/main.js"
  ]
}
```

说明：
- `entries` 记录所有页面（HTML），标注是否受保护。
- `assets` 记录静态资源（CSS/JS/图片），始终公开。
- Router 首次请求时加载 manifest 到内存，后续按 key 查询。

---

## 4. SSG 构建器变更

### 4.1 付费粒度：页面级 + 块级

系统存在两个层次的付费标记：

**页面级** — `contents.visibility` 字段：
- `public`、`login_required`、`hidden`、`subscription_required`、`tier_required` 等
- 整篇文章受保护

**块级** — markdown 内嵌 `<!-- paid -->` 标签（`block/storage.go` 已实现解析器）：
- `<!-- paid -->...<!-- /paid -->` — 需活跃订阅
- `<!-- paid_once -->...<!-- /paid_once -->` — 需单次购买
- `<!-- paid tier=gold -->...<!-- /paid -->` — 需指定等级
- `<!-- paid tier=silver ttl=90d -->...<!-- /paid -->` — 需指定等级且剩余时长

**关键场景**：一篇文章 `visibility=public` 但内含 `<!-- paid -->` 块。
这意味着整篇文章是公开的（列表页可见、可点击进入），但部分段落需要订阅才能查看。
→ 此类文章仍需生成 blur/full 两版。

**判定逻辑**：

```go
// 需要生成 blur/full 双版本的条件（满足任一即可）：
func (p PageContext) needsDualVersion() bool {
    // 1. 页面级付费
    if p.isPageProtected() {
        return true
    }
    // 2. 块级付费（markdown 中含 <!-- paid --> 标签）
    if p.HasPaidBlocks {
        return true
    }
    return false
}
```

### 4.2 双版本渲染

```go
// render/ssg.go — buildSinglePage 伪代码
func (b *SSGBuilder) buildSinglePage(page PageContext) error {
    relPath := page.outputPath() // e.g. "posts/premium-article/index.html"

    if page.needsDualVersion() {
        // 1. full 版本：所有块可见
        fullPage := page
        fullPage.Content = renderAllSections(page.Sections) // 所有 section 渲染
        fullHTML := b.engine.Render("single.html", fullPage)
        b.writeFile("protected/full/"+relPath, fullHTML)

        // 2. blur 版本：免费块正常，付费块模糊化
        blurPage := page
        blurPage.Content = renderBlurredSections(page.Sections)
        blurPage.HasBlurredContent = true  // 模板显示订阅提示
        blurHTML := b.engine.Render("single.html", blurPage)
        b.writeFile("protected/blur/"+relPath, blurHTML)

        // 3. manifest 标记
        b.manifest.AddProtected(relPath, page.ContentID, page.Visibility,
            page.RequiredTier, page.HasPaidBlocks)
    } else {
        // 纯公开内容
        html := b.engine.Render("single.html", page)
        b.writeFile("public/"+relPath, html)
        b.manifest.AddPublic(relPath, page.ContentID)
    }
    return nil
}

// renderBlurredSections 逐段渲染：free 段正常输出，paid 段模糊化。
// 复用现有 block.ParseAccessTags() 的段落分割结果。
func renderBlurredSections(sections []block.ContentSection) string {
    var buf strings.Builder
    for _, sec := range sections {
        html := markdownToHTML(sec.Content)
        if sec.Access.Type == "free" || sec.Access.Type == "" {
            buf.WriteString(html)
        } else {
            buf.WriteString(blurifyHTML(html))
        }
    }
    return buf.String()
}
```

### 4.3 模糊化规则（V1）

模糊化必须同时处理**文本**和**图像**两类内容：

#### 4.3.1 文本模糊化

```go
// blurifyHTML 对 HTML 中的文本内容做字符级脱敏
// 规则：
// - 保留 HTML 标签结构（<p>, <h2>, <ul>, <blockquote> 等骨架）
// - 中文字符 → '█'
// - 英文字母 → '•'
// - 数字 → '•'
// - 保留空格、标点、换行（维持段落轮廓和视觉节奏）
// - 保留前 N 个字符明文作为引导摘要（可配置，默认 200 字符）
func blurifyHTML(html string) string { ... }
```

#### 4.3.2 图像模糊化

付费块中的图像不能原样输出（否则等于免费看图）：

```go
// blurifyImages 处理 HTML 中的 <img> 标签
// 策略（按优先级）：
// 1. 替换 src 为低分辨率占位图（Builder 构建时生成缩略图 + CSS blur）
// 2. 或：替换 src 为统一的付费占位图（如 /assets/paid-placeholder.svg）
// 3. 保留 alt 文本，添加 CSS class 用于前端样式控制
//
// 输出示例：
//   原始: <img src="/uploads/photo.jpg" alt="示例">
//   模糊: <img src="/assets/blur-placeholder.svg" alt="示例"
//          class="cms-paid-blur" data-original-width="800" data-original-height="600">
func blurifyImages(html string) string { ... }
```

**V1 实现选择**：使用统一占位图 + CSS class（最简单）。
占位图为一个带"订阅可查看"文字的 SVG，由主题提供或 Router 内置。
后续 V2 可升级为 Builder 生成低分辨率缩略图 + `filter: blur(8px)`。

#### 4.3.3 整体 blur 流水线

```go
func blurifyHTML(html string) string {
    html = blurifyImages(html)  // 先处理图片
    html = blurifyText(html)    // 再处理文本
    return html
}
```

说明：
- 模糊化在 Builder 构建时完成，不依赖运行时 JS/CSS。
- 即使用户查看 blur HTML 源码，也只能看到 `████████` 和占位图，无法还原原文和原图。
- 模板通过 `{{ if .HasBlurredContent }}` 展示订阅提示条。
- 付费块的边界用 `<div class="cms-paid-section cms-blurred">` 包裹，主题可自定义样式。

### 4.4 列表页处理

列表页（index.html, category.html 等）中的付费内容条目：
- **标题/摘要/封面正常显示**（吸引点击）
- **标注 `visibility` 标签**（如"订阅可见"）
- 含 `<!-- paid -->` 块的文章在列表中显示"部分内容需订阅"标识
- 无需生成 blur/full 两版——列表页本身不含正文

### 4.5 块级付费与订阅计划的关联（待设计）

当前 `<!-- paid tier=gold -->` 的 tier 是一个字符串标签，与 `visitor_plans` 表尚未建立正式关联。待后续设计：

1. **tier 映射**：`visitor_plans` 表新增 `tier_level` 字段（如 free=0, silver=1, gold=2），`<!-- paid tier=gold -->` 匹配 `tier_level >= 2` 的订阅。
2. **access_scope 联动**：`visitor_plans.access_scope = 'tagged'` 时，仅授权特定分类/标签下的付费块。
3. **paid_once 与单次购买**：需要独立的"内容单次购买"订单类型，与 `visitor_subscriptions` 的 recurring 订阅区分。

本阶段 V1 简化处理：任何 `<!-- paid -->` 块只要用户有该 tenant 的活跃订阅即可查看，不区分 tier/ttl。

### 4.4 输出目录映射

现有 Builder 输出到 `public/@{slug}/`，变更后：
- `public/@{slug}/public/` — 公开页面和资源
- `public/@{slug}/protected/blur/` — 模糊版
- `public/@{slug}/protected/full/` — 完整版
- `public/@{slug}/manifest.json` — 文件清单

**原子切换**不受影响：`build/executor.go` 的 `atomicSwap()` 仍然 rename 整个 `@{slug}` 目录。

---

## 5. cms-router 设计

### 5.1 配置

```yaml
router:
  listen: ":9000"
  public_root: "./public"         # public/@{slug}/ 所在根目录
  backend_addr: "localhost:8080"  # cms-server
  access_check_timeout: 3s       # 回源超时（超时则返回 blur）
  manifest_cache_ttl: 30s        # manifest 缓存刷新间隔
  tenant_cache_ttl: 60s          # 域名→tenant 映射缓存
  platform_domain: "263x.com"    # 平台主域名

  # 前端管理页面代理（app.263x.com → Next.js）
  frontend_addr: "localhost:3000"
  frontend_domains:              # 哪些域名转发到前端
    - "app.263x.com"
    - "app.localhost"
```

### 5.2 请求处理流程

```go
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
    host := normalizeHost(req.Host)

    // 1. 前端管理页面（app.263x.com）
    if r.isFrontendDomain(host) {
        r.proxyFrontend(w, req)
        return
    }

    // 2. 解析 Host → tenant（内存缓存）
    tenant := r.resolveTenant(host)
    if tenant == nil {
        r.serveNotFound(w, req, "unknown domain")
        return
    }

    path := cleanPath(req.URL.Path)

    // 3. API 请求 → 反向代理到 cms-server
    if strings.HasPrefix(path, "/api/") {
        r.proxyBackend(w, req)
        return
    }

    // 4. 加载 manifest
    manifest := r.getManifest(tenant.Slug)
    if manifest == nil {
        // 站点未构建 → 显示"正在建设中"占位页
        r.serveBuildPending(w, tenant)
        return
    }

    // 5. 静态资源（CSS/JS/图片）→ 直接提供
    if manifest.IsAsset(path) {
        r.serveFile(w, req, tenant.Slug, "public/"+path)
        return
    }

    // 6. 页面路由
    entry := manifest.LookupEntry(path)
    if entry == nil {
        // 尝试 404.html
        r.serve404Page(w, req, tenant.Slug)
        return
    }

    if !entry.Protected {
        // 7a. 公开页面
        r.serveFile(w, req, tenant.Slug, "public/"+path)
        return
    }

    // 7b. 受保护页面 → 访问决策
    if r.checkAccess(req, tenant.ID, entry.ContentID) {
        r.serveFile(w, req, tenant.Slug, "protected/full/"+path)
    } else {
        r.serveFile(w, req, tenant.Slug, "protected/blur/"+path)
    }
}
```

### 5.3 租户解析

```go
// resolveTenant 从 Host 解析 tenant，结果缓存。
// 两类域名：
//   1. 平台子域名：{sub}.263x.com → 查 tenants.platform_subdomain
//   2. 自定义域名：custom.com → 查 tenant_domains.domain
func (r *Router) resolveTenant(host string) *TenantInfo {
    // 内存缓存，TTL 60s
    if cached, ok := r.tenantCache.Get(host); ok {
        return cached
    }

    var info TenantInfo
    // 优先检查平台子域名
    if sub := extractSubdomain(host, r.cfg.PlatformDomain); sub != "" {
        // SELECT id, slug FROM tenants
        // WHERE (platform_subdomain = ? OR slug = ?) AND status = 'active' AND deleted_at IS NULL
        err := r.db.Raw(`...`, sub, sub).Scan(&info).Error
    } else {
        // 自定义域名
        // SELECT t.id, t.slug FROM tenant_domains td
        // JOIN tenants t ON t.id = td.tenant_id
        // WHERE td.domain = ? AND td.ssl_status IN ('active','verifying') AND t.status = 'active'
        err := r.db.Raw(`...`, host).Scan(&info).Error
    }

    r.tenantCache.Set(host, &info, r.cfg.TenantCacheTTL)
    return &info
}
```

### 5.4 访问决策

```go
// checkAccess 判断当前请求者是否有权查看 full 版本。
// 策略：从请求中提取 JWT → 回源 cms-server 校验 → 超时则降级返回 blur。
func (r *Router) checkAccess(req *http.Request, tenantID uint64, contentID uint64) bool {
    // 1. 从 Cookie 或 Authorization 头提取 token
    token := extractToken(req)
    if token == "" {
        return false  // 匿名 → blur
    }

    // 2. 回源 cms-server 校验
    //    GET http://cms-server:8080/api/v1/internal/router/access-check
    //      ?tenant_id={tenantID}&content_id={contentID}
    //      Authorization: Bearer {token}
    //      X-Internal-Key: {INTERNAL_KEY}
    ctx, cancel := context.WithTimeout(req.Context(), r.cfg.AccessCheckTimeout)
    defer cancel()

    resp, err := r.backend.Get(ctx, "/api/v1/internal/router/access-check",
        "tenant_id", tenantID, "content_id", contentID, "token", token)

    if err != nil || resp.StatusCode != 200 {
        return false  // 超时或错误 → 降级为 blur（安全侧）
    }

    var result struct { Allowed bool `json:"allowed"` }
    json.NewDecoder(resp.Body).Decode(&result)
    return result.Allowed
}
```

### 5.5 cms-server 新增内部 API

```go
// GET /api/v1/internal/router/access-check
// 参数: tenant_id, content_id, token (visitor JWT)
// Header: X-Internal-Key: {INTERNAL_KEY}
// 返回: { "allowed": bool, "reason": string }
//
// 逻辑：
// 1. 验证 X-Internal-Key
// 2. 解析 visitor JWT → userID, role
// 3. 按 content_id 查询 content（含 visibility, tenant_id）
// 4. 调用 content.CheckAccess(content, userID, role)
//    — 页面级: 检查 visibility + visitor_subscriptions
//    — 块级: V1 简化——有订阅即授权所有 paid 块，不区分 tier
// 5. 返回结果
```

此 API 使用 `INTERNAL_KEY` 保护，仅 Router 可调用。
因为 manifest 已记录 `content_id`，Router 直接传 ID，无需 path→slug 反查。

---

## 6. Caddy 简化

### 6.1 新 Caddyfile

```caddyfile
{
    auto_https disable_redirects
    on_demand_tls {
        ask http://cms-server:8080/api/v1/internal/caddy/on-demand-check?token={$CADDY_ASK_TOKEN}
    }
}

# 所有 HTTPS 域名 → 转发给 Router
https:// {
    tls {
        on_demand
    }
    reverse_proxy cms-router:9000
}

# 所有 HTTP 域名 → 转发给 Router
http:// {
    reverse_proxy cms-router:9000
}
```

### 6.2 代码变更

**删除的逻辑：**
- `caddy/manager.go` 的 `buildConfig()`、`SyncDomains()`、`reloadWithBindings()` — 不再生成 per-domain routes
- `caddy/manager.go` 的 `AddDomainBinding()`、`RemoveDomainBinding()` — 不再维护运行时 binding
- `tenant/handler.go` 的 `ensurePlatformSubdomainBinding()` — 不再在请求路径上触发 Caddy reload
- `cmd/server/main.go` 的 `collectCaddyDynamicBindings()`、startup sync loop、periodic reconcile goroutine

**保留的逻辑：**
- `caddy/ask.go` 的 `AskValidator.Check()` — on-demand TLS 证书签发校验（仍需要）
- Caddy 进程本身 — 仍负责 TLS termination

**新增的逻辑：**
- `cmd/router/main.go` — cms-router 独立二进制入口
- `internal/router/` — router 包：请求处理、租户解析、manifest 缓存、访问决策、反向代理

### 6.3 on-demand-check 的重要性

Caddy 仍需知道哪些域名可以签发证书。`on-demand-check` API 保持不变：
- 查 `tenant_domains` 表（自定义域名）
- 查 `tenants.platform_subdomain`（平台子域名）
- 拒绝未注册域名（防止被利用签发任意证书）

---

## 7. 数据模型变更

### 7.1 无新增表

本阶段不新增数据库表。所有需要的信息已存在：
- `tenants` — slug, platform_subdomain, status
- `tenant_domains` — domain, ssl_status
- `contents` — visibility, required_tier
- `visitor_subscriptions` — user_id, tenant_id, status, expires_at

### 7.2 manifest.json（文件，非 DB）

由 Builder 在构建时生成，存放在 `public/@{slug}/manifest.json`。
Router 从本地文件系统读取并缓存。

---

## 8. 部署拓扑

### 8.1 单机开发环境

```
Caddy (:443/:80)  →  cms-router (:9000)  →  本地文件系统
                           ↕
                     cms-server (:8080)
                           ↕
                        MySQL
                           ↕
                     cms-builder (MQ consumer)
```

全部在同一台机器，共享 `./public/` 目录。

### 8.2 生产环境（不需要 R2 的情况）

```
┌──────────────────┐
│ Caddy (TLS)      │──→ cms-router ──→ 共享存储 /public/@slug/
│ 证书颁发          │         ↕
│ on_demand ask     │    cms-server
└──────────────────┘         ↕
                          MySQL
                             ↕
                     cms-builder (N 台)
                          ↕
                     共享存储 /public/@slug/
```

Router 和 Builder 共享同一个 `public/` 路径（NFS/本地挂载皆可）。

### 8.3 配置文件示例

`config/router.yaml`:
```yaml
router:
  listen: ":9000"
  public_root: "/app/public"
  backend_addr: "cms-server:8080"
  frontend_addr: "frontend:3000"
  frontend_domains:
    - "app.263x.com"
  platform_domain: "263x.com"
  access_check_timeout: 3s
  manifest_cache_ttl: 30s
  tenant_cache_ttl: 60s

database:
  dsn: "${DB_DSN}"
  max_open_conns: 20
  max_idle_conns: 5
```

---

## 9. API 设计

### 9.1 新增内部 API（cms-server 端）

```
GET /api/v1/internal/router/access-check
  Query: tenant_id, content_id
  Header: Authorization: Bearer {visitor_jwt}
          X-Internal-Key: {INTERNAL_KEY}
  Response: { "allowed": bool, "reason": string }
```

逻辑：
1. 验证 `X-Internal-Key`
2. 解析 visitor JWT → userID, role
3. 按 `content_id` 查询 content（含 visibility, tenant_id）
4. 调用 `content.CheckAccess(content, userID, role)`
   - 页面级付费（visibility=subscription_required 等）：检查 visitor_subscriptions
   - 块级付费（has_paid_blocks=true 但 visibility=public）：检查 visitor_subscriptions
   - V1 简化：有活跃订阅即授权所有 paid 块，不区分 tier/ttl
5. 返回结果

### 9.2 保留的内部 API

```
GET /api/v1/internal/caddy/on-demand-check
  — 不变，Caddy 证书签发校验
```

### 9.3 路径到内容 slug 映射

Builder 构建时，页面 URL 遵循规则：
manifest.json 已记录 `content_id`，Router 直接传 ID 到 access-check API，无需 path→slug 反查。

---

## 10. 安全设计

### 10.1 目录遍历防护

Router 的 `serveFile()` 必须：
1. 对路径做 `filepath.Clean()` + prefix 校验
2. 拒绝包含 `..` 的路径
3. 不提供 `manifest.json` 本身（仅供 Router 内部使用）
4. 不暴露 `protected/full/` 目录（只通过访问决策后内部读取）

### 10.2 访问决策安全

- **超时降级到 blur**（不是 full）：安全侧策略。
- **INTERNAL_KEY 保护**：access-check API 不可公网直接调用。
- **JWT 不可伪造**：Router 不自行解析 JWT，委托 cms-server 校验。

### 10.3 on-demand TLS 安全

保持现有设计：
- `ask` endpoint 验证 token
- 只允许已注册域名签发证书
- 建议将 token 从 query string 迁移到 header（P1）

---

## 11. 分阶段实施

### Phase 1（P0 — 本次实施）

1. **SSG Builder**：对 protected 内容生成 blur/full 双版本 + manifest.json
2. **cms-router**：独立 Go 服务，实现完整请求处理流程
3. **cms-server**：新增 `access-check` 内部 API
4. **Caddy**：简化为 TLS proxy（静态 Caddyfile，删除 Manager 的 config 推送）
5. **删除**：`ensurePlatformSubdomainBinding`、`collectCaddyDynamicBindings`、startup sync loop

### Phase 2（P1 — 性能优化）

1. Router 端 access-check 结果缓存（per user+path，TTL 60s）
2. Manifest 文件变更检测（fsnotify 或 build webhook 通知）
3. 租户解析缓存预热（启动时全量加载）

### Phase 3（P2 — R2 迁移）

1. Router 的文件读取从本地 fs 切换为 `StorageBackend` 接口
2. 新增 `R2Backend` 实现
3. Builder 产出通过 `PublishTarget` 上传 R2

---

## 12. 测试计划

### 12.1 单元测试

1. `blurifyText()` — 中文脱敏、英文脱敏、保留摘要明文（200字符）、保留标点空格
2. `blurifyImages()` — `<img>` 替换为占位图、保留 alt、保留尺寸属性
3. `renderBlurredSections()` — free 块正常输出、paid 块模糊化、混合文章正确分段
4. `ParseAccessTags()` + blur 联调 — `<!-- paid tier=gold -->` 块正确识别并模糊
5. `manifest.LookupEntry()` — 路径规范化、不存在的路径、嵌套目录
6. `resolveTenant()` — 平台子域名、自定义域名、未知域名、已停用租户
7. `checkAccess()` — 匿名用户、已订阅用户、过期订阅、超时降级

### 12.2 集成测试

1. 构建含页面级付费内容 → 验证 blur/full 双版本产出正确
2. 构建含块级 `<!-- paid -->` 的混合文章 → blur 版中免费段落正常、付费段落模糊化、图片替换
3. 构建纯公开内容 → 仅产出 public/ 目录，无 protected/
4. Router + cms-server 联调 → 匿名请求返回 blur、已订阅返回 full
5. Caddy + Router 联调 → 自定义域名 TLS 正常签发、请求正确转发

### 12.3 端到端测试

1. 创作者发布付费文章 → 构建 → 匿名访问子站点 → 看到模糊内容（文本脱敏+图片占位）
2. 创作者发布含 `<!-- paid -->` 块的混合文章 → 匿名访问 → 免费部分正常、付费部分模糊
3. 访客订阅 → 再次访问同一页面 → 看到完整内容（含原图）
4. 订阅过期 → 再次访问 → 回到模糊版本
5. 新域名绑定 → Caddy on-demand 签发证书 → Router 正确路由

---

## 13. 决策记录

1. **manifest 中记录 `content_id`** ✅ 选 A
   - access-check 直接按 content_id 查询，精确且快速。
   - 额外记录 `has_paid_blocks` 标志，表示该页面含 `<!-- paid -->` 块级付费标签。
   - 块级标签与订阅计划（tier/ttl）的关联在本阶段简化处理（有订阅即可），待后续专项设计。

2. **blur 策略** ✅ 已扩展
   - 文本：默认 200 字符明文引导 + 后续字符脱敏（`█`/`•`）。
   - 图像：付费块内的 `<img>` 替换为统一占位图（V1），后续可升级为低分辨率缩略图 + CSS blur（V2）。
   - 粒度：块级（`<!-- paid -->` 段落单独模糊），非整页模糊。
   - 可在 tenant 或 content 级别配置摘要长度。

3. **Router 独立二进制** ✅ 选 A
   - `cmd/router/main.go` 作为独立 Go 二进制 `cms-router`。
   - 职责清晰，可独立于 cms-server 扩缩容。

4. **Caddy 静态 Caddyfile** ✅ 选 A
   - 手动管理，不再由代码动态生成/推送。
   - 删除 `caddy/manager.go` 的 buildConfig/SyncDomains/reloadWithBindings 等逻辑。
---

## 14. 结论

引入 `cms-router` 后：
- Caddy 配置从 ~200 行动态 JSON 减少到 ~10 行静态 Caddyfile，已知的 7 个 root cause 中有 5 个（R1/R2/R3/R4/R7）直接消除。
- 付费内容从"静态裸露"变为"blur/full 双版本 + 运行时门控"，首次实现子站点内容变现闭环。
- 支持页面级付费（visibility）和块级付费（`<!-- paid -->`）两种粒度，同一篇文章中免费段落正常、付费段落模糊。
- 模糊化覆盖文本和图像，查看源码也无法还原内容。
- 架构清晰分层：Caddy(TLS) → Router(路由+门控) → Server(业务) → Builder(构建)。
- 为后续 R2/Cloudflare Worker 迁移保留了干净的接口边界（Router 的文件读取可替换为 StorageBackend 接口）。
