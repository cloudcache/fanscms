# LookingGlass CMS

面向创作者的**多租户内容平台**：一人一站、独立域名、内容发布、会员订阅、单篇购买、灵钱包与提现，并自带与 Hugo 兼容的静态站点生成器。

- 后端：Go 1.26 · Gin · GORM · MySQL 8 · RabbitMQ（可选）
- 前端：Next.js（App Router）· TypeScript · Tailwind CSS
- 站点构建：Go SSG（Hugo 兼容模板/短代码），可选独立 Builder 进程
- 边缘路由：Caddy + 独立 Router（多租户域名 / on-demand TLS）
- 缓存 / 会话：内存或 Redis（多实例推荐 Redis）

> 数据库基线：`migrations/init.sql` 是**唯一权威的首次安装基线**；`migrations/0NN_*.sql` 是增量迁移，由服务启动时的迁移执行器按序应用。历史的 `cms.sql`、`migrations/full_dump.sql` 已删除，避免 schema 漂移。

## 核心能力

- **多租户站点**：子域名 / 自定义域名、主题模板、菜单、分类与标签、站点配置。
- **内容体系**：Markdown 编辑、版本与回滚、定时发布、导入 Hugo 内容、媒体库、评论与反应。
- **变现**：创作者套餐、访客订阅、单篇购买、灵（Ling）钱包、充值、收益分成、提现与打款凭证、退款/退单。
- **会员运营**：邮箱验证、魔法链接登录、会员标签/分群、Newsletter、会员 Webhook、生命周期通知。
- **访问控制**：统一的 `pkg/entitlement` 判定，REST / Markdown / SSG / Router 共用同一套页面与内容块门控。
- **构建**：RabbitMQ 队列 + 构建代次（generation）防陈旧消息覆盖、失败内容隔离、工作区修订。
- **可运维**：迁移执行器（`schema_migrations`）、调度器、管理员审计、优雅停机、限流、CORS 白名单。

## 架构

```
                    ┌──────────────┐
   Browser ────────▶│    Caddy     │──▶ Router ──▶ 静态站点 / 反向代理
                    └──────────────┘                 │
                                                     ▼
   ┌────────────┐   RabbitMQ   ┌────────────┐   ┌──────────────┐
   │  cms-server│◀────────────▶│  builder   │──▶│ public/ 输出 │
   │  (API/SSG) │              │ (可选)     │   └──────────────┘
   └─────┬──────┘              └─────┬──────┘
         │                           │
         ▼                           ▼
      MySQL 8                   workspace / content-files
```

- `cmd/server`：API、认证、业务、内置 SSG、迁移、调度器。
- `cmd/builder`：独立构建进程（消费 MQ 构建任务）。
- `cmd/router`：按租户/域名解析并返回静态站点或代理到前端。
- 运维/修复工具位于 `tools/`：`tools/import-taxonomy-backfill`、`tools/residual-contents`、`tools/workspace-backfill`。它们用于历史数据回填/诊断，**全新安装不需要**。

## 目录结构

```
cmd/                 # 核心可执行入口（server / builder / router）
tools/               # 维护/回填 CLI（全新安装不需要）
config/              # 配置模板（*.example.yaml）与本地配置
internal/            # 业务模块（auth、content、tenant、wallet、subscription…）
pkg/                 # 公共包（entitlement、contentpolicy、middleware、mq、mailer…）
migrations/          # init.sql 基线 + 编号增量迁移
frontend/            # Next.js 前端
themes/              # 主题模板
docs/                # 设计、部署、评审文档（见 docs/README.md）
scripts/             # 构建、初始化、测试脚本
```

## 快速开始（本地开发）

### 1. 启动依赖

```bash
docker compose up -d mysql rabbitmq
```

仅本机试用可只启动 MySQL；RabbitMQ 未启用时构建回退为进程内构建。

### 2. 准备配置

```bash
cp config/config.example.yaml config/config.yaml
# 可选：运行独立 builder / router 时再复制
cp config/builder.example.yaml config/builder.yaml
cp config/router.example.yaml config/router.yaml
```

> `config/config.yaml`、`config/builder.yaml`、`config/router.yaml` 为本地配置，已被 `.gitignore` 忽略；仓库只保留 `*.example.yaml` 模板。若历史提交中曾包含真实凭据，请**轮换**对应密钥。

至少修改：

- `database.dsn`（默认 `cms:cms_password@tcp(127.0.0.1:3306)/cms?...`）
- `jwt.secret`（生产环境务必使用随机值：`openssl rand -hex 32`）
- `rabbitmq.url`（如启用异步构建）
- `cache.driver: redis` + `cache.redis.addr`（多实例部署）

> `config/config.yaml`、`config/router.yaml`、`config/builder.yaml` 可能包含密钥，已被 `.gitignore` 忽略；请勿提交真实凭据。

### 3. 初始化数据库

首次安装推荐使用安装向导：启动服务后访问 `http://localhost:8080/install`，它会执行 `migrations/init.sql` 并在 `schema_migrations` 中登记基线。

也可以手动初始化：

```bash
mysql -u root -p -e "CREATE DATABASE IF NOT EXISTS cms CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"
mysql -u cms -p'cms_password' cms < migrations/init.sql
```

之后服务启动会自动应用尚未执行的增量迁移。

### 4. 启动服务

```bash
# 后端 API + 内置 SSG
go run ./cmd/server

# 前端（开发）
cd frontend && npm install && npm run dev

# 独立构建器 / 路由器（可选）
go run ./cmd/builder
go run ./cmd/router
```

或使用脚本：

```bash
./scripts/dev.sh          # 同时启动后端与前端
./scripts/build-all.sh    # 构建 server / builder / router 二进制
```

默认地址：

- 后端 API：`http://localhost:8080`
- 前端：`http://localhost:3000`
- 管理后台：`http://localhost:3000/admin`
- 创作中心：`http://localhost:3000/creator`
- 健康检查：`http://localhost:8080/health`

## 构建与测试

```bash
# 后端
go build ./...
go test ./...

# 前端
cd frontend
npm run build
npx tsc --noEmit
```

> 已知：`internal/render` 有一组模板兼容测试在本次改动前即失败（`.Paginate` / `.Site.GetPage` 参数调用），与业务改动无关，详见 `docs/reviews/`。

## 数据库与迁移

- 首次安装：`migrations/init.sql`（完整基线）。
- 增量升级：`migrations/0NN_*.sql`，由 `internal/migrate` 在启动时按序应用并写入 `schema_migrations`。
- 旧的安装库首次运行会做一次 baseline（`baselineThrough = 37`），之后仅执行新迁移。
- 新增功能时请同时更新 `migrations/init.sql` 与对应增量迁移，保证**全新安装**与**升级安装**一致。

## 文档

- 文档索引与状态：`docs/README.md`
- API：`docs/api.md`
- 部署：`docs/deployment.md`、`docs/deployment-docker-server-builder.md`、`docs/deployment-v2-router.md`
- 架构与设计：`docs/multi-tenant-platform-architecture.md`、`docs/content-architecture-hugo-native.md`、`docs/cms-router-design-v1.md`
- 评审与修复记录：`docs/reviews/README.md`
- 变更记录：`CHANGELOG.md`

## 安全提示

- 不要提交真实数据库密码、JWT secret、AMQP 凭据或支付密钥；仓库只保留 `config/*.example.yaml`。
- 生产环境请使用独立的密钥管理/环境变量注入；若历史环境使用过开发默认口令 `cms_password`，请轮换数据库与 AMQP 密码。
- 管理员变更操作会写入 `audit_logs`；创作者写操作要求邮箱已验证。
