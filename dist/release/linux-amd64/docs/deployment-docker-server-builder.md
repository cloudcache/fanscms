# LookingGlass CMS Docker 分离部署指南（Server + Builder）

本文档提供一套可直接执行的分离部署方案：
- `cms-server` 负责 API / 鉴权 / 管理后台接口
- `cms-builder` 负责消费 RabbitMQ 构建任务并产出静态站点
- MySQL 与 RabbitMQ 独立运行

适用时间：2026-04-08（与当前代码结构一致）

---

## 1. 部署拓扑

```text
frontend(3000)  --->  cms-server(8080)  --->  MySQL(3306)
                                |
                                +----> RabbitMQ(5672,15672)
                                           |
                                           v
                                     cms-builder
                                           |
                                           v
                                   /app/public/@{tenant}
```

说明：
- `server` 只负责入队构建任务，不执行实际构建。
- 必须运行 `builder`，否则构建任务会停留在 `queued`。
- `/u/{username}` 是应用页，不是 SSG 主题页；主题效果看静态站点出口。

---

## 2. 目录准备

在项目根目录执行：

```bash
mkdir -p storage content-files public repos
mkdir -p .docker/mysql-data .docker/rabbitmq-data
```

### 2.1 Go 编译脚本（server + builder）

仓库已提供编译脚本：

```bash
# 编译 server
./scripts/build-server.sh

# 编译 builder
./scripts/build-builder.sh

# 一次编译两个二进制
./scripts/build-all.sh
```

默认输出目录：`./bin`
- `./bin/cms-server`
- `./bin/cms-builder`

可选参数（交叉编译）：

```bash
GOOS=linux GOARCH=amd64 OUTPUT_DIR=./bin-linux ./scripts/build-all.sh
```

---

## 3. 环境变量（数据库 / RabbitMQ / 安全）

新建 `.env.docker`：

```bash
# ===== MySQL =====
MYSQL_DATABASE=cms
MYSQL_USER=cms
MYSQL_PASSWORD=cms_password
MYSQL_ROOT_PASSWORD=root_password

# ===== RabbitMQ =====
RABBITMQ_USER=cms
RABBITMQ_PASS=cms_password
RABBITMQ_URL=amqp://cms:cms_password@rabbitmq:5672/

# ===== CMS =====
DB_DSN=cms:cms_password@tcp(mysql:3306)/cms?charset=utf8mb4&parseTime=True&loc=Local
JWT_SECRET=replace_with_64_hex_or_long_random_string
INTERNAL_KEY=replace_with_random_internal_key
PAYMENT_WEBHOOK_SECRET=replace_if_you_use_payment_webhook
```

---

## 4. 容器配置文件

### 4.1 `config/config.docker.yaml`（server 用）

```yaml
server:
  port: 8080
  mode: release
  platform_domain: "localhost"

database:
  dsn: "${DB_DSN}"
  max_open_conns: 50
  max_idle_conns: 10
  conn_max_lifetime: 300s

jwt:
  secret: "${JWT_SECRET}"
  access_token_ttl: 15m
  refresh_token_ttl: 168h

storage:
  driver: local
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
  driver: memory

template:
  engine: go
  theme: default
  themes_dir: /app/themes
  output_dir: /app/public
  base_url: "http://localhost:8080"
  per_page: 20

rabbitmq:
  url: "${RABBITMQ_URL}"
  enabled: true

git:
  repo_base_path: /app/repos

caddy:
  enabled: false
  admin_api: "http://caddy:2019"
  backend_addr: "cms-server:8080"
  frontend_addr: "frontend:3000"
```

### 4.2 `config/builder.docker.yaml`（builder 用）

```yaml
database:
  dsn: "${DB_DSN}"
  max_open_conns: 20
  max_idle_conns: 5

rabbitmq:
  url: "${RABBITMQ_URL}"

git:
  repo_base_path: /app/repos

build:
  output_path: /app/public
  tmp_path: /app/tmp
  worker_count: 4
  timeout: 5m

template:
  themes_dir: /app/themes
```

---

## 5. 启动参数（单独 docker run）

先创建网络：

```bash
docker network create cms-net || true
```

### 5.1 MySQL

```bash
docker run -d --name cms-mysql --network cms-net \
  -p 3306:3306 \
  --env-file .env.docker \
  -e MYSQL_DATABASE=${MYSQL_DATABASE:-cms} \
  -e MYSQL_USER=${MYSQL_USER:-cms} \
  -e MYSQL_PASSWORD=${MYSQL_PASSWORD:-cms_password} \
  -e MYSQL_ROOT_PASSWORD=${MYSQL_ROOT_PASSWORD:-root_password} \
  -v "$PWD/.docker/mysql-data:/var/lib/mysql" \
  mysql:8.0
```

### 5.2 RabbitMQ

```bash
docker run -d --name cms-rabbitmq --network cms-net \
  -p 5672:5672 -p 15672:15672 \
  --env-file .env.docker \
  -e RABBITMQ_DEFAULT_USER=${RABBITMQ_USER:-cms} \
  -e RABBITMQ_DEFAULT_PASS=${RABBITMQ_PASS:-cms_password} \
  -v "$PWD/.docker/rabbitmq-data:/var/lib/rabbitmq" \
  rabbitmq:3-management
```

### 5.3 执行迁移（001~012）

```bash
docker run --rm --network cms-net \
  --env-file .env.docker \
  -v "$PWD/migrations:/migrations:ro" \
  mysql:8.0 sh -lc '
    set -e
    for f in /migrations/*.sql; do
      echo "==> $f"
      mysql -hcms-mysql -u"$MYSQL_USER" -p"$MYSQL_PASSWORD" "$MYSQL_DATABASE" < "$f"
    done
  '
```

### 5.4 cms-server

> 你可以使用 CI 产出的镜像；示例里用 `your-registry/cms-server:latest`。

```bash
docker run -d --name cms-server --network cms-net \
  -p 8080:8080 \
  --env-file .env.docker \
  -e CMS_CONFIG=/app/config/config.docker.yaml \
  -e PAYMENT_WEBHOOK_SECRET=${PAYMENT_WEBHOOK_SECRET} \
  -e INTERNAL_KEY=${INTERNAL_KEY} \
  -v "$PWD/config/config.docker.yaml:/app/config/config.docker.yaml:ro" \
  -v "$PWD/themes:/app/themes:ro" \
  -v "$PWD/storage:/app/storage" \
  -v "$PWD/content-files:/app/content-files" \
  -v "$PWD/public:/app/public" \
  -v "$PWD/repos:/app/repos" \
  your-registry/cms-server:latest
```

### 5.5 cms-builder（必须）

```bash
docker run -d --name cms-builder --network cms-net \
  --env-file .env.docker \
  -e CMS_BUILDER_CONFIG=/app/config/builder.docker.yaml \
  -v "$PWD/config/builder.docker.yaml:/app/config/builder.docker.yaml:ro" \
  -v "$PWD/themes:/app/themes:ro" \
  -v "$PWD/public:/app/public" \
  -v "$PWD/repos:/app/repos" \
  your-registry/cms-builder:latest
```

---

## 6. 建议的 docker compose（可选）

如果你更倾向一键启动，建议拆成 `infra` 和 `app` 两组 service，核心是：
- `cms-server` 挂载 `config.docker.yaml`
- `cms-builder` 挂载 `builder.docker.yaml`
- 两者共享 `public/repos/themes` 卷

你可以基于现有根目录 `docker-compose.yml` 追加 `cms-server` 与 `cms-builder` 服务。

---

## 7. 启动后验收

### 7.1 健康检查

```bash
curl -sS http://localhost:8080/health
```

预期包含：

```json
{"status":"ok"}
```

### 7.2 构建链路检查

1. 在后台触发一次构建（或更新站点主题/导航）。
2. 查看队列与任务状态：

```bash
docker logs -f cms-builder
```

3. 查看 DB 中构建记录：

```bash
docker exec -it cms-mysql mysql -u"$MYSQL_USER" -p"$MYSQL_PASSWORD" "$MYSQL_DATABASE" \
  -e "SELECT id,tenant_id,status,reason,created_at,started_at,finished_at FROM build_jobs ORDER BY id DESC LIMIT 20;"
```

---

## 8. 常见问题

### 8.1 管理后台提示“接口不存在”

典型原因：
- 前端已更新，但 `cms-server` 还是旧容器/旧进程。

处理：
- 重启 `cms-server` 到最新镜像。
- 确认路由已包含 `/api/v1/admin/builds`。

### 8.2 构建一直 `queued`

典型原因：
- `cms-builder` 未启动，或连不上 RabbitMQ。

处理：
- `docker logs cms-builder` 看连接错误。
- 校验 `RABBITMQ_URL` 指向 `amqp://<user>:<pass>@cms-rabbitmq:5672/`。

### 8.3 看不到主题效果

说明：
- `/u/{username}` 是应用页，不是 SSG 主题页。
- 主题效果看静态构建出口（子站点域名或静态站点挂载路径）。

### 8.4 清理缓存无效果

当前实现会清理：
- git 远端缓存（`/tmp/cms-git-cache`）
- 构建残留目录（`*.staging`, `*.old`）

若你使用 CDN/反向代理缓存，需要在网关层额外做 purge。

---

## 9. 生产建议

- `JWT_SECRET`、`INTERNAL_KEY`、支付密钥必须走 Secret 管理，不要硬编码在仓库。
- MySQL 与 RabbitMQ 使用持久卷，并配置监控与备份。
- `cms-server` 与 `cms-builder` 分离扩缩容：API 高并发扩 `server`，构建堆积扩 `builder`。
- 对外必须加 TLS 反向代理（Caddy/Nginx/Ingress）。
