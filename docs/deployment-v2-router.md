# LookingGlass CMS V2 部署指南（Router 架构）

日期：2026-04-13
适用分支：`codex/fixed`

---

## 1. 架构概览

```text
                  ┌──────────────────────────┐
                  │  Caddy (TLS termination)  │
                  │                           │
                  │  https://*  → proxy 9000  │
                  │  http://*   → proxy 9000  │
                  │  on_demand_tls { ask .. } │
                  └─────────────┬─────────────┘
                                │ 全部请求
                                ▼
┌─────────────────────────────────────────────────────────┐
│               cms-router (:9000)                        │
│                                                         │
│  1. Host → tenant 解析（DB 缓存）                       │
│  2. /api/* → 反向代理到 cms-server:8080                 │
│  3. 前端管理域名 → 反向代理到 Next.js:3000              │
│  4. 静态资源 → 直接读取 public/@slug/public/            │
│  5. 页面 → 查 manifest                                  │
│     public  → public/@slug/public/{path}                │
│     protect → 回源校验 → full/ 或 blur/                 │
└────────────┬───────────────────┬────────────────────────┘
             │                   │
             ▼                   ▼
  ┌──────────────┐    ┌────────────────────────┐
  │ cms-server   │    │ 本地文件系统            │
  │ (:8080)      │    │                        │
  │ - 业务API    │    │ public/@{slug}/        │
  │ - 订阅校验   │    │   manifest.json        │
  │ - on-demand  │    │   public/              │
  │   check      │    │   protected/blur/      │
  └──────────────┘    │   protected/full/      │
                      └────────────────────────┘
```

### 组件职责

| 组件 | 端口 | 职责 |
|------|------|------|
| **Caddy** | 443/80 | TLS termination + on-demand 证书；全量转发到 Router |
| **cms-router** | 9000 | 域名→租户解析、manifest 查询、blur/full 分发、API/前端反代 |
| **cms-server** | 8080 | 业务 API、鉴权、订阅校验（access-check）、on-demand TLS 校验 |
| **cms-builder** | - | 消费 RabbitMQ 构建任务、产出 dual-version 静态站点 |
| **MySQL** | 3306 | 主数据库 |
| **RabbitMQ** | 5672 | 异步构建任务队列 |
| **Next.js** | 3000 | 前端管理页面 |

---

## 2. 相比 V1 的变更

| 变更项 | V1（旧） | V2（新） |
|--------|----------|----------|
| Caddy 职责 | TLS + per-domain 路由 + 静态文件 + API 代理 | 仅 TLS termination |
| 域名路由 | Caddy JSON `/load` 动态推送 | cms-router DB 查询 + 缓存 |
| 付费内容 | 完整 HTML 裸露 | Builder 产出 blur/full 双版本 |
| 访问控制 | 无 | Router 回源 cms-server 校验订阅 |
| Caddy 配置 | 动态生成，启动同步+定时 reconcile | 静态 Caddyfile，无运行时推送 |
| 新增二进制 | - | `cms-router` |

---

## 3. 环境要求

### 必须

| 依赖 | 版本要求 | 说明 |
|------|----------|------|
| Go | >= 1.22 | 编译三个二进制 (server / builder / router) |
| Node.js | >= 20 | 前端编译 |
| MySQL | >= 8.0 | 主数据库 |
| RabbitMQ | >= 3.x | 异步构建队列 |

### 可选

| 依赖 | 用途 | 何时需要 |
|------|------|----------|
| Caddy | TLS termination | 生产环境自定义域名 HTTPS |
| Redis | 分布式缓存 | 多实例部署 |
| S3/R2 | 对象存储 | 分布式存储（未来阶段） |

---

## 4. 编译

```bash
# 编译全部三个二进制（server + builder + router）
./scripts/build-all.sh

# 产出：
#   ./bin/cms-server
#   ./bin/cms-builder
#   ./bin/cms-router
```

交叉编译（Linux 部署）:

```bash
GOOS=linux GOARCH=amd64 ./scripts/build-all.sh
```

---

## 5. 配置

### 5.1 环境变量

新建 `.env` 文件：

```bash
# ===== 数据库 =====
DB_DSN=cms:cms_password@tcp(127.0.0.1:3306)/cms?charset=utf8mb4&parseTime=True&loc=Local

# ===== RabbitMQ =====
RABBITMQ_URL=amqp://cms:cms_password@127.0.0.1:5672/

# ===== 安全 =====
JWT_SECRET=<64 字节随机 hex>
INTERNAL_KEY=<32 字节随机字符串>       # Router ↔ Server 共享密钥
CADDY_ASK_TOKEN=<随机字符串>           # Caddy on-demand TLS 校验 token

# ===== Router =====
ROUTER_LISTEN=:9000
ROUTER_PUBLIC_ROOT=./public            # 构建产物根目录
ROUTER_BACKEND_ADDR=127.0.0.1:8080    # cms-server 地址
ROUTER_FRONTEND_ADDR=127.0.0.1:3000   # Next.js 地址
ROUTER_FRONTEND_DOMAINS=app.263x.com,app.localhost   # 转发到前端的域名
ROUTER_PLATFORM_DOMAIN=263x.com        # 平台主域名
ROUTER_INTERNAL_KEY=${INTERNAL_KEY}    # 与 INTERNAL_KEY 保持一致

# ===== Caddy =====
CMS_SERVER_ADDR=127.0.0.1:8080
CMS_ROUTER_ADDR=127.0.0.1:9000
```

### 5.2 cms-server 配置 (`config/config.yaml`)

在现有配置基础上新增：

```yaml
server:
  port: 8080
  mode: release
  platform_domain: "263x.com"
  internal_key: "${INTERNAL_KEY}"      # 新增：内部 API 共享密钥

# Caddy 简化：仅保留 on-demand TLS 相关配置
caddy:
  enabled: false                       # 不再需要动态配置推送
  admin_api: "http://localhost:2019"
  backend_addr: "127.0.0.1:8080"
  on_demand_enabled: true
  on_demand_ask_token: "${CADDY_ASK_TOKEN}"
```

### 5.3 cms-router 配置

Router 通过环境变量配置，无需 YAML 文件：

| 环境变量 | 默认值 | 说明 |
|----------|--------|------|
| `ROUTER_LISTEN` | `:9000` | 监听地址 |
| `ROUTER_PUBLIC_ROOT` | `./public` | 构建产物根目录（包含 `@{slug}/` 子目录） |
| `ROUTER_BACKEND_ADDR` | `localhost:8080` | cms-server 地址 |
| `ROUTER_FRONTEND_ADDR` | `localhost:3000` | Next.js 地址 |
| `ROUTER_FRONTEND_DOMAINS` | - | 逗号分隔的前端域名列表 |
| `ROUTER_PLATFORM_DOMAIN` | `263x.com` | 平台主域名 |
| `ROUTER_INTERNAL_KEY` | - | 内部 API 共享密钥 |
| `ROUTER_ACCESS_CHECK_TIMEOUT` | `3s` | 回源校验超时（超时降级为 blur） |
| `ROUTER_MANIFEST_CACHE_TTL` | `30s` | manifest 缓存刷新间隔 |
| `ROUTER_TENANT_CACHE_TTL` | `60s` | 域名→租户缓存 TTL |
| `DB_DSN` 或 `CMS_DSN` | - | MySQL DSN（Router 需要查询租户表） |
| `DB_USER` / `DB_PASSWORD` / `DB_HOST` / `DB_PORT` / `DB_NAME` | cms/cms_password/127.0.0.1/3306/cms | 当 DSN 未设置时的备选项 |

### 5.4 Caddyfile (`config/Caddyfile.production`)

```caddyfile
{
    auto_https disable_redirects
    on_demand_tls {
        ask http://{$CMS_SERVER_ADDR:cms-server:8080}/api/v1/internal/caddy/on-demand-check?token={$CADDY_ASK_TOKEN}
    }
}

https:// {
    tls {
        on_demand
    }
    reverse_proxy {$CMS_ROUTER_ADDR:cms-router:9000}
}

http:// {
    reverse_proxy {$CMS_ROUTER_ADDR:cms-router:9000}
}
```

---

## 6. 构建产物目录结构

Builder 对每个租户产出以下结构：

```
public/
  @alice/
    manifest.json                   # 页面清单 + 保护标记
    index.html                      # 首页（列表页）
    sitemap.xml
    feed.xml
    category/
      tech/index.html
    tag/
      go/index.html
    page/
      2/index.html
    public/                         # 公开页面
      hello-world/index.html
      about/index.html
    protected/                      # 受保护页面
      blur/                         # 模糊预览版（匿名可读）
        premium-article/index.html
      full/                         # 完整版（订阅者可读）
        premium-article/index.html
    static/                         # 主题静态资源
      style.css
      main.js
```

### manifest.json 示例

```json
{
  "tenant_id": 2,
  "slug": "alice",
  "build_id": "a1b2c3d4-...",
  "built_at": "2026-04-13T10:30:00Z",
  "theme": "developer-blog",
  "entries": {
    "hello-world/index.html": {
      "protected": false,
      "content_id": 10
    },
    "premium-article/index.html": {
      "protected": true,
      "content_id": 42,
      "visibility": "subscription_required",
      "has_paid_blocks": true
    }
  },
  "assets": ["static/style.css", "static/main.js"]
}
```

---

## 7. 单机部署步骤

### 7.1 目录准备

```bash
mkdir -p storage content-files public repos data/tenants
```

### 7.2 数据库迁移

```bash
# 应用所有迁移脚本
for f in migrations/*.sql; do
  echo "==> $f"
  mysql -h127.0.0.1 -ucms -pcms_password cms < "$f"
done
```

### 7.3 启动服务（进程模式）

按以下顺序启动（建议使用 systemd 或 supervisor 管理）：

```bash
# 1. cms-server（API + 订阅校验 + on-demand TLS check）
source .env
./bin/cms-server --config config/config.yaml &

# 2. cms-builder（构建工作者）
./bin/cms-builder --config config/builder.yaml &

# 3. cms-router（请求路由 + 访问控制）
source .env
./bin/cms-router &

# 4. Next.js 前端（管理页面）
cd frontend && npm start &

# 5. Caddy（TLS termination，仅生产环境需要）
caddy run --config config/Caddyfile.production &
```

### 7.4 本地开发（无 Caddy）

本地开发时可省略 Caddy，直接访问 Router：

```bash
# 启动 MySQL + RabbitMQ
docker-compose up -d

# 启动后端三件套
./bin/cms-server --config config/config.yaml &
./bin/cms-builder --config config/builder.yaml &
ROUTER_PLATFORM_DOMAIN=localhost ROUTER_FRONTEND_DOMAINS=app.localhost ./bin/cms-router &

# 启动前端
cd frontend && npm run dev &
```

访问方式：
- 管理页面: `http://app.localhost:9000`
- 租户站点: `http://{slug}.localhost:9000`
- API: `http://localhost:9000/api/v1/...`

---

## 8. Docker 部署

### 8.1 环境变量文件 (`.env.docker`)

```bash
# Database
MYSQL_DATABASE=cms
MYSQL_USER=cms
MYSQL_PASSWORD=cms_password
MYSQL_ROOT_PASSWORD=root_password
DB_DSN=cms:cms_password@tcp(mysql:3306)/cms?charset=utf8mb4&parseTime=True&loc=Local

# RabbitMQ
RABBITMQ_USER=cms
RABBITMQ_PASS=cms_password
RABBITMQ_URL=amqp://cms:cms_password@rabbitmq:5672/

# Security
JWT_SECRET=replace_with_64_hex_or_long_random_string
INTERNAL_KEY=replace_with_random_internal_key
CADDY_ASK_TOKEN=replace_with_random_ask_token

# Router
ROUTER_LISTEN=:9000
ROUTER_PUBLIC_ROOT=/app/public
ROUTER_BACKEND_ADDR=cms-server:8080
ROUTER_FRONTEND_ADDR=frontend:3000
ROUTER_FRONTEND_DOMAINS=app.263x.com
ROUTER_PLATFORM_DOMAIN=263x.com
ROUTER_INTERNAL_KEY=${INTERNAL_KEY}

# Caddy
CMS_SERVER_ADDR=cms-server:8080
CMS_ROUTER_ADDR=cms-router:9000
```

### 8.2 Docker 网络

```bash
docker network create cms-net || true
```

### 8.3 基础设施

```bash
# MySQL
docker run -d --name mysql --network cms-net \
  -p 3306:3306 \
  --env-file .env.docker \
  -v cms-mysql-data:/var/lib/mysql \
  mysql:8.0

# RabbitMQ
docker run -d --name rabbitmq --network cms-net \
  -p 5672:5672 -p 15672:15672 \
  -e RABBITMQ_DEFAULT_USER=cms \
  -e RABBITMQ_DEFAULT_PASS=cms_password \
  -v cms-rabbitmq-data:/var/lib/rabbitmq \
  rabbitmq:3-management
```

### 8.4 数据库迁移

```bash
docker run --rm --network cms-net \
  --env-file .env.docker \
  -v "$PWD/migrations:/migrations:ro" \
  mysql:8.0 sh -lc '
    set -e
    for f in /migrations/*.sql; do
      echo "==> $f"
      mysql -hmysql -u"$MYSQL_USER" -p"$MYSQL_PASSWORD" "$MYSQL_DATABASE" < "$f"
    done
  '
```

### 8.5 应用服务

```bash
# cms-server
docker run -d --name cms-server --network cms-net \
  -p 8080:8080 \
  --env-file .env.docker \
  -e CMS_CONFIG=/app/config/config.docker.yaml \
  -v "$PWD/config/config.docker.yaml:/app/config/config.docker.yaml:ro" \
  -v "$PWD/themes:/app/themes:ro" \
  -v "$PWD/storage:/app/storage" \
  -v "$PWD/content-files:/app/content-files" \
  -v "$PWD/public:/app/public" \
  your-registry/cms-server:latest

# cms-builder
docker run -d --name cms-builder --network cms-net \
  --env-file .env.docker \
  -e CMS_BUILDER_CONFIG=/app/config/builder.docker.yaml \
  -v "$PWD/config/builder.docker.yaml:/app/config/builder.docker.yaml:ro" \
  -v "$PWD/themes:/app/themes:ro" \
  -v "$PWD/public:/app/public" \
  -v "$PWD/data/tenants:/app/data/tenants" \
  your-registry/cms-builder:latest

# cms-router （必须与 builder 共享 public/ 卷）
docker run -d --name cms-router --network cms-net \
  -p 9000:9000 \
  --env-file .env.docker \
  -v "$PWD/public:/app/public:ro" \
  your-registry/cms-router:latest

# Caddy（生产 TLS）
docker run -d --name caddy --network cms-net \
  -p 80:80 -p 443:443 \
  --env-file .env.docker \
  -v "$PWD/config/Caddyfile.production:/etc/caddy/Caddyfile:ro" \
  -v caddy-data:/data \
  -v caddy-config:/config \
  caddy:2-alpine
```

### 8.6 关键卷共享

```
public/  ←── cms-builder (读写)
         ←── cms-router  (只读)

themes/  ←── cms-server  (只读，模板管理)
         ←── cms-builder (只读，构建读取)

data/tenants/ ←── cms-server (读写，tenantfs)
              ←── cms-builder (读写，tenantfs)
```

> **重要**: `cms-router` 和 `cms-builder` 必须共享同一个 `public/` 目录。
> Builder 写入构建产物，Router 从中读取并提供服务。

---

## 9. systemd 服务文件参考

### cms-server.service

```ini
[Unit]
Description=LookingGlass CMS Server
After=network.target mysql.service

[Service]
Type=simple
User=cms
WorkingDirectory=/opt/cms
EnvironmentFile=/opt/cms/.env
ExecStart=/opt/cms/bin/cms-server --config /opt/cms/config/config.yaml
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```

### cms-builder.service

```ini
[Unit]
Description=LookingGlass CMS Builder
After=network.target mysql.service rabbitmq.service

[Service]
Type=simple
User=cms
WorkingDirectory=/opt/cms
EnvironmentFile=/opt/cms/.env
ExecStart=/opt/cms/bin/cms-builder --config /opt/cms/config/builder.yaml
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```

### cms-router.service

```ini
[Unit]
Description=LookingGlass CMS Router
After=network.target mysql.service cms-server.service

[Service]
Type=simple
User=cms
WorkingDirectory=/opt/cms
EnvironmentFile=/opt/cms/.env
ExecStart=/opt/cms/bin/cms-router
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
```

---

## 10. 启动后验收

### 10.1 健康检查

```bash
# cms-server
curl -sS http://localhost:8080/health
# → {"status":"ok"}

# cms-router (通过任意租户域名)
curl -sS http://localhost:9000/health
# → {"status":"ok"} （由 cms-server 返回）
```

### 10.2 租户站点访问

```bash
# 假设存在租户 slug=alice，平台域名 263x.com
curl -s -H "Host: alice.263x.com" http://localhost:9000/
# → 应返回首页 HTML（或"站点正在建设中"）
```

### 10.3 构建触发

```bash
# 触发构建（需管理员 token）
curl -X POST http://localhost:8080/api/v1/internal/build \
  -H "Content-Type: application/json" \
  -d '{"tenant_id": 2, "full_rebuild": true}'

# 查看构建状态
mysql -ucms -pcms_password cms \
  -e "SELECT id, tenant_id, status, reason FROM build_jobs ORDER BY id DESC LIMIT 5;"
```

### 10.4 付费内容验证

```bash
# 匿名访问受保护页面 → 应返回 blur 版本
curl -s -H "Host: alice.263x.com" http://localhost:9000/premium-article/ | grep -c "cms-blurred"
# → 应大于 0

# 订阅用户访问 → 应返回 full 版本
curl -s -H "Host: alice.263x.com" \
  -H "Cookie: visitor_token=<valid_jwt>" \
  http://localhost:9000/premium-article/ | grep -c "cms-blurred"
# → 应等于 0
```

### 10.5 manifest 检查

```bash
cat public/@alice/manifest.json | python3 -m json.tool
# → 查看 entries 中 protected=true 的页面
```

---

## 11. 请求流转详解

### 11.1 公开页面

```
Caddy → Router(:9000) → resolveTenant(host) → loadManifest → entry.Protected=false
  → serveFile("public/@alice/public/hello-world/index.html")
```

### 11.2 受保护页面（匿名）

```
Caddy → Router → entry.Protected=true → extractToken → 无 token
  → serveFile("public/@alice/protected/blur/premium-article/index.html")
```

### 11.3 受保护页面（订阅用户）

```
Caddy → Router → entry.Protected=true → extractToken → 有 JWT
  → GET http://cms-server:8080/api/v1/internal/router/access-check
        ?tenant_id=2&content_id=42
        Authorization: Bearer {jwt}
        X-Internal-Key: {key}
  → {"allowed": true} → serveFile("protected/full/...")
```

### 11.4 API 请求

```
Caddy → Router → path=/api/v1/... → reverseProxy → cms-server:8080
```

### 11.5 前端管理页面

```
Caddy → Router → host=app.263x.com → reverseProxy → Next.js:3000
```

---

## 12. 安全注意事项

| 项目 | 说明 |
|------|------|
| `INTERNAL_KEY` | Router 与 Server 之间的共享密钥，必须设置且足够长（>= 32 字符） |
| `JWT_SECRET` | JWT 签名密钥，勿泄露，建议 >= 64 字节 hex |
| `CADDY_ASK_TOKEN` | Caddy on-demand TLS 校验 token，防止任意域名申请证书 |
| Blur 内容 | 构建时字符级脱敏，源码中无可恢复的原文或原图 |
| 超时降级 | Router 访问校验超时（默认 3s）自动降级为 blur（安全侧） |
| 前端域名白名单 | `ROUTER_FRONTEND_DOMAINS` 限制哪些域名转发到 Next.js |

---

## 13. 故障排查

### 13.1 租户站点显示 "站点正在建设中"

**原因**: 找不到 `manifest.json`，可能构建未完成或路径不对。

```bash
# 检查构建产物是否存在
ls -la public/@{slug}/manifest.json

# 检查 Router 日志
journalctl -u cms-router -f
# 看 "manifest load failed" 日志
```

### 13.2 付费内容始终显示 blur

**原因**: access-check 失败（超时、token 无效、无订阅）。

```bash
# 直接测试 access-check API
curl -v "http://localhost:8080/api/v1/internal/router/access-check?tenant_id=2&content_id=42" \
  -H "Authorization: Bearer <visitor_jwt>" \
  -H "X-Internal-Key: <internal_key>"
# → 检查 allowed 和 reason
```

### 13.3 构建一直 queued

**原因**: `cms-builder` 未启动或 RabbitMQ 连接失败。

```bash
# 检查 builder 日志
journalctl -u cms-builder -f

# 检查 RabbitMQ 队列
rabbitmqctl list_queues
```

### 13.4 自定义域名无法访问

**原因**: Caddy 的 on-demand TLS 校验失败（域名未注册或 ask token 错误）。

```bash
# 手动测试 on-demand check
curl "http://localhost:8080/api/v1/internal/caddy/on-demand-check?domain=custom.com&token=<ask_token>"
```

### 13.5 INTERNAL_KEY 不匹配

**症状**: access-check 返回 `"invalid internal key"`。

**修复**: 确保 `cms-server` 的 `server.internal_key` 和 `cms-router` 的 `ROUTER_INTERNAL_KEY` 值一致。

---

## 14. 升级路径（从 V1 迁移）

1. **编译新二进制**: `./scripts/build-all.sh`（现在包含 `cms-router`）
2. **更新配置**: `config.yaml` 添加 `server.internal_key`
3. **替换 Caddyfile**: 用 `config/Caddyfile.production` 替换原有 Caddyfile
4. **触发全量重建**: 所有租户需要重新构建以生成 `manifest.json` 和 blur/full 双版本

   ```bash
   # 对每个活跃租户触发重建
   mysql -ucms -pcms_password cms -Ne \
     "SELECT id FROM tenants WHERE status='active' AND deleted_at IS NULL" | \
   while read tid; do
     curl -X POST http://localhost:8080/api/v1/internal/build \
       -H "Content-Type: application/json" \
       -d "{\"tenant_id\": $tid, \"full_rebuild\": true}"
   done
   ```

5. **启动 cms-router**: `./bin/cms-router`
6. **重启 Caddy**: `caddy reload --config config/Caddyfile.production`
7. **验证**: 按第 10 节进行验收
