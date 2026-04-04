# Build System 测试计划

> 版本: v1.0
> 更新日期: 2026-04-01
> 适用范围: 独立分布式 Build Service — AMQP 队列、Git 双模版本管理、构建执行、回退、通知

---

## 1. 测试策略

### 1.1 测试层级

| 层级 | 框架 | 覆盖目标 | 占比 |
|------|------|----------|------|
| 单元测试 | Go `testing` + `testify` | 纯逻辑: git 操作、消息序列化、错误解析、优先级计算 | 60% |
| 集成测试 | Go `testing` + 真实 MySQL + 真实 RabbitMQ | 端到端: 发布消息 → 消费 → 构建 → 输出 → 通知 | 30% |
| API 测试 | curl / httptest | HTTP 端点: builds、notifications、webhook、rollback | 10% |

### 1.2 测试依赖

```yaml
# docker-compose.test.yml
services:
  mysql:
    image: mysql:8.0
    environment:
      MYSQL_DATABASE: cms_test
      MYSQL_USER: cms
      MYSQL_PASSWORD: cms_password
      MYSQL_ROOT_PASSWORD: root
    ports: ["3307:3306"]

  rabbitmq:
    image: rabbitmq:3-management
    ports: ["5673:5672", "15673:15672"]
    environment:
      RABBITMQ_DEFAULT_USER: cms
      RABBITMQ_DEFAULT_PASS: cms_password
```

### 1.3 Go 依赖新增

```
go get github.com/stretchr/testify       # assert/require/mock/suite
go get github.com/rabbitmq/amqp091-go    # AMQP client
```

---

## 2. 单元测试用例

### 2.1 pkg/gitrepo — Git Provider

#### 2.1.1 LocalGitProvider

| ID | 用例 | 输入 | 预期输出 |
|----|------|------|----------|
| G-L-01 | 初始化新 repo | tenantID=1, 空目录 | `.git/` 存在，HEAD 有效 |
| G-L-02 | 重复初始化 | tenantID=1, 已有 repo | 打开已有 repo，不报错 |
| G-L-03 | WriteFile 模板 | relPath="templates/blog/layouts/single.html", content="<h1>{{.Title}}</h1>" | commit hash 返回，文件存在 |
| G-L-04 | WriteFile 内容 | relPath="content/markdown/uuid-1/body.md", content="# Hello" | commit hash，`git log` 可查 |
| G-L-05 | 多次写同一文件 | 连续 WriteFile 3 次不同内容 | 3 个 commit，`git log` 有 3 条记录 |
| G-L-06 | GetFile 指定 commit | 写入 v1 → 写入 v2 → GetFile(v1_hash, path) | 返回 v1 内容 |
| G-L-07 | HeadCommit | 写入文件后 | 返回最新 commit hash (40 字符 hex) |
| G-L-08 | Log 文件历史 | 写入 3 次 → Log(path, 10) | 返回 3 条 CommitInfo，时间倒序 |
| G-L-09 | Checkout 到临时目录 | 写入文件 → Checkout(hash) | 临时目录包含文件，内容正确 |
| G-L-10 | Checkout cleanup | Checkout 后调用 cleanup() | 临时目录已删除 |
| G-L-11 | DeleteFile | 写入文件 → DeleteFile → HeadCommit | 文件不存在，有删除 commit |
| G-L-12 | 并发写入同一 tenant | 10 goroutine 同时 WriteFile | 全部成功，串行化（mutex），commit 数正确 |
| G-L-13 | 空内容写入 | WriteFile(path, []byte{}) | 成功，空文件有 commit |

#### 2.1.2 RemoteGitProvider

| ID | 用例 | 输入 | 预期输出 |
|----|------|------|----------|
| G-R-01 | 初始化 (mock remote) | repoURL=本地 bare repo 路径 | provider 创建成功 |
| G-R-02 | Checkout HEAD | 远端有文件 → Checkout("") | 工作目录包含远端文件 |
| G-R-03 | Checkout 指定 commit | 远端多个 commit → Checkout(旧hash) | 工作目录为旧版本 |
| G-R-04 | 缓存机制 | 两次 Checkout | 第二次走 fetch 而非 clone，更快 |
| G-R-05 | 远端不可达 | 错误的 repoURL | 返回明确错误信息 |
| G-R-06 | HeadCommit | 远端有内容 | 返回远端 HEAD hash |

#### 2.1.3 Provider 工厂

| ID | 用例 | 输入 | 预期输出 |
|----|------|------|----------|
| G-F-01 | Local 模式 | tenant.GitSyncEnabled=false | 返回 LocalGitProvider |
| G-F-02 | Remote 模式 | tenant.GitSyncEnabled=true, GitRepoURL非空 | 返回 RemoteGitProvider |
| G-F-03 | Writable + Remote | NewWritableProvider + remote tenant | 返回 ErrExternalRepoReadOnly |
| G-F-04 | Writable + Local | NewWritableProvider + local tenant | 返回 LocalGitProvider |

### 2.2 pkg/mq — AMQP 封装

#### 2.2.1 消息序列化

| ID | 用例 | 输入 | 预期输出 |
|----|------|------|----------|
| M-S-01 | BuildMessage 序列化 | 完整的 BuildMessage struct | JSON 包含所有字段 |
| M-S-02 | 反序列化 | 有效 JSON | 还原为 BuildMessage，字段一致 |
| M-S-03 | 空 ContentIDs | ContentIDs=nil | JSON 中 content_ids 为 null |
| M-S-04 | 时间格式 | EnqueuedAt=now | JSON 时间可正确反序列化 |

#### 2.2.2 路由选择

| ID | 用例 | 输入 | 预期输出 |
|----|------|------|----------|
| M-R-01 | 高优先级 | priority=1 (rollback) | routing key = "build.high.task" |
| M-R-02 | 普通优先级 | priority=5 (template_edit) | routing key = "build.normal.task" |
| M-R-03 | 低优先级 | priority=8 (full_rebuild) | routing key = "build.low.task" |
| M-R-04 | 边界值 | priority=3 | "build.high.task" |
| M-R-05 | 边界值 | priority=4 | "build.normal.task" |
| M-R-06 | 边界值 | priority=7 | "build.normal.task" |
| M-R-07 | 边界值 | priority=8 | "build.low.task" |

#### 2.2.3 优先级映射

| ID | 用例 | 输入 | 预期输出 |
|----|------|------|----------|
| M-P-01 | rollback | reason="rollback" | priority=1 |
| M-P-02 | publish | reason="publish" | priority=3 |
| M-P-03 | template_edit | reason="template_edit" | priority=5 |
| M-P-04 | theme_change | reason="theme_change" | priority=5 |
| M-P-05 | full_rebuild | reason="full_rebuild" | priority=8 |
| M-P-06 | git_push | reason="git_push" | priority=5 |
| M-P-07 | 未知 reason | reason="unknown" | priority=5 (默认) |

### 2.3 internal/build — 错误解析

| ID | 用例 | 输入错误 | 预期 FriendlyError |
|----|------|----------|-------------------|
| E-01 | 模板语法错误 | `template: blog/layouts/partials/header.html:12: unexpected "}" in command` | File="partials/header.html", Line=12, Title="模板语法错误" |
| E-02 | 模板未定义变量 | `template: single.html:5: function "foo" not defined` | File="single.html", Line=5, Hint 包含 "函数" |
| E-03 | Markdown 错误 | `goldmark: invalid syntax at line 42` | Title="Markdown 渲染错误" |
| E-04 | Git 错误 | `repository not found` | Title="Git 仓库错误" |
| E-05 | 未知错误 | `some random error` | Title="构建失败", Hint="请联系管理员" |
| E-06 | Handlebars 错误 | `raymond: partials/header: Parse error on line 8` | File 包含 "header", Line=8 |

### 2.4 internal/build — Dedup 逻辑

| ID | 用例 | 场景 | 预期 |
|----|------|------|------|
| D-01 | 首次入队 | tenant=42, 无 pending 记录 | 新建 build_jobs 记录 |
| D-02 | 合并 pending | tenant=42, 已有 pending(content_ids=[1]) → 新 msg(content_ids=[2]) | pending 记录 content_ids 更新为 [1,2]，commit_hash 更新 |
| D-03 | 不合并 running | tenant=42, 已有 running → 新 msg | 新建记录，不合并 running 的 |
| D-04 | 不同 tenant | tenant=42 pending + tenant=7 新消息 | tenant=7 新建独立记录 |
| D-05 | Consumer dedup | 消费到消息，DB 中该 job 已 cancelled | ack 并跳过 |

---

## 3. 集成测试用例

### 3.1 AMQP 端到端

> 前提: docker-compose 启动 MySQL + RabbitMQ

| ID | 用例 | 步骤 | 预期 |
|----|------|------|------|
| I-MQ-01 | 发布并消费 | Publisher 发送 BuildMessage → Consumer 接收 | Consumer 收到完整消息，字段一致 |
| I-MQ-02 | 持久化 | 发布消息 → 重启 RabbitMQ → Consumer 连接 | 消息仍可消费 |
| I-MQ-03 | 优先级队列 | 先发 low(pri=8) 再发 high(pri=1) → Consumer 消费 | 先收到 high |
| I-MQ-04 | DLX 重试 | Consumer nack 消息 → 等待 DLX TTL | 消息重新出现在原队列 |
| I-MQ-05 | 最大重试 | nack 3 次 | 消息进入 build.failed 队列 |
| I-MQ-06 | prefetch 背压 | prefetch=2, 发布 5 条消息 | Consumer 同时只处理 2 条 |
| I-MQ-07 | 连接断开重连 | Consumer 运行中断开 MQ → 恢复 | 自动重连，继续消费 |
| I-MQ-08 | Publisher confirm | 发布到不存在的 exchange | 返回错误，build_jobs 标记 mq_failed |

### 3.2 构建端到端

| ID | 用例 | 步骤 | 预期 |
|----|------|------|------|
| I-B-01 | 完整构建流程 | 1. 初始化 tenant git repo<br>2. 写入模板+内容<br>3. PublishBuild<br>4. Worker 消费构建 | `public/@slug/` 下有 index.html，build_jobs status=success |
| I-B-02 | 构建失败保留旧版 | 1. 成功构建 v1<br>2. 写入错误模板<br>3. 构建 v2 失败 | `public/@slug/` 仍为 v1 内容，build_jobs 有 failed 记录 |
| I-B-03 | 构建超时 | 模板中引入无限循环 (mock) | Worker 在 timeout 后中断，status=failed，错误信息含"超时" |
| I-B-04 | panic recovery | 构建过程 panic | Worker 不崩溃，status=failed，错误信息含"严重错误" |
| I-B-05 | 原子替换 | 构建成功 → 检查输出 | 不存在 .staging/.old 残留目录 |
| I-B-06 | 同 tenant 串行 | tenant=42 同时发 2 条消息 | 第 1 条完成后第 2 条才开始 (dedup 或串行) |
| I-B-07 | 不同 tenant 并行 | tenant=42 和 tenant=7 各 1 条 | 同时构建 |
| I-B-08 | 通知写入 | 构建失败 | build_notifications 有 1 条 type=failure 记录，detail 含文件名和行号 |
| I-B-09 | 通知写入 (成功) | 构建成功 | build_notifications 有 1 条 type=success 记录 |

### 3.3 Git 集成

| ID | 用例 | 步骤 | 预期 |
|----|------|------|------|
| I-G-01 | Local 模式端到端 | 创建 tenant → init repo → WriteFile → Build | 构建输出反映写入内容 |
| I-G-02 | Remote 模式端到端 | 创建 bare repo → 推入文件 → tenant 绑定 → Build | 构建输出反映远端内容 |
| I-G-03 | 版本回退 | 写 v1 → 写 v2 (错误) → rollback 到 v1 → Build | 构建输出为 v1 内容 |
| I-G-04 | 内容版本历史 | 写入 3 个版本 → 查询 Log | 返回 3 条 commit，内容可通过 GetFile 获取 |
| I-G-05 | 模板版本历史 | 编辑模板 3 次 → 查询 Log | 返回 3 条 commit |

### 3.4 API 端点

| ID | 端点 | 方法 | 步骤 | 预期 |
|----|------|------|------|------|
| I-A-01 | `/creator/builds` | GET | 创建 3 个 build_jobs → 请求列表 | 返回 3 条记录，分页正确 |
| I-A-02 | `/creator/builds/:id` | GET | 创建 failed job → 请求详情 | 返回 error_log、error_file、error_line |
| I-A-03 | `/creator/builds/:id/rollback` | POST | 有 success job → rollback | 新建 priority=1 的 build_jobs，git 回退 |
| I-A-04 | `/creator/notifications` | GET | 创建通知 → 请求列表 | 返回 unread 通知 |
| I-A-05 | `/creator/notifications/:id/read` | PUT | 标记已读 → 再次查询 | is_read=true，unread-count 减 1 |
| I-A-06 | `/creator/notifications/unread-count` | GET | 有 3 条未读 | 返回 count=3 |
| I-A-07 | `/webhooks/git` | POST | 发送 GitHub push payload + 正确签名 | 返回 200，build_jobs 新增记录 |
| I-A-08 | `/webhooks/git` | POST | 发送错误签名 | 返回 401 |
| I-A-09 | `/webhooks/git` | POST | 推送非目标 branch | 返回 200 + status=ignored |
| I-A-10 | `/creator/settings/git` | PUT | 设置 git_repo_url + git_branch | tenant 记录更新，deploy key 生成 |
| I-A-11 | `/creator/settings/git/verify` | POST | 配置了正确的远端 | 返回 200，git_sync_enabled=true |
| I-A-12 | `/creator/settings/git/sync` | POST | remote 模式 tenant | 触发 build，返回 build_job_id |

### 3.5 MQ 故障降级

| ID | 用例 | 步骤 | 预期 |
|----|------|------|------|
| I-F-01 | MQ 不可用时入队 | 关闭 RabbitMQ → PublishBuild | build_jobs status=mq_failed |
| I-F-02 | 补偿任务 | 有 mq_failed 记录 → 启动 RabbitMQ → 运行补偿 | 消息重新发布，status 更新为 queued |

---

## 4. 边界和异常测试

| ID | 场景 | 预期 |
|----|------|------|
| X-01 | tenant 不存在 | Worker 标记 failed，错误信息 "租户不存在" |
| X-02 | git repo 未初始化 | Worker 自动 init repo 或标记 failed 并提示 |
| X-03 | 输出目录权限不足 | 标记 failed，错误信息含权限提示 |
| X-04 | 磁盘空间不足 | 标记 failed，清理临时目录 |
| X-05 | 数据库连接中断 | Worker 重试或 graceful shutdown |
| X-06 | 构建中 Worker 被 SIGTERM | graceful shutdown，当前 job nack 回队列 |
| X-07 | 大量模板文件 (1000+) | 构建完成，不超时 (需 benchmark) |
| X-08 | 超大 Markdown 文件 (10MB) | 构建完成，内存不溢出 |
| X-09 | 恶意模板 (无限循环) | 超时中断，不影响其他 tenant |
| X-10 | 模板中包含 `{{exec "rm -rf /"}}` | Go template 不支持 exec，安全；Handlebars 同理 |

---

## 5. 性能测试

| ID | 场景 | 指标 | 目标 |
|----|------|------|------|
| P-01 | 单次构建延迟 | 从消息发布到构建完成 | < 5s (10 篇文章) |
| P-02 | 并发构建吞吐 | 4 worker 同时构建 | > 100 builds/min |
| P-03 | MQ 消息延迟 | 发布到消费 | < 50ms |
| P-04 | Git clone 延迟 (local) | Checkout 到临时目录 | < 500ms (100 文件) |
| P-05 | Git clone 延迟 (remote) | 缓存存在时 fetch + checkout | < 2s |
| P-06 | 队列积压恢复 | 1000 条 pending，4 worker | < 10min 清空 |

---

## 6. 测试目录结构

```
cms/
├── internal/
│   └── build/
│       ├── consumer_test.go       # AMQP 消费集成测试
│       ├── executor_test.go       # 构建执行器单元+集成测试
│       ├── error_parser_test.go   # 错误解析单元测试
│       └── notifier_test.go       # 通知写入测试
├── pkg/
│   ├── gitrepo/
│   │   ├── local_test.go          # LocalGitProvider 单元测试
│   │   ├── remote_test.go         # RemoteGitProvider 集成测试
│   │   └── factory_test.go        # 工厂函数单元测试
│   └── mq/
│       ├── publisher_test.go      # 发布端集成测试
│       ├── consumer_test.go       # 消费端集成测试
│       └── messages_test.go       # 序列化/路由单元测试
├── testdata/
│   ├── templates/                 # 测试用模板
│   │   └── test-theme/
│   │       └── layouts/
│   │           ├── _default/
│   │           │   ├── baseof.html
│   │           │   ├── single.html
│   │           │   └── list.html
│   │           └── partials/
│   │               └── header.html
│   ├── content/                   # 测试用 Markdown
│   │   └── test-post.md
│   └── templates-bad/             # 错误模板 (用于失败测试)
│       └── layouts/
│           └── _default/
│               └── single.html    # 语法错误
└── docker-compose.test.yml
```

---

## 7. 执行方式

```bash
# 启动测试依赖
docker compose -f docker-compose.test.yml up -d

# 运行全部测试
go test ./pkg/gitrepo/... ./pkg/mq/... ./internal/build/... -v -count=1

# 仅单元测试 (不需要外部依赖)
go test ./pkg/gitrepo/... ./pkg/mq/... ./internal/build/... -v -short

# 带覆盖率
go test ./pkg/gitrepo/... ./pkg/mq/... ./internal/build/... -coverprofile=coverage.out
go tool cover -html=coverage.out

# 性能测试
go test ./internal/build/... -bench=. -benchmem
```

---

## 8. 覆盖率目标

| 包 | 目标 |
|----|------|
| pkg/gitrepo | >= 85% |
| pkg/mq | >= 80% |
| internal/build | >= 80% |
| 整体 | >= 80% |
