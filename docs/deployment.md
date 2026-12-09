# LookingGlass CMS 部署文档

> ⚠️ **Caveat（2026-12-09）**：本文是早期 POC 部署记录，迁移步骤仅覆盖 `001`–`003`，已不适用于当前版本。首次安装请使用安装向导或 `migrations/init.sql`，生产部署请以 [deployment-v2-router.md](deployment-v2-router.md) 与 [deployment-docker-server-builder.md](deployment-docker-server-builder.md) 为准。

## 目录

1. [环境要求](#1-环境要求)
2. [项目结构](#2-项目结构)
3. [本地开发部署（POC）](#3-本地开发部署poc)
4. [生产环境部署](#4-生产环境部署)
5. [配置参考](#5-配置参考)
6. [常见问题](#6-常见问题)

---

## 1. 环境要求

### 必须

| 依赖 | 版本要求 | 说明 |
|------|----------|------|
| Go | ≥ 1.22 | 后端编译运行 |
| Node.js | ≥ 20 | 前端编译运行 |
| MySQL | ≥ 8.0 | 主数据库 |

### 可选（POC 阶段不需要）

| 依赖 | 用途 | 何时需要 |
|------|------|----------|
| Redis | 缓存 + 会话 | 高并发 / 多实例部署 |
| S3 (MinIO/AWS) | 媒体文件存储 | 生产环境分布式存储 |
| Caddy | 反向代理 + HTTPS | 生产环境 / 自定义域名 |
| Docker | 容器化部署 | 生产环境 |

> **POC 阶段说明**：存储使用本地磁盘 (`driver: local`)，缓存使用内存 (`driver: memory`)，无需配置 S3、Redis 或 Caddy。

---

## 2. 项目结构

```
cms/
├── cmd/server/main.go          # 后端入口
├── config/config.yaml          # 后端配置文件
├── migrations/                 # SQL 迁移脚本
│   ├── 001_init_schema.sql     # 基础表 + 角色种子
│   ├── 002_add_tier_fields.sql # 订阅 tier 扩展
│   └── 003_creator_system.sql  # 创作者体系
├── internal/                   # 后端业务模块
├── pkg/                        # 后端公共包
├── themes/default/             # 默认主题模板
├── storage/                    # 本地媒体文件目录 (运行时生成)
├── content-files/              # Markdown 内容文件目录 (运行时生成)
├── frontend/                   # Next.js 前端
│   ├── src/
│   ├── package.json
│   └── next.config.ts
└── docs/                       # 文档
```

---

## 3. 本地开发部署（POC）

### 3.1 准备 MySQL

```bash
# macOS (Homebrew)
brew install mysql
brew services start mysql

# Ubuntu/Debian
sudo apt install mysql-server
sudo systemctl start mysql

# 创建数据库
mysql -u root -p -e "
  CREATE DATABASE cms CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
  CREATE USER 'cms'@'localhost' IDENTIFIED BY 'cms_password';
  GRANT ALL PRIVILEGES ON cms.* TO 'cms'@'localhost';
  FLUSH PRIVILEGES;
"
```

### 3.2 执行数据库迁移

```bash
cd /Users/chenliliang/Documents/lookingglass-agent-ws/cms

# 按顺序执行迁移
mysql -u cms -p'cms_password' cms < migrations/001_init_schema.sql
mysql -u cms -p'cms_password' cms < migrations/002_add_tier_fields.sql
mysql -u cms -p'cms_password' cms < migrations/003_creator_system.sql
```

### 3.3 配置后端

编辑 `config/config.yaml`，将环境变量占位符替换为实际值（开发环境可直接硬编码）：

```yaml
server:
  port: 8080
  mode: debug

database:
  # 格式: 用户名:密码@tcp(主机:端口)/数据库名?参数
  dsn: "cms:cms_password@tcp(127.0.0.1:3306)/cms?charset=utf8mb4&parseTime=True&loc=Local"
  max_open_conns: 50
  max_idle_conns: 10
  conn_max_lifetime: 300s

jwt:
  # 开发环境可用固定字符串，生产环境务必使用强随机值
  secret: "dev-jwt-secret-change-in-production"
  access_token_ttl: 15m
  refresh_token_ttl: 168h

storage:
  driver: local            # POC 阶段用本地存储，无需 S3
  local:
    base_path: ./storage

content_file:
  base_path: ./content-files

media:
  max_image_size: 10485760    # 10MB
  max_video_size: 524288000   # 500MB
  allowed_image_types:
    - image/jpeg
    - image/png
    - image/gif
    - image/webp

security:
  bcrypt_cost: 12
  login_max_failures: 5
  account_lock_minutes: 15

comment:
  allow_guest: false
  moderation_required: true

cache:
  driver: memory             # POC 阶段用内存缓存，无需 Redis

template:
  engine: go                 # go | handlebars
  theme: default
  themes_dir: ./themes
  output_dir: ./public
  base_url: "http://localhost:3000"
  per_page: 20
```

或者使用环境变量（推荐用于生产）：

```bash
export DB_DSN="cms:cms_password@tcp(127.0.0.1:3306)/cms?charset=utf8mb4&parseTime=True&loc=Local"
export JWT_SECRET="$(openssl rand -hex 32)"
export INTERNAL_KEY="$(openssl rand -hex 16)"
```

### 3.4 启动后端

```bash
cd /Users/chenliliang/Documents/lookingglass-agent-ws/cms

# 创建运行时目录
mkdir -p storage content-files

# 编译并运行
go run cmd/server/main.go
```

启动成功后输出：
```
CMS server starting on :8080
```

验证：
```bash
curl http://localhost:8080/health
# 应返回: {"status":"ok"}
```

### 3.5 启动前端

```bash
cd /Users/chenliliang/Documents/lookingglass-agent-ws/cms/frontend

# 安装依赖（首次）
npm install

# 启动开发服务器
npm run dev
```

启动成功后输出：
```
▲ Next.js 16.x.x
- Local: http://localhost:3000
```

前端通过 `next.config.ts` 中的 `rewrites` 将 `/api/*` 请求代理到后端 `localhost:8080`。

### 3.6 验证完整流程

```bash
# 1. 注册用户
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","email":"admin@example.com","password":"Admin1234"}'

# 2. 登录
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"admin@example.com","password":"Admin1234"}'

# 3. 将用户提升为 super_admin（需直接操作数据库）
mysql -u cms -p'cms_password' cms -e "
  INSERT INTO user_roles (user_id, role_id)
  SELECT 1, id FROM roles WHERE name = 'super_admin';
  INSERT INTO user_roles (user_id, role_id)
  SELECT 1, id FROM roles WHERE name = 'admin';
  INSERT INTO user_roles (user_id, role_id)
  SELECT 1, id FROM roles WHERE name = 'creator';
  UPDATE users SET is_creator = TRUE WHERE id = 1;
"

# 4. 打开浏览器访问
# 前台: http://localhost:3000
# 管理后台: http://localhost:3000/admin
# 创作者中心: http://localhost:3000/creator
```

### 3.7 一键启动脚本

创建 `scripts/dev.sh`：

```bash
#!/bin/bash
set -e

PROJECT_DIR="$(cd "$(dirname "$0")/.." && pwd)"

# 配置
export DB_DSN="cms:cms_password@tcp(127.0.0.1:3306)/cms?charset=utf8mb4&parseTime=True&loc=Local"
export JWT_SECRET="dev-jwt-secret-change-in-production"
export INTERNAL_KEY="dev-internal-key"

# 创建目录
mkdir -p "$PROJECT_DIR/storage" "$PROJECT_DIR/content-files"

echo "=== 启动后端 ==="
cd "$PROJECT_DIR"
go run cmd/server/main.go &
BACKEND_PID=$!

echo "=== 启动前端 ==="
cd "$PROJECT_DIR/frontend"
npm run dev &
FRONTEND_PID=$!

# 捕获退出信号
trap "kill $BACKEND_PID $FRONTEND_PID 2>/dev/null; exit" SIGINT SIGTERM

echo ""
echo "=========================================="
echo "  后端: http://localhost:8080"
echo "  前端: http://localhost:3000"
echo "  管理: http://localhost:3000/admin"
echo "  创作: http://localhost:3000/creator"
echo "  按 Ctrl+C 停止所有服务"
echo "=========================================="

wait
```

```bash
chmod +x scripts/dev.sh
./scripts/dev.sh
```

---

## 4. 生产环境部署

### 4.1 编译构建

```bash
# 后端
cd /path/to/cms
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/cms-server ./cmd/server

# 前端
cd frontend
npm run build
```

### 4.2 Docker 部署

#### Dockerfile (后端)

```dockerfile
# ---- 构建阶段 ----
FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /cms-server ./cmd/server

# ---- 运行阶段 ----
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Shanghai

WORKDIR /app
COPY --from=builder /cms-server .
COPY config/ ./config/
COPY themes/ ./themes/
COPY migrations/ ./migrations/

RUN mkdir -p storage content-files public

EXPOSE 8080
CMD ["./cms-server"]
```

#### Dockerfile (前端)

```dockerfile
FROM node:20-alpine AS builder
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM node:20-alpine
WORKDIR /app
COPY --from=builder /app/.next/standalone ./
COPY --from=builder /app/.next/static ./.next/static
COPY --from=builder /app/public ./public

EXPOSE 3000
ENV PORT=3000
CMD ["node", "server.js"]
```

#### docker-compose.yml

```yaml
services:
  mysql:
    image: mysql:8.0
    environment:
      MYSQL_ROOT_PASSWORD: rootpassword
      MYSQL_DATABASE: cms
      MYSQL_USER: cms
      MYSQL_PASSWORD: cms_password
    ports:
      - "3306:3306"
    volumes:
      - mysql_data:/var/lib/mysql
      - ./migrations:/docker-entrypoint-initdb.d
    healthcheck:
      test: ["CMD", "mysqladmin", "ping", "-h", "localhost"]
      interval: 10s
      retries: 5

  backend:
    build:
      context: .
      dockerfile: Dockerfile
    ports:
      - "8080:8080"
    environment:
      DB_DSN: "cms:cms_password@tcp(mysql:3306)/cms?charset=utf8mb4&parseTime=True&loc=Local"
      JWT_SECRET: "${JWT_SECRET}"
      INTERNAL_KEY: "${INTERNAL_KEY}"
      PAYMENT_WEBHOOK_SECRET: "${PAYMENT_WEBHOOK_SECRET}"
    volumes:
      - storage_data:/app/storage
      - content_data:/app/content-files
    depends_on:
      mysql:
        condition: service_healthy

  frontend:
    build:
      context: ./frontend
      dockerfile: Dockerfile
    ports:
      - "3000:3000"
    environment:
      NEXT_PUBLIC_API_URL: http://backend:8080
    depends_on:
      - backend

  caddy:
    image: caddy:2-alpine
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - ./Caddyfile:/etc/caddy/Caddyfile
      - caddy_data:/data
      - caddy_config:/config
    depends_on:
      - frontend
      - backend

volumes:
  mysql_data:
  storage_data:
  content_data:
  caddy_data:
  caddy_config:
```

#### Caddyfile

```
your-domain.com {
    # 前端
    handle {
        reverse_proxy frontend:3000
    }

    # API 代理
    handle /api/* {
        reverse_proxy backend:8080
    }

    # 媒体文件（可选：直接从存储卷提供静态文件）
    handle /storage/* {
        root * /srv
        file_server
    }
}
```

### 4.3 生产环境变量

```bash
# 必须设置
export DB_DSN="cms:StrongPassword@tcp(mysql-host:3306)/cms?charset=utf8mb4&parseTime=True&loc=Local"
export JWT_SECRET="$(openssl rand -hex 32)"         # 64 字符随机字符串
export INTERNAL_KEY="$(openssl rand -hex 16)"        # SSG 构建触发密钥

# 可选
export PAYMENT_WEBHOOK_SECRET="whsec_xxxx"           # Stripe Webhook 签名密钥
export S3_BUCKET="cms-media"                          # 启用 S3 时设置
export S3_REGION="us-east-1"
export S3_ENDPOINT="https://s3.amazonaws.com"
export REDIS_ADDR="redis-host:6379"                   # 启用 Redis 时设置
```

### 4.4 生产 config.yaml

```yaml
server:
  port: 8080
  mode: release

database:
  dsn: "${DB_DSN}"
  max_open_conns: 100
  max_idle_conns: 20
  conn_max_lifetime: 300s

jwt:
  secret: "${JWT_SECRET}"
  access_token_ttl: 15m
  refresh_token_ttl: 168h

storage:
  driver: local              # 改为 s3 启用 S3 存储
  local:
    base_path: /app/storage

content_file:
  base_path: /app/content-files

media:
  max_image_size: 10485760
  max_video_size: 524288000
  allowed_image_types:
    - image/jpeg
    - image/png
    - image/gif
    - image/webp

security:
  bcrypt_cost: 12
  login_max_failures: 5
  account_lock_minutes: 15

comment:
  allow_guest: false
  moderation_required: true

cache:
  driver: memory             # 改为 redis 启用 Redis 缓存
  redis:
    addr: "${REDIS_ADDR}"
    ttl_content: 300s
    ttl_static: 86400s

template:
  engine: go
  theme: default
  themes_dir: /app/themes
  output_dir: /app/public
  base_url: "https://your-domain.com"
  per_page: 20
```

---

## 5. 配置参考

### 5.1 完整环境变量表

| 变量 | 必须 | 默认值 | 说明 |
|------|------|--------|------|
| `DB_DSN` | ✅ | — | MySQL 连接 DSN |
| `JWT_SECRET` | ✅ | — | JWT 签名密钥，至少 32 字符 |
| `INTERNAL_KEY` | 否 | `""` | SSG 构建 / 缓存清除内部接口鉴权 |
| `PAYMENT_WEBHOOK_SECRET` | 否 | `""` | 支付 Webhook 签名验证 |
| `CMS_CONFIG` | 否 | `config/config.yaml` | 配置文件路径 |
| `S3_BUCKET` | 否 | — | S3 桶名 (storage.driver=s3 时需要) |
| `S3_REGION` | 否 | — | S3 区域 |
| `S3_ENDPOINT` | 否 | — | S3 端点 (MinIO 等) |
| `REDIS_ADDR` | 否 | — | Redis 地址 (cache.driver=redis 时需要) |

### 5.2 DSN 格式详解

```
用户名:密码@tcp(主机:端口)/数据库?charset=utf8mb4&parseTime=True&loc=Local
```

| 参数 | 必须 | 说明 |
|------|------|------|
| `charset=utf8mb4` | ✅ | 支持 emoji 和 CJK 扩展字符 |
| `parseTime=True` | ✅ | GORM 自动解析 MySQL TIMESTAMP/DATETIME |
| `loc=Local` | 推荐 | 使用服务器本地时区 |
| `timeout=10s` | 可选 | 连接超时 |
| `readTimeout=30s` | 可选 | 读取超时 |
| `writeTimeout=30s` | 可选 | 写入超时 |

### 5.3 端口说明

| 端口 | 服务 | 说明 |
|------|------|------|
| 8080 | Go API Server | 后端 API |
| 3000 | Next.js | 前端开发/生产 |
| 3306 | MySQL | 数据库 |
| 80/443 | Caddy | 反向代理 (生产) |

### 5.4 本地存储目录

| 目录 | 用途 | 配置项 |
|------|------|--------|
| `./storage/` | 媒体文件 (图片/视频) | `storage.local.base_path` |
| `./content-files/` | Markdown 正文文件 | `content_file.base_path` |
| `./themes/` | 主题模板 | `template.themes_dir` |
| `./public/` | SSG 输出 | `template.output_dir` |

---

## 6. 常见问题

### Q: S3 是必须的吗？
**不是。** POC 阶段 `storage.driver: local` 即可，所有媒体文件存在本地 `./storage/` 目录。生产环境如需分布式存储或 CDN，再切换为 `s3`。

### Q: Redis 是必须的吗？
**不是。** `cache.driver: memory` 使用进程内存缓存，适合单实例部署。多实例部署时需要 Redis 保证缓存一致性。

### Q: 如何创建第一个管理员？
注册后手动在数据库中分配角色：
```sql
-- 假设注册的用户 ID 为 1
INSERT INTO user_roles (user_id, role_id)
SELECT 1, id FROM roles WHERE name IN ('super_admin', 'admin', 'creator');
UPDATE users SET is_creator = TRUE WHERE id = 1;
```

### Q: 前端如何连接后端 API？
`frontend/next.config.ts` 中配置了 `rewrites`，将 `/api/*` 请求代理到 `http://localhost:8080`。生产环境通过 Caddy 统一代理，不需要修改此配置。

### Q: 如何切换主题？
```bash
# API 方式
curl -X PUT http://localhost:8080/api/v1/admin/themes/active \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"theme":"default"}'
```
或在管理后台 `/admin/themes` 页面操作。

### Q: 如何触发静态构建？
```bash
# 全量构建
curl -X POST http://localhost:8080/api/v1/internal/build \
  -H "X-Internal-Key: $INTERNAL_KEY" \
  -H "Content-Type: application/json" \
  -d '{"full_rebuild": true}'
```
或在管理后台 `/admin/build` 页面操作。

### Q: 密码格式要求？
后端使用 `validator` 验证，密码至少 8 个字符。建议包含大小写字母和数字。

### Q: CORS 配置在哪里？
`pkg/middleware/cors.go` 中配置。开发模式下允许所有来源，生产环境需要修改为你的域名。
