# Build System 数据库设计 + 集成计划

> 版本: v1.0
> 更新日期: 2026-04-01

---

## 1. 数据库变更

### 1.1 Migration 006: build_system.sql

```sql
-- =========================================================
-- Migration 006: Build System — 构建任务 + 通知
-- =========================================================

SET NAMES utf8mb4;

-- -----------------------------------------------------------
-- 1. build_jobs — 构建任务记录
-- 说明: 这是持久化记录表，不是队列。队列由 RabbitMQ 负责。
-- -----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `build_jobs` (
    `id`              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`       BIGINT UNSIGNED NOT NULL,
    `status`          ENUM('queued','running','success','failed','cancelled','mq_failed')
                        NOT NULL DEFAULT 'queued',
    `priority`        TINYINT UNSIGNED NOT NULL DEFAULT 5
                        COMMENT '1=最高(rollback), 3=发布, 5=模板/主题, 8=全量重建',
    `reason`          VARCHAR(64)  NOT NULL
                        COMMENT 'publish|template_edit|theme_change|full_rebuild|rollback|git_push|manual_sync|scheduled_sync',
    `git_mode`        ENUM('local','remote') NOT NULL DEFAULT 'local',

    -- git 信息
    `commit_hash`     VARCHAR(40)  NULL COMMENT '要构建的 commit (local 模式)',
    `git_repo_url`    VARCHAR(512) NULL COMMENT 'clone 地址 (remote 模式)',
    `git_branch`      VARCHAR(128) NULL COMMENT '分支名 (remote 模式)',

    -- 构建参数
    `content_ids`     JSON         NULL COMMENT 'null=全量重建, [id,...]=增量',
    `full_rebuild`    TINYINT(1)   NOT NULL DEFAULT 0,

    -- Worker 信息
    `worker_id`       VARCHAR(128) NULL COMMENT 'hostname:pid',
    `started_at`      DATETIME(3)  NULL,
    `finished_at`     DATETIME(3)  NULL,
    `duration_ms`     INT UNSIGNED NULL,

    -- 构建结果
    `pages_built`     INT UNSIGNED DEFAULT 0,
    `output_commit`   VARCHAR(40)  NULL COMMENT '构建使用的实际 commit',
    `error_log`       TEXT         NULL COMMENT '错误详情，含堆栈',
    `error_file`      VARCHAR(255) NULL COMMENT '出错的文件路径',
    `error_line`      INT UNSIGNED NULL COMMENT '出错的行号',

    -- 重试
    `retry_count`     TINYINT UNSIGNED NOT NULL DEFAULT 0,
    `max_retry`       TINYINT UNSIGNED NOT NULL DEFAULT 3,

    `created_at`      DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at`      DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (`id`),
    INDEX `idx_bj_tenant_status` (`tenant_id`, `status`, `created_at` DESC),
    INDEX `idx_bj_tenant_success` (`tenant_id`, `status`, `finished_at` DESC),
    INDEX `idx_bj_status_created` (`status`, `created_at` ASC),
    INDEX `idx_bj_mq_failed` (`status`, `created_at` ASC),
    CONSTRAINT `fk_bj_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


-- -----------------------------------------------------------
-- 2. build_notifications — 构建通知
-- -----------------------------------------------------------
CREATE TABLE IF NOT EXISTS `build_notifications` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `tenant_id`   BIGINT UNSIGNED NOT NULL,
    `build_id`    BIGINT UNSIGNED NOT NULL,
    `type`        ENUM('success','failure','rollback','warning') NOT NULL,
    `title`       VARCHAR(255) NOT NULL,
    `detail`      TEXT         NULL COMMENT '含文件名、行号、错误描述',
    `is_read`     TINYINT(1)   NOT NULL DEFAULT 0,
    `created_at`  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    PRIMARY KEY (`id`),
    INDEX `idx_bn_tenant_unread` (`tenant_id`, `is_read`, `created_at` DESC),
    CONSTRAINT `fk_bn_build` FOREIGN KEY (`build_id`) REFERENCES `build_jobs` (`id`),
    CONSTRAINT `fk_bn_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


-- -----------------------------------------------------------
-- 3. content_versions 增加 commit_hash 字段
-- -----------------------------------------------------------
ALTER TABLE `content_versions`
    ADD COLUMN `commit_hash` VARCHAR(40) NULL AFTER `content_hash`
    COMMENT 'git commit hash，用于版本回退';
```

### 1.2 ER 关系

```
tenants (1) ──── (N) build_jobs
    │                    │
    │                    │ (1) ──── (N) build_notifications
    │
    └── (1) ──── (N) contents ──── (N) content_versions
                                           + commit_hash
```

### 1.3 索引说明

| 表 | 索引 | 用途 |
|----|------|------|
| build_jobs | `idx_bj_tenant_status` | 创作者查看自己的构建历史 (按状态过滤) |
| build_jobs | `idx_bj_tenant_success` | 查找最近成功构建 (用于回退参考) |
| build_jobs | `idx_bj_status_created` | 补偿任务扫描 queued/mq_failed |
| build_jobs | `idx_bj_mq_failed` | 专用: MQ 故障降级补偿扫描 |
| build_notifications | `idx_bn_tenant_unread` | 创作者未读通知列表 |

### 1.4 数据生命周期

| 数据 | 保留策略 | 说明 |
|------|----------|------|
| build_jobs (success/failed) | 90 天 | 定期清理，只保留近 90 天 |
| build_jobs (最近 success) | 永久 | 每个 tenant 至少保留最近 1 条 success，用于回退参考 |
| build_notifications | 30 天 | 已读通知 30 天后清理 |
| build_notifications (未读) | 永久 | 直到用户阅读 |

---

## 2. GORM Model 定义

```go
// internal/build/model.go

type BuildJob struct {
    ID           uint64          `gorm:"primaryKey;autoIncrement" json:"id"`
    TenantID     uint64          `gorm:"not null;index:idx_bj_tenant_status" json:"tenant_id"`
    Status       string          `gorm:"type:enum('queued','running','success','failed','cancelled','mq_failed');default:'queued'" json:"status"`
    Priority     uint8           `gorm:"not null;default:5" json:"priority"`
    Reason       string          `gorm:"type:varchar(64);not null" json:"reason"`
    GitMode      string          `gorm:"type:enum('local','remote');default:'local'" json:"git_mode"`

    CommitHash   *string         `gorm:"type:varchar(40)" json:"commit_hash"`
    GitRepoURL   *string         `gorm:"type:varchar(512)" json:"git_repo_url,omitempty"`
    GitBranch    *string         `gorm:"type:varchar(128)" json:"git_branch,omitempty"`

    ContentIDs   JSON            `gorm:"type:json" json:"content_ids"`
    FullRebuild  bool            `gorm:"default:false" json:"full_rebuild"`

    WorkerID     *string         `gorm:"type:varchar(128)" json:"worker_id,omitempty"`
    StartedAt    *time.Time      `json:"started_at,omitempty"`
    FinishedAt   *time.Time      `json:"finished_at,omitempty"`
    DurationMs   *uint           `json:"duration_ms,omitempty"`

    PagesBuilt   uint            `gorm:"default:0" json:"pages_built"`
    OutputCommit *string         `gorm:"type:varchar(40)" json:"output_commit,omitempty"`
    ErrorLog     *string         `gorm:"type:text" json:"error_log,omitempty"`
    ErrorFile    *string         `gorm:"type:varchar(255)" json:"error_file,omitempty"`
    ErrorLine    *uint           `json:"error_line,omitempty"`

    RetryCount   uint8           `gorm:"default:0" json:"retry_count"`
    MaxRetry     uint8           `gorm:"default:3" json:"max_retry"`

    CreatedAt    time.Time       `json:"created_at"`
    UpdatedAt    time.Time       `json:"updated_at"`
}

type BuildNotification struct {
    ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
    TenantID  uint64    `gorm:"not null" json:"tenant_id"`
    BuildID   uint64    `gorm:"not null" json:"build_id"`
    Type      string    `gorm:"type:enum('success','failure','rollback','warning')" json:"type"`
    Title     string    `gorm:"type:varchar(255);not null" json:"title"`
    Detail    *string   `gorm:"type:text" json:"detail,omitempty"`
    IsRead    bool      `gorm:"default:false" json:"is_read"`
    CreatedAt time.Time `json:"created_at"`
}

func (BuildJob) TableName() string          { return "build_jobs" }
func (BuildNotification) TableName() string { return "build_notifications" }
```

---

## 3. 集成计划

### 3.1 总体路线

```
Phase A ──── Phase B ──── Phase C ──── Phase D
基础设施      Build Service  API 改造     前端
(1 周)       (1 周)        (1 周)       (1 周)
```

### 3.2 Phase A: 基础设施

| 步骤 | 任务 | 产出 | 依赖 |
|------|------|------|------|
| A1 | RabbitMQ docker-compose | `docker-compose.yml` 新增 rabbitmq 服务 | 无 |
| A2 | `pkg/mq/` AMQP 封装 | connection.go, publisher.go, consumer.go, messages.go | A1 |
| A3 | `pkg/gitrepo/` Git 操作封装 | provider.go, local.go, remote.go, factory.go | 无 |
| A4 | Migration 006 | build_jobs, build_notifications, content_versions.commit_hash | 无 |
| A5 | 迁移现有内容文件到 git repo | 脚本: 扫描 content-files/ → 为每个 tenant init repo + commit | A3, A4 |
| A6 | 迁移现有模板到 git repo | 脚本: 扫描 themes/ → 复制到 tenant repo | A3 |
| A7 | 单元测试 | gitrepo, mq 包测试 | A2, A3 |

**A5 迁移脚本逻辑**:
```
for each tenant:
  1. gitrepo.NewLocalProvider(repoBase, tenant.ID) → init repo
  2. 复制 themes/{tenant.ThemeName}/ → repo/templates/{theme}/
  3. 查询 contents WHERE tenant_id = tenant.ID
  4. for each content:
     - 读取 content-files/markdown/{uuid}/latest.md
     - repo.WriteFile("content/markdown/{uuid}/body.md", ...)
  5. git commit "initial migration"
```

### 3.3 Phase B: Build Service

| 步骤 | 任务 | 产出 | 依赖 |
|------|------|------|------|
| B1 | `internal/build/worker.go` | WorkerPool: goroutine 池 + 任务分发 | A2 |
| B2 | `internal/build/consumer.go` | AMQP consumer: 消费 3 个队列 + ack/nack | A2, B1 |
| B3 | `internal/build/executor.go` | 单次构建: git checkout → SSG → atomic swap | A3 |
| B4 | `internal/build/error_parser.go` | 错误解析: 模板/Markdown/Git 错误 → FriendlyError | 无 |
| B5 | `internal/build/notifier.go` | 写 build_notifications 表 | A4 |
| B6 | `cmd/builder/main.go` | 独立二进制入口: 加载配置 → 连接 DB + MQ → 启动 consumer | B1-B5 |
| B7 | 集成测试 | 端到端: 发布 → 消费 → 构建 → 验证输出 | B6 |

### 3.4 Phase C: API 改造

| 步骤 | 任务 | 产出 | 依赖 |
|------|------|------|------|
| C1 | API Server 初始化 MQ Publisher | main.go 新增 RabbitMQ 连接 + BuildPublisher | A2 |
| C2 | 模板保存 → git commit + publish msg | creator handler 修改 | A3, C1 |
| C3 | 内容保存 → git commit | content handler 修改 | A3 |
| C4 | 内容发布 → publish build msg | content handler 修改 (替换 TriggerTenantBuild) | C1 |
| C5 | 主题切换 → publish build msg | tenant handler 修改 | C1 |
| C6 | builds API | GET /creator/builds, GET /creator/builds/:id | A4 |
| C7 | notifications API | GET/PUT /creator/notifications | A4 |
| C8 | rollback API | POST /creator/builds/:id/rollback | A3, C1 |
| C9 | Git webhook | POST /webhooks/git | C1 |
| C10 | Git 绑定设置 API | GET/PUT /creator/settings/git, verify, sync | A3 |
| C11 | MQ 降级补偿 | cron: 扫描 mq_failed → 重发 | C1 |
| C12 | 移除旧 BuildScheduler | 删除 builder.go 中 globalScheduler 相关代码 | C1-C5 |

**C12 移除范围**:
```
internal/render/builder.go:
  - 删除: BuildScheduler struct
  - 删除: globalScheduler 全局变量
  - 删除: InitBuildScheduler(), Enqueue(), processJob()
  - 删除: TriggerTenantBuild() (已被 PublishBuildMessage 替代)

cmd/server/main.go:
  - 删除: render.InitBuildScheduler(db, ssgConfig) 调用

internal/content/handler.go:
  - 修改: render.TriggerTenantBuild() → mq.PublishBuild()

internal/creator/handler.go:
  - 修改: render.TriggerTenantBuild() → mq.PublishBuild()
```

### 3.5 Phase D: 前端

| 步骤 | 任务 | 产出 | 依赖 |
|------|------|------|------|
| D1 | 构建历史页面 | `/creator/builds` 页面 | C6 |
| D2 | 通知系统 | Header 铃铛 + 通知列表 | C7 |
| D3 | 模板编辑器构建状态 | 保存后显示 "构建中..." → 成功/失败 | C2 |
| D4 | Git 绑定设置页面 | `/creator/settings` 新增 Git 区域 | C10 |
| D5 | 内容版本 commit hash | 版本列表显示 commit hash + diff | C3 |

### 3.6 配置文件变更

**新增 `config/builder.yaml`**:
```yaml
database:
  host: 127.0.0.1
  port: 3306
  user: cms
  password: cms_password
  dbname: cms
  max_open_conns: 20
  max_idle_conns: 5

rabbitmq:
  url: amqp://cms:cms_password@127.0.0.1:5672/

git:
  repo_base_path: ./repos

build:
  output_path: ./public
  tmp_path: ./tmp
  worker_count: 4
  timeout: 5m
  poll_interval: 1s

template:
  themes_dir: ./themes
```

**修改 `config/config.yaml`** (API Server 新增):
```yaml
rabbitmq:
  url: amqp://cms:cms_password@127.0.0.1:5672/

git:
  repo_base_path: ./repos
```

### 3.7 Docker Compose 变更

```yaml
# docker-compose.yml 新增
services:
  rabbitmq:
    image: rabbitmq:3-management
    ports:
      - "5672:5672"
      - "15672:15672"
    environment:
      RABBITMQ_DEFAULT_USER: cms
      RABBITMQ_DEFAULT_PASS: cms_password
    volumes:
      - rabbitmq_data:/var/lib/rabbitmq
    healthcheck:
      test: rabbitmq-diagnostics -q ping
      interval: 10s
      timeout: 5s
      retries: 5

  builder:
    build:
      context: .
      dockerfile: Dockerfile.builder
    depends_on:
      rabbitmq:
        condition: service_healthy
      mysql:
        condition: service_healthy
    volumes:
      - ./repos:/app/repos
      - ./public:/app/public
      - ./themes:/app/themes
    environment:
      CMS_BUILDER_CONFIG: /app/config/builder.yaml

volumes:
  rabbitmq_data:
```

### 3.8 Makefile 变更

```makefile
# 新增 build targets
build-server:
	go build -o bin/server ./cmd/server

build-builder:
	go build -o bin/builder ./cmd/builder

build-all: build-server build-builder

# 运行
run-server:
	./bin/server

run-builder:
	./bin/builder

# 测试
test-build:
	go test ./pkg/gitrepo/... ./pkg/mq/... ./internal/build/... -v

# 迁移
migrate-git:
	go run ./cmd/migrate-git/main.go
```

---

## 4. 回滚方案

如果 Build Service 上线后出现严重问题，回滚步骤:

1. 停止 Build Service 进程
2. 在 API Server 的 config.yaml 中禁用 MQ (`rabbitmq.enabled: false`)
3. 重启 API Server — 会 fallback 到旧的 TriggerTenantBuild (Phase C 实现中保留开关)
4. 排查问题后重新上线

**关键**: Phase C 中 `render.TriggerTenantBuild()` 暂不删除，通过配置开关切换新旧模式。待 Build Service 稳定运行 2 周后再清理旧代码。

---

## 5. 上线检查清单

- [ ] RabbitMQ 启动且健康
- [ ] Migration 006 执行成功
- [ ] build_jobs 表可读写
- [ ] API Server 可连接 RabbitMQ
- [ ] Build Service 可启动并消费消息
- [ ] 手动发布一篇文章 → 触发构建 → 查看 build_jobs 记录
- [ ] 模板编辑 → 触发构建 → 输出正确
- [ ] 故意写错模板 → 构建失败 → 通知生成 → 旧版保留
- [ ] rollback API 工作正常
- [ ] Git webhook 可接收 (如配置了外部 git)
- [ ] Graceful shutdown: SIGTERM → Worker 完成当前任务后退出
