# Build System Architecture — v2

## 0. 设计原则

1. **Build 是独立服务** — 与 API Server 完全隔离，crash 不影响主服务
2. **AMQP 队列驱动** — API 通过 RabbitMQ 发布构建消息，Build Worker 消费执行；生产级可靠投递、死信重试、优先级队列
3. **Git 双模版本管理** — 支持内置 git repo (dev) 和外部 git 绑定 (GitHub/GitLab/Gitea)，如 Vercel 模式
4. **失败即回退** — 构建失败不影响线上，自动保留上一个成功版本
5. **可水平扩展** — 多个 Build Worker 进程消费同一队列，按需扩容

## 1. 系统拓扑

```
┌──────────────────────────────────────────────────────────────────┐
│                          API Server                              │
│                       (Go/Gin, port 8080)                        │
│                                                                  │
│  content.publish ──┐                                             │
│  template.save ────┤                                             │
│  theme.activate ───┤  PublishBuildMessage()                      │
│  admin.rebuild ────┤      │                                      │
│  git.webhook ──────┘      │  ← 外部 git push 也触发              │
│                           ▼                                      │
│                  ┌─────────────────┐                             │
│                  │   RabbitMQ      │                              │
│                  │   (AMQP 0-9-1) │                              │
│                  │                 │                              │
│                  │  Exchange:      │                              │
│                  │    build.topic  │                              │
│                  │                 │                              │
│                  │  Queues:        │                              │
│                  │    build.high   │  priority 1-3 (rollback等)  │
│                  │    build.normal │  priority 4-7 (发布/模板)    │
│                  │    build.low    │  priority 8-10 (全量重建)    │
│                  │    build.dlx    │  死信队列 (失败重试)          │
│                  └────────┬────────┘                             │
│                           │                                      │
│  build_jobs 表 (MySQL)    │  ← 持久化记录，用于历史/查询/通知     │
│  build_notifications 表   │                                      │
└───────────────────────────┼──────────────────────────────────────┘
                            │
                            │ (进程边界 — AMQP 网络)
                            │
┌───────────────────────────▼──────────────────────────────────────┐
│                     Build Service                                │
│                (独立 Go 二进制, 可多实例部署)                      │
│                                                                  │
│  ┌────────────────────────────────────────────────────────┐      │
│  │  Consumer Pool (N goroutines, per-queue consumers)     │      │
│  │                                                        │      │
│  │  AMQP Consumer:                                        │      │
│  │    - 从 build.high / build.normal / build.low 消费     │      │
│  │    - prefetch_count = WorkerCount (背压控制)            │      │
│  │    - manual ack (处理完成后 ack，失败 nack → DLX)      │      │
│  │                                                        │      │
│  │  Worker:                                               │      │
│  │    1. 解析消息 → 确定 git source (local / remote)      │      │
│  │    2. git clone/checkout → 工作目录                     │      │
│  │    3. SSGBuilder.Build() → tmp dir                     │      │
│  │    4. success → atomic rename → public/@slug           │      │
│  │       fail   → keep old, nack + 写通知                 │      │
│  │    5. ack 消息 + 更新 build_jobs 记录                   │      │
│  │    6. 发布 build.result 消息 (API Server 可消费)        │      │
│  └────────────────────────────────────────────────────────┘      │
│                                                                  │
│  连接:                                                           │
│    - RabbitMQ (AMQP consumer)                                    │
│    - MySQL (读写 build_jobs, tenants, contents)                  │
│    - Git repos (local fs / remote clone)                         │
│    - Output directory (public/)                                  │
└──────────────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────────────┐
│                   Git Repository Layer                            │
│                                                                  │
│  ┌──────────────────────────────────────────────────────────┐    │
│  │ Mode A: 内置 Git Repo (dev / 默认)                       │    │
│  │                                                          │    │
│  │  repos/                                                  │    │
│  │  ├── _platform/          (平台主站)                      │    │
│  │  │   ├── templates/                                      │    │
│  │  │   └── content/                                        │    │
│  │  ├── tenant-42/          (创作者 alice)                  │    │
│  │  │   ├── templates/                                      │    │
│  │  │   └── content/                                        │    │
│  │  └── tenant-7/           (创作者 bob)                    │    │
│  │                                                          │    │
│  │  写入: API Server 直接 go-git commit                     │    │
│  │  读取: Build Worker go-git checkout                      │    │
│  └──────────────────────────────────────────────────────────┘    │
│                                                                  │
│  ┌──────────────────────────────────────────────────────────┐    │
│  │ Mode B: 外部 Git 绑定 (生产 / Vercel 模式)              │    │
│  │                                                          │    │
│  │  创作者绑定 GitHub/GitLab/Gitea repo:                    │    │
│  │    tenants.git_repo_url  = "git@github.com:alice/blog"  │    │
│  │    tenants.git_branch    = "main"                        │    │
│  │    tenants.git_deploy_key_enc = <encrypted SSH key>      │    │
│  │    tenants.git_webhook_secret = <hmac secret>            │    │
│  │                                                          │    │
│  │  触发方式:                                               │    │
│  │    1. Webhook: POST /api/v1/webhooks/git                 │    │
│  │       → 验证 HMAC → PublishBuildMessage(tenantID)        │    │
│  │    2. 手动: 创作者中心 "同步并构建" 按钮                   │    │
│  │    3. 定时: git_sync_interval (可选, 如 5min 轮询)       │    │
│  │                                                          │    │
│  │  Build Worker 流程:                                      │    │
│  │    git clone --depth=1 --branch=main <repo_url>         │    │
│  │    → 工作目录                                            │    │
│  │    → SSG build                                           │    │
│  │                                                          │    │
│  │  双向同步 (可选, Phase E):                               │    │
│  │    - 创作者在 CMS 中编辑 → git push 到外部 repo          │    │
│  │    - 外部 push → webhook → build                         │    │
│  └──────────────────────────────────────────────────────────┘    │
└──────────────────────────────────────────────────────────────────┘
```

## 2. AMQP 消息队列设计

### 2.1 为什么是 AMQP / RabbitMQ

| 维度 | MySQL 伪队列 | Redis Stream | RabbitMQ (AMQP) |
|------|-------------|-------------|----------------|
| 可靠投递 | 需自行实现 (FOR UPDATE SKIP LOCKED) | at-least-once，需手动 ACK | 原生 publisher confirm + consumer ack |
| 消息持久化 | 行锁开销大 | AOF/RDB，非专为队列设计 | 持久化队列 + 磁盘刷写，专为可靠消息设计 |
| 优先级 | 需排序查询 | 不支持原生优先级 | 原生 priority queue |
| 死信/重试 | 需自行实现 | 需自行实现 | 原生 DLX + TTL 自动重试 |
| 背压/流控 | 无 | 有限 | prefetch_count 精确控制 |
| 多消费者 | 锁竞争 | consumer group | 原生竞争消费者模式 |
| 监控 | 无 | 基本 | Management UI + Prometheus exporter |
| 生产验证 | 不适合 | 轻量场景 | 行业标准，千万级消息/天验证 |

**结论**: 队列是构建系统的核心基础设施，必须用专业的消息中间件。RabbitMQ 是 AMQP 协议的标准实现，Go 生态有成熟的 `amqp091-go` 库。

### 2.2 Exchange / Queue 拓扑

```
                    build.topic (topic exchange, durable)
                         │
          ┌──────────────┼──────────────────┐
          │              │                  │
     routing key    routing key        routing key
     build.high.*   build.normal.*     build.low.*
          │              │                  │
          ▼              ▼                  ▼
    ┌──────────┐  ┌────────────┐    ┌──────────┐
    │build.high│  │build.normal│    │ build.low│
    │ (durable)│  │  (durable) │    │ (durable)│
    │ max-pri=3│  │ max-pri=7  │    │max-pri=10│
    └────┬─────┘  └─────┬──────┘    └────┬─────┘
         │              │                │
    ┌────▼──────────────▼────────────────▼────┐
    │        Build Worker Consumers           │
    │  (prefetch_count = worker_count)        │
    │  优先消费 high → normal → low           │
    └─────────────────────────────────────────┘

    Dead Letter:
    build.high  ──(nack/reject)──▶  build.dlx  ──(TTL 30s)──▶  build.retry
    build.normal ─(nack/reject)──▶  build.dlx  ──(TTL 60s)──▶  build.retry
    build.low   ──(nack/reject)──▶  build.dlx  ──(TTL 120s)─▶  build.retry

    build.retry 重投递到原队列，最多重试 3 次后进入 build.failed (人工处理)
```

### 2.3 消息格式

```go
// pkg/mq/messages.go

type BuildMessage struct {
    // 路由
    BuildJobID  uint64   `json:"build_job_id"`   // 对应 build_jobs 表
    TenantID    uint64   `json:"tenant_id"`
    Priority    uint8    `json:"priority"`        // 1-10

    // 构建参数
    Reason      string   `json:"reason"`          // publish|template_edit|theme_change|full_rebuild|rollback|git_push
    ContentIDs  []uint64 `json:"content_ids"`     // nil = full rebuild
    FullRebuild bool     `json:"full_rebuild"`

    // Git source
    GitMode     string   `json:"git_mode"`        // "local" | "remote"
    CommitHash  string   `json:"commit_hash"`     // local 模式: 要构建的 commit
    GitRepoURL  string   `json:"git_repo_url"`    // remote 模式: clone URL
    GitBranch   string   `json:"git_branch"`      // remote 模式: branch name
    GitRef      string   `json:"git_ref"`         // remote 模式: webhook 推送的 ref

    // 重试
    RetryCount  int      `json:"retry_count"`     // 当前已重试次数
    MaxRetry    int      `json:"max_retry"`       // 最大重试次数 (默认 3)

    // 时间
    EnqueuedAt  time.Time `json:"enqueued_at"`
}

// 构建结果消息 (Worker → API Server)
type BuildResultMessage struct {
    BuildJobID  uint64        `json:"build_job_id"`
    TenantID    uint64        `json:"tenant_id"`
    Status      string        `json:"status"`       // success | failed
    PagesBuilt  int           `json:"pages_built"`
    Duration    time.Duration `json:"duration"`
    ErrorLog    string        `json:"error_log"`
    CommitHash  string        `json:"commit_hash"`  // 实际构建的 commit
}
```

### 2.4 发布端 (API Server)

```go
// pkg/mq/publisher.go

type BuildPublisher struct {
    conn    *amqp.Connection
    channel *amqp.Channel
    db      *gorm.DB
}

func (p *BuildPublisher) PublishBuild(ctx context.Context, msg BuildMessage) error {
    // 1. 写 build_jobs 记录 (持久化, 供查询/历史)
    job := &BuildJob{
        TenantID:   msg.TenantID,
        Status:     "queued",
        Priority:   msg.Priority,
        Reason:     msg.Reason,
        CommitHash: msg.CommitHash,
        ContentIDs: msg.ContentIDs,
        GitMode:    msg.GitMode,
        GitRepoURL: msg.GitRepoURL,
        GitBranch:  msg.GitBranch,
    }
    if err := p.db.Create(job).Error; err != nil {
        return fmt.Errorf("create build job: %w", err)
    }
    msg.BuildJobID = job.ID

    // 2. Dedup: 同 tenant 如果已有 queued 且还没被消费，合并
    //    注意: 这里只合并 DB 记录，MQ 消息发出后消费端也做 dedup 检查
    p.dedup(msg.TenantID, job)

    // 3. 选择 routing key
    routingKey := p.routingKeyForPriority(msg.Priority)

    // 4. 发布到 RabbitMQ (publisher confirm 模式)
    body, _ := json.Marshal(msg)
    err := p.channel.PublishWithContext(ctx,
        "build.topic",  // exchange
        routingKey,      // routing key
        true,            // mandatory
        false,           // immediate
        amqp.Publishing{
            DeliveryMode: amqp.Persistent,     // 持久化消息
            ContentType:  "application/json",
            Body:         body,
            Priority:     msg.Priority,
            MessageId:    fmt.Sprintf("build-%d", job.ID),
            Timestamp:    time.Now(),
        },
    )
    if err != nil {
        // MQ 发布失败 → 更新 DB 状态，后续可由补偿任务重发
        p.db.Model(job).Update("status", "mq_failed")
        return fmt.Errorf("publish to MQ: %w", err)
    }

    return nil
}

func (p *BuildPublisher) routingKeyForPriority(pri uint8) string {
    switch {
    case pri <= 3:  return "build.high.task"
    case pri <= 7:  return "build.normal.task"
    default:        return "build.low.task"
    }
}
```

### 2.5 消费端 (Build Worker)

```go
// internal/build/consumer.go

type BuildConsumer struct {
    conn       *amqp.Connection
    db         *gorm.DB
    workerPool *WorkerPool
}

func (c *BuildConsumer) Start(ctx context.Context) error {
    ch, _ := c.conn.Channel()

    // prefetch = worker count，实现背压
    ch.Qos(c.workerPool.Size(), 0, false)

    // 同时消费三个队列，优先级由 RabbitMQ 调度
    for _, queue := range []string{"build.high", "build.normal", "build.low"} {
        msgs, _ := ch.Consume(queue, "", false, false, false, false, nil)
        go c.consumeQueue(ctx, msgs)
    }
    <-ctx.Done()
    return nil
}

func (c *BuildConsumer) consumeQueue(ctx context.Context, msgs <-chan amqp.Delivery) {
    for msg := range msgs {
        var buildMsg BuildMessage
        json.Unmarshal(msg.Body, &buildMsg)

        // Dedup 检查: 如果 DB 中该 job 已被取消或已有更新的 job，直接 ack 跳过
        if c.isSuperseded(buildMsg) {
            msg.Ack(false)
            continue
        }

        // 提交给 worker pool 执行
        c.workerPool.Submit(func() {
            err := c.workerPool.Execute(ctx, buildMsg)
            if err != nil {
                if buildMsg.RetryCount < buildMsg.MaxRetry {
                    msg.Nack(false, false) // → DLX → 延迟后重投
                } else {
                    msg.Ack(false) // 超过最大重试，ack 掉，标记 failed
                    c.markFailed(buildMsg, err)
                }
            } else {
                msg.Ack(false)
            }
        })
    }
}
```

### 2.6 RabbitMQ 部署

**开发环境**:
```yaml
# docker-compose.yml
services:
  rabbitmq:
    image: rabbitmq:3-management
    ports:
      - "5672:5672"    # AMQP
      - "15672:15672"  # Management UI
    environment:
      RABBITMQ_DEFAULT_USER: cms
      RABBITMQ_DEFAULT_PASS: cms_password
    volumes:
      - rabbitmq_data:/var/lib/rabbitmq
```

**生产环境**: RabbitMQ 集群 (镜像队列/quorum queue) 或托管服务 (AWS MQ, CloudAMQP)。

### 2.7 MQ 故障降级

```
MQ 不可用时:
  1. PublishBuild() 写入 build_jobs (status=mq_failed)
  2. 补偿任务 (cron / 启动时) 扫描 mq_failed 的 job，重新发布
  3. Build Worker 重连机制: 指数退避重连 (1s → 2s → 4s → max 30s)
```

## 3. Git 双模版本管理

### 3.1 Git Provider 抽象

```go
// pkg/gitrepo/provider.go

// GitProvider 是 git 操作的统一接口
// Mode A (local) 和 Mode B (remote) 都实现此接口
type GitProvider interface {
    // 获取指定 commit 的工作目录 (用于 build)
    // 返回临时目录路径，调用方负责清理
    Checkout(commitHash string) (workDir string, cleanup func(), err error)

    // 获取最新 commit hash
    HeadCommit() (string, error)

    // 获取文件内容 (指定 commit)
    GetFile(commitHash, relPath string) ([]byte, error)

    // 获取文件历史
    Log(relPath string, limit int) ([]CommitInfo, error)

    // 比较两个版本
    Diff(fromCommit, toCommit string) ([]DiffEntry, error)
}

// WritableGitProvider 扩展了写入能力 (仅 local 模式)
type WritableGitProvider interface {
    GitProvider

    // 写入文件并 commit
    WriteFile(relPath string, content []byte, author, message string) (commitHash string, err error)

    // 删除文件并 commit
    DeleteFile(relPath string, author, message string) (commitHash string, err error)
}

type CommitInfo struct {
    Hash      string
    Author    string
    Message   string
    Timestamp time.Time
    Files     []string   // 变更的文件列表
}

type DiffEntry struct {
    Path    string
    Type    string // "add" | "modify" | "delete"
    OldHash string
    NewHash string
}
```

### 3.2 Mode A: 内置 Local Git Repo

```go
// pkg/gitrepo/local.go

type LocalGitProvider struct {
    repoPath string           // repos/tenant-{id}/
    tenantID uint64
    mu       sync.Mutex       // 同一 tenant 串行写
    repo     *git.Repository  // go-git
}

// 初始化: 创作者注册时自动创建
func NewLocalProvider(basePath string, tenantID uint64) (*LocalGitProvider, error) {
    repoPath := filepath.Join(basePath, fmt.Sprintf("tenant-%d", tenantID))

    // 已存在则打开，不存在则 init
    repo, err := git.PlainOpen(repoPath)
    if err != nil {
        repo, err = git.PlainInit(repoPath, false)
        if err != nil {
            return nil, err
        }
    }
    return &LocalGitProvider{repoPath: repoPath, tenantID: tenantID, repo: repo}, nil
}

func (p *LocalGitProvider) WriteFile(relPath string, content []byte, author, message string) (string, error) {
    p.mu.Lock()
    defer p.mu.Unlock()

    // 写文件到工作目录
    fullPath := filepath.Join(p.repoPath, relPath)
    os.MkdirAll(filepath.Dir(fullPath), 0o755)
    os.WriteFile(fullPath, content, 0o644)

    // git add + commit
    w, _ := p.repo.Worktree()
    w.Add(relPath)
    hash, err := w.Commit(message, &git.CommitOptions{
        Author: &object.Signature{
            Name:  author,
            Email: author + "@cms.local",
            When:  time.Now(),
        },
    })
    return hash.String(), err
}

func (p *LocalGitProvider) Checkout(commitHash string) (string, func(), error) {
    // checkout 到临时目录 (不影响主 worktree)
    tmpDir, _ := os.MkdirTemp("", "build-*")
    cleanup := func() { os.RemoveAll(tmpDir) }

    // go-git: clone from local path at specific commit
    _, err := git.PlainClone(tmpDir, false, &git.CloneOptions{
        URL: p.repoPath,
    })
    if err != nil {
        cleanup()
        return "", nil, err
    }
    // checkout specific commit
    // ...
    return tmpDir, cleanup, nil
}
```

### 3.3 Mode B: 外部 Git 绑定

```go
// pkg/gitrepo/remote.go

type RemoteGitProvider struct {
    tenantID   uint64
    repoURL    string      // "git@github.com:alice/blog.git"
    branch     string      // "main"
    deployKey  []byte      // 解密后的 SSH private key
    cacheDir   string      // 本地 clone 缓存 (避免每次全量 clone)
    mu         sync.Mutex
}

func NewRemoteProvider(tenant *Tenant) (*RemoteGitProvider, error) {
    deployKey, err := decrypt(tenant.GitDeployKeyEnc) // AES-256 解密
    if err != nil {
        return nil, err
    }
    return &RemoteGitProvider{
        tenantID:  tenant.ID,
        repoURL:   tenant.GitRepoURL,
        branch:    tenant.GitBranch,
        deployKey: deployKey,
        cacheDir:  filepath.Join("cache/git", fmt.Sprintf("tenant-%d", tenant.ID)),
    }, nil
}

func (p *RemoteGitProvider) Checkout(commitHash string) (string, func(), error) {
    p.mu.Lock()
    defer p.mu.Unlock()

    tmpDir, _ := os.MkdirTemp("", "build-remote-*")
    cleanup := func() { os.RemoveAll(tmpDir) }

    // 如果有本地缓存，fetch 增量；否则 clone
    if _, err := os.Stat(p.cacheDir); err == nil {
        // git fetch
        repo, _ := git.PlainOpen(p.cacheDir)
        repo.Fetch(&git.FetchOptions{
            Auth: p.sshAuth(),
        })
    } else {
        // git clone --mirror (缓存)
        git.PlainClone(p.cacheDir, true, &git.CloneOptions{
            URL:  p.repoURL,
            Auth: p.sshAuth(),
        })
    }

    // 从缓存 clone 到工作目录 (本地操作，极快)
    git.PlainClone(tmpDir, false, &git.CloneOptions{
        URL: p.cacheDir,
    })
    // checkout commitHash or HEAD
    // ...
    return tmpDir, cleanup, nil
}

func (p *RemoteGitProvider) HeadCommit() (string, error) {
    // git ls-remote 获取远程 HEAD，不需要 clone
    // ...
}

// 注意: RemoteGitProvider 只实现 GitProvider，不实现 WritableGitProvider
// 创作者通过外部 git 工具 push 代码，不通过 CMS API 写入
```

### 3.4 Provider 工厂

```go
// pkg/gitrepo/factory.go

func NewProvider(tenant *Tenant, repoBasePath string) (GitProvider, error) {
    if tenant.GitSyncEnabled && tenant.GitRepoURL != "" {
        // Mode B: 外部 git
        return NewRemoteProvider(tenant)
    }
    // Mode A: 内置 local repo
    return NewLocalProvider(repoBasePath, tenant.ID)
}

// 需要写入时 (模板编辑、内容保存)
func NewWritableProvider(tenant *Tenant, repoBasePath string) (WritableGitProvider, error) {
    if tenant.GitSyncEnabled && tenant.GitRepoURL != "" {
        return nil, ErrExternalRepoReadOnly
        // 外部 git 模式下，CMS 不直接写入
        // 创作者用 git push，CMS 通过 webhook 触发 build
    }
    return NewLocalProvider(repoBasePath, tenant.ID)
}
```

### 3.5 仓库目录结构 (两种模式通用)

```
{repo_root}/
├── templates/
│   └── {theme_name}/
│       └── layouts/
│           ├── _default/
│           │   ├── baseof.html
│           │   ├── single.html
│           │   └── list.html
│           ├── partials/
│           │   ├── header.html
│           │   └── footer.html
│           └── shortcodes/
│               └── youtube.html
├── content/
│   └── markdown/
│       └── {content_uuid}/
│           └── body.md           ← 单文件，版本靠 git log
├── static/                        ← 静态资源 (css/js/images)
└── config.yaml                    ← 站点配置 (可选覆盖)
```

### 3.6 Git Webhook 接收器

```go
// internal/webhook/git.go

// POST /api/v1/webhooks/git
func (h *WebhookHandler) HandleGitPush(c *gin.Context) {
    // 1. 提取 tenant (通过 query param 或 webhook secret 映射)
    tenantID := c.Query("tenant_id")

    // 2. 验证签名
    //    GitHub:  X-Hub-Signature-256 = sha256=HMAC(secret, body)
    //    GitLab:  X-Gitlab-Token = secret
    //    Gitea:   X-Gitea-Signature = sha256=HMAC(secret, body)
    if !h.verifyWebhookSignature(c, tenant) {
        c.JSON(401, gin.H{"error": "invalid signature"})
        return
    }

    // 3. 解析 payload
    payload := h.parsePayload(c) // 统一的 push event 结构
    if payload.Ref != "refs/heads/"+tenant.GitBranch {
        c.JSON(200, gin.H{"status": "ignored", "reason": "not target branch"})
        return
    }

    // 4. 发布构建消息
    h.publisher.PublishBuild(c.Request.Context(), BuildMessage{
        TenantID:    tenant.ID,
        Priority:    5,
        Reason:      "git_push",
        GitMode:     "remote",
        GitRepoURL:  tenant.GitRepoURL,
        GitBranch:   tenant.GitBranch,
        GitRef:      payload.After, // push 后的 commit hash
        CommitHash:  payload.After,
    })

    c.JSON(200, gin.H{"status": "build_queued"})
}
```

### 3.7 外部 Git 绑定流程 (创作者中心)

```
创作者在 "设置 → Git 绑定" 中操作:

1. 输入 repo URL: git@github.com:alice/my-blog.git
2. 选择 branch: main
3. CMS 生成 SSH deploy key pair
   - 公钥显示给用户 → "请将此 Deploy Key 添加到你的 GitHub 仓库"
   - 私钥 AES-256 加密存入 tenants.git_deploy_key_enc
4. CMS 生成 webhook URL + secret
   - URL:    https://cms.example.com/api/v1/webhooks/git?tenant_id=42
   - Secret: <random>
   - "请在 GitHub Settings → Webhooks 中配置此地址"
5. 用户完成配置后，点击 "验证连接"
   - CMS 尝试 git ls-remote → 成功则 tenants.git_sync_enabled = true
6. 后续每次 git push → webhook → build
```

## 4. Build 触发矩阵

所有 build 触发路径的统一视图:

| 触发源 | Git Mode | Reason | Priority | 说明 |
|--------|----------|--------|----------|------|
| 内容发布 (API) | local | `publish` | 3 | 创作者在 CMS 中发布文章 |
| 模板保存 (API) | local | `template_edit` | 5 | 创作者在 CMS 编辑器中保存模板 |
| 主题切换 (API) | local | `theme_change` | 5 | 创作者切换主题 |
| 管理员全量重建 | local/remote | `full_rebuild` | 8 | 管理员后台触发 |
| 手动回退 (API) | local | `rollback` | 1 | 最高优先级 |
| Git Webhook | remote | `git_push` | 5 | 外部 repo push → webhook |
| 手动同步 (API) | remote | `manual_sync` | 5 | 创作者点击 "同步并构建" |
| 定时同步 (cron) | remote | `scheduled_sync` | 8 | 可选，定时 pull + build |
| 内容 git commit | local | — | — | 仅 commit，不触发 build (保存草稿) |
| 内容发布 + commit | local | `publish` | 3 | commit + build (发布时) |

**关键规则**:
- `local` 模式: 内容/模板变更通过 CMS API → git commit → 发布 build 消息
- `remote` 模式: 变更发生在外部 → webhook / 手动同步 → 发布 build 消息
- 草稿保存只 git commit，不触发 build；发布时才触发
- 同一 tenant 的 pending 消息自动 dedup/合并

## 5. Build Jobs (MySQL 持久化记录)

### 5.1 表设计

```sql
-- 注意: build_jobs 是记录表，不是队列表
-- 队列由 RabbitMQ 负责，这里只做持久化 + 查询 + 历史

CREATE TABLE build_jobs (
  id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  tenant_id       BIGINT UNSIGNED NOT NULL,
  status          ENUM('queued','running','success','failed','cancelled','mq_failed')
                    NOT NULL DEFAULT 'queued',
  priority        TINYINT UNSIGNED NOT NULL DEFAULT 5,
  reason          VARCHAR(64) NOT NULL,
  git_mode        ENUM('local','remote') NOT NULL DEFAULT 'local',

  -- git info
  commit_hash     VARCHAR(40),
  git_repo_url    VARCHAR(512),
  git_branch      VARCHAR(128),

  -- build params
  content_ids     JSON,
  full_rebuild    TINYINT(1) NOT NULL DEFAULT 0,

  -- worker info
  worker_id       VARCHAR(128),
  started_at      DATETIME(3),
  finished_at     DATETIME(3),
  duration_ms     INT UNSIGNED,

  -- result
  pages_built     INT UNSIGNED DEFAULT 0,
  output_commit   VARCHAR(40),
  error_log       TEXT,
  error_file      VARCHAR(255),      -- 出错的文件路径
  error_line      INT UNSIGNED,       -- 出错的行号

  created_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

  INDEX idx_tenant_status (tenant_id, status, created_at DESC),
  INDEX idx_tenant_success (tenant_id, status, finished_at DESC),
  INDEX idx_status_created (status, created_at ASC),
  INDEX idx_mq_failed (status, created_at ASC)  -- 补偿任务扫描用
) ENGINE=InnoDB;
```

### 5.2 build_notifications 表

```sql
CREATE TABLE build_notifications (
  id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  tenant_id   BIGINT UNSIGNED NOT NULL,
  build_id    BIGINT UNSIGNED NOT NULL,
  type        ENUM('success','failure','rollback','warning') NOT NULL,
  title       VARCHAR(255) NOT NULL,
  detail      TEXT,
  is_read     TINYINT(1) NOT NULL DEFAULT 0,
  created_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

  INDEX idx_tenant_unread (tenant_id, is_read, created_at DESC),
  FOREIGN KEY (build_id) REFERENCES build_jobs(id)
) ENGINE=InnoDB;
```

### 5.3 content_versions 增加 commit_hash

```sql
ALTER TABLE content_versions ADD COLUMN commit_hash VARCHAR(40) AFTER content_hash;
```

### 5.4 tenants 表已有的 git 字段 (004 migration)

```sql
-- 这些字段已存在于 tenants 表:
git_repo_url        VARCHAR(512)
git_branch          VARCHAR(128) DEFAULT 'main'
git_deploy_key_enc  TEXT              -- AES-256 加密的 SSH private key
git_webhook_secret  VARCHAR(128)
git_sync_enabled    TINYINT(1) DEFAULT 0
git_last_synced_at  DATETIME
git_last_commit     VARCHAR(40)
```

## 6. Build Service (独立二进制)

### 6.1 目录结构

```
cms/
├── cmd/
│   ├── server/           (现有 API Server)
│   │   └── main.go
│   └── builder/          (新增 Build Service)
│       └── main.go
├── internal/
│   ├── build/            (新增 build 核心逻辑)
│   │   ├── consumer.go       AMQP 消费者
│   │   ├── worker.go         Worker Pool
│   │   ├── executor.go       单次构建执行器
│   │   └── notifier.go       构建通知
│   ├── render/           (现有 SSG 引擎，build service 复用)
│   │   ├── ssg.go
│   │   └── ...
│   └── webhook/          (新增 git webhook 处理)
│       └── git.go
├── pkg/
│   ├── gitrepo/          (新增 git 操作封装)
│   │   ├── provider.go       GitProvider 接口
│   │   ├── local.go          内置 local repo
│   │   ├── remote.go         外部 git 绑定
│   │   └── factory.go        工厂
│   └── mq/               (新增 AMQP 封装)
│       ├── connection.go     连接管理 + 重连
│       ├── publisher.go      发布端
│       ├── consumer.go       消费端
│       └── messages.go       消息类型定义
└── config/
    └── builder.yaml      (Build Service 配置)
```

### 6.2 cmd/builder/main.go

```go
func main() {
    cfg := loadConfig("config/builder.yaml")
    db := connectDB(cfg.Database)

    // AMQP 连接 (带自动重连)
    mqConn := mq.NewConnection(cfg.RabbitMQ.URL, mq.WithReconnect(true))
    defer mqConn.Close()

    // 声明 exchange + queues (幂等)
    mq.DeclareTopology(mqConn)

    // Worker pool
    pool := build.NewWorkerPool(build.WorkerPoolConfig{
        DB:             db,
        RepoBasePath:   cfg.Git.RepoBasePath,
        OutputBasePath:  cfg.Build.OutputPath,
        TmpBasePath:    cfg.Build.TmpPath,
        ThemesDir:      cfg.Template.ThemesDir,
        WorkerCount:    cfg.Build.WorkerCount,     // 4
        BuildTimeout:   cfg.Build.Timeout,          // 5min
    })

    // AMQP Consumer
    consumer := build.NewBuildConsumer(mqConn, db, pool)

    // Graceful shutdown
    ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
    defer cancel()

    log.Println("[builder] starting build service...")
    consumer.Start(ctx)
    <-ctx.Done()
    log.Println("[builder] shutting down...")
    pool.Shutdown()
}
```

### 6.3 Executor 流程

```go
func (e *Executor) Execute(ctx context.Context, msg BuildMessage) error {
    // 0. 更新 DB 状态
    e.db.Model(&BuildJob{}).Where("id = ?", msg.BuildJobID).
        Updates(map[string]interface{}{"status": "running", "worker_id": e.workerID, "started_at": time.Now()})

    start := time.Now()

    // 1. 获取 tenant 配置
    tenant, err := e.loadTenant(msg.TenantID)
    if err != nil {
        return e.fail(msg, "加载租户配置失败: "+err.Error())
    }

    // 2. 获取 git provider (local or remote)
    provider, err := gitrepo.NewProvider(tenant, e.repoBasePath)
    if err != nil {
        return e.fail(msg, "初始化 git provider 失败: "+err.Error())
    }

    // 3. Checkout 到工作目录
    workDir, cleanup, err := provider.Checkout(msg.CommitHash)
    if err != nil {
        return e.fail(msg, "git checkout 失败: "+err.Error())
    }
    defer cleanup()

    // 4. 构建 SSG (带 timeout)
    buildCtx, buildCancel := context.WithTimeout(ctx, e.buildTimeout)
    defer buildCancel()

    ssgCfg := e.buildSSGConfig(workDir, tenant)
    builder := render.NewSSGBuilder(e.db, ssgCfg)
    result, err := e.runBuildWithRecovery(buildCtx, builder, msg)
    if err != nil {
        return e.fail(msg, err.Error())
    }

    // 5. 原子替换输出目录
    if err := e.atomicSwap(tenant.Slug, workDir); err != nil {
        return e.fail(msg, "输出目录替换失败: "+err.Error())
    }

    // 6. 标记成功
    duration := time.Since(start)
    e.db.Model(&BuildJob{}).Where("id = ?", msg.BuildJobID).Updates(map[string]interface{}{
        "status":       "success",
        "pages_built":  result.PagesBuilt,
        "output_commit": msg.CommitHash,
        "duration_ms":  duration.Milliseconds(),
        "finished_at":  time.Now(),
    })

    // 7. 发送成功通知
    e.notifier.NotifySuccess(msg.TenantID, msg.BuildJobID, result)

    return nil
}

// panic recovery 包装
func (e *Executor) runBuildWithRecovery(ctx context.Context, builder *render.SSGBuilder, msg BuildMessage) (result *render.BuildResult, err error) {
    defer func() {
        if r := recover(); r != nil {
            err = fmt.Errorf("构建过程发生严重错误: %v", r)
        }
    }()

    ch := make(chan struct{ *render.BuildResult; error }, 1)
    go func() {
        defer func() {
            if r := recover(); r != nil {
                ch <- struct{ *render.BuildResult; error }{nil, fmt.Errorf("panic: %v", r)}
            }
        }()
        res, err := builder.Build(render.BuildRequest{
            TenantID:    msg.TenantID,
            ContentIDs:  msg.ContentIDs,
            FullRebuild: msg.FullRebuild,
        })
        ch <- struct{ *render.BuildResult; error }{res, err}
    }()

    select {
    case <-ctx.Done():
        return nil, fmt.Errorf("构建超时 (超过 %v)", e.buildTimeout)
    case r := <-ch:
        return r.BuildResult, r.error
    }
}
```

### 6.4 错误解析 — 友好提示

```go
// internal/build/error_parser.go

// ParseBuildError 将原始错误转为创作者友好的描述
func ParseBuildError(err error) *FriendlyError {
    msg := err.Error()

    // 模板语法错误
    // "template: blog/layouts/partials/header.html:12: unexpected '}' in command"
    if m := templateErrRe.FindStringSubmatch(msg); m != nil {
        return &FriendlyError{
            File:    m[1],
            Line:    atoi(m[2]),
            Title:   "模板语法错误",
            Detail:  fmt.Sprintf("文件 %s 第 %s 行: %s", m[1], m[2], m[3]),
            Hint:    "请检查模板中的 {{ }} 标签是否正确闭合",
        }
    }

    // Markdown 渲染错误
    if strings.Contains(msg, "goldmark") {
        return &FriendlyError{
            Title:  "Markdown 渲染错误",
            Detail: msg,
            Hint:   "请检查 Markdown 格式是否正确",
        }
    }

    // git 错误
    if strings.Contains(msg, "git") || strings.Contains(msg, "repository") {
        return &FriendlyError{
            Title:  "Git 仓库错误",
            Detail: msg,
            Hint:   "请检查 Git 仓库连接是否正常",
        }
    }

    return &FriendlyError{
        Title:  "构建失败",
        Detail: msg,
        Hint:   "请联系管理员",
    }
}
```

## 7. 通知系统

### 7.1 失败通知示例

```json
{
  "type": "failure",
  "title": "模板构建失败",
  "detail": "文件: partials/header.html\n行号: 12\n错误: unexpected \"}\" in template\n\n最近成功版本仍在线上。\n请修正模板后重新保存。"
}
```

### 7.2 前端 API

```
GET  /api/v1/creator/notifications?unread=true
GET  /api/v1/creator/notifications/unread-count
PUT  /api/v1/creator/notifications/:id/read
GET  /api/v1/creator/builds?page=1&per_page=20
GET  /api/v1/creator/builds/:id
POST /api/v1/creator/builds/:id/rollback
```

## 8. 回退机制

### 8.1 自动回退 (默认)

构建失败时 `public/@slug/` 不被替换 → 上一个成功版本自动保留在线上。
**零操作回退** — 创作者不需要做任何事。

### 8.2 手动回退 (模板回退)

```
POST /api/v1/creator/builds/:id/rollback

1. 查 build_jobs 找到目标 build 的 output_commit
2. Local 模式: git checkout {commit} -- templates/ → git commit "rollback"
   Remote 模式: 提示创作者在外部 repo 执行 git revert
3. PublishBuildMessage(tenantID, "rollback", newCommitHash)
   → priority=1, 最高优先级
```

### 8.3 内容版本回退

```
POST /api/v1/creator/contents/:id/rollback

1. 查 content_versions 找到目标版本的 commit_hash
2. git show {commit}:content/markdown/{uuid}/body.md
3. git checkout {commit} -- content/markdown/{uuid}/body.md
4. git commit -m "rollback content {uuid} to version {v}"
5. 更新 contents 表
```

## 9. API 变更清单

### 9.1 API Server 新增/修改

| 端点 | 方法 | 说明 |
|------|------|------|
| `/creator/builds` | GET | 构建历史列表 |
| `/creator/builds/:id` | GET | 构建详情 (含错误日志) |
| `/creator/builds/:id/rollback` | POST | 回退到指定构建版本 |
| `/creator/notifications` | GET | 通知列表 |
| `/creator/notifications/:id/read` | PUT | 标记已读 |
| `/creator/notifications/unread-count` | GET | 未读数 |
| `/creator/settings/git` | GET | 获取 git 绑定信息 |
| `/creator/settings/git` | PUT | 配置外部 git 绑定 |
| `/creator/settings/git/verify` | POST | 验证 git 连接 |
| `/creator/settings/git/sync` | POST | 手动同步并构建 |
| `/webhooks/git` | POST | Git webhook 接收 (public) |
| `/creator/templates/*path` | PUT | 修改: git commit + publish build msg |
| `/creator/contents/:id/markdown` | PUT | 修改: git commit |
| `/creator/contents/:id/versions` | GET | 修改: 返回 commit_hash |
| `/creator/themes/activate` | PUT | 修改: publish build msg |

### 9.2 Build Service — 仅 AMQP 消费

Build Service 不暴露 HTTP。通过 RabbitMQ 消费消息、MySQL 读写状态。

可选: `/health` + `/metrics` 端点用于监控。

## 10. 前端页面

### 10.1 构建历史 `/creator/builds`

```
┌─────────────────────────────────────────────────────┐
│  构建历史                                            │
├─────────────────────────────────────────────────────┤
│                                                     │
│  ● #128  成功   发布文章       12页  1.2s   5分钟前  │
│  ✕ #127  失败   模板编辑       —     —      10分钟前 │
│    │  partials/header.html:12 — unexpected "}"      │
│    │  [查看详情]  [回退到 #126]                       │
│  ● #126  成功   主题切换       12页  2.1s   1小时前  │
│  ● #125  成功   发布文章       11页  0.8s   2小时前  │
│  ○ #124  进行中 发布文章       —     —      刚刚     │
│                                                     │
│                   [加载更多]                          │
└─────────────────────────────────────────────────────┘
```

### 10.2 Git 绑定设置 `/creator/settings`

```
┌─────────────────────────────────────────────────────┐
│  Git 仓库绑定                                        │
├─────────────────────────────────────────────────────┤
│                                                     │
│  模式: ○ 内置 (CMS 管理)  ● 外部 Git 仓库           │
│                                                     │
│  仓库地址: [git@github.com:alice/my-blog.git    ]   │
│  分支:     [main                                 ]   │
│                                                     │
│  Deploy Key (添加到你的 Git 仓库):                    │
│  ┌──────────────────────────────────────────────┐   │
│  │ ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKG...  │   │
│  │                                    [复制]     │   │
│  └──────────────────────────────────────────────┘   │
│                                                     │
│  Webhook URL:                                        │
│  ┌──────────────────────────────────────────────┐   │
│  │ https://cms.example.com/api/v1/webhooks/...  │   │
│  │                                    [复制]     │   │
│  └──────────────────────────────────────────────┘   │
│                                                     │
│  状态: ● 已连接  上次同步: 2 分钟前                    │
│                                                     │
│  [验证连接]  [同步并构建]                              │
└─────────────────────────────────────────────────────┘
```

### 10.3 模板编辑器增强

保存 → 语法检查 → git commit → 自动构建 → 底部状态栏显示进度

### 10.4 通知铃铛

Header 右上角通知图标，显示未读数。点击展开通知列表。

## 11. 实施阶段

### Phase A: 基础设施 + Migration
- [ ] RabbitMQ docker-compose 配置
- [ ] 创建 `pkg/mq/` — AMQP 连接管理、发布、消费封装
- [ ] 创建 `pkg/gitrepo/` — GitProvider 接口、local 实现、remote 实现、工厂
- [ ] 创建 migration 006: build_jobs, build_notifications, content_versions.commit_hash
- [ ] 迁移现有内容文件到 local git repo 结构
- [ ] 迁移现有模板文件到 local git repo 结构
- [ ] 单元测试: gitrepo CRUD, MQ publish/consume

### Phase B: Build Service
- [ ] 创建 `internal/build/` — consumer.go, worker.go, executor.go, notifier.go
- [ ] 创建 `cmd/builder/main.go` — 独立进程入口
- [ ] Executor: git checkout → SSG build → atomic swap
- [ ] 错误解析: 模板/Markdown 错误 → 友好通知
- [ ] 构建失败: 保留旧版 + nack/DLX 重试 + 写 notification
- [ ] 集成测试: 发布消息 → 消费 → 构建 → 输出

### Phase C: API 改造
- [ ] 模板保存: 改为 git commit + PublishBuildMessage
- [ ] 内容保存: 改为 git commit
- [ ] 主题切换: 新增 PublishBuildMessage
- [ ] 新增: builds API, notifications API, rollback API
- [ ] 新增: Git webhook 接收器
- [ ] 新增: Git 绑定设置 API
- [ ] 移除: 旧的内存 BuildScheduler
- [ ] MQ 故障降级: mq_failed 补偿任务

### Phase D: 前端
- [ ] 构建历史页面
- [ ] 通知系统 (铃铛 + 列表)
- [ ] 模板编辑器: 构建状态指示
- [ ] Git 绑定设置页面
- [ ] 内容版本: 显示 commit hash, diff 对比

### Phase E: 优化 (后续)
- [ ] 增量构建 (git diff 找变更文件)
- [ ] CDN 缓存清理 webhook
- [ ] Build Worker 容器化 (K8s Job)
- [ ] 双向 git 同步 (CMS 编辑 → push 到外部 repo)
- [ ] RabbitMQ 集群 / quorum queue

## 12. 关键技术选型

| 决策点 | 选择 | 替代方案 | 理由 |
|--------|------|----------|------|
| 消息队列 | RabbitMQ (AMQP 0-9-1) | Kafka, NATS, Redis Stream | AMQP 协议标准；原生 priority queue, DLX, publisher confirm；Go 生态成熟 (`amqp091-go`)；Management UI 开箱即用；千万级消息/天验证 |
| 版本管理 | go-git (双模: local + remote) | 数据库存版本 | 天然 diff/blame/log；local 模式开发友好；remote 模式对接 GitHub/GitLab 生态 (如 Vercel) |
| 进程隔离 | 独立二进制 | Docker container, K8s Job | 当前阶段最简；未来可轻松容器化 |
| 持久化记录 | MySQL build_jobs 表 | — | 构建历史/查询/通知需要关系型存储；与现有 DB 统一 |
| 原子替换 | os.Rename | symlink swap | rename 在同一文件系统是原子操作 |

## 13. 容量估算

| 指标 | 1000 创作者 | 10 万创作者 | 1000 万创作者 |
|------|-------------|-------------|---------------|
| 日构建数 | ~5,000 | ~500,000 | ~50,000,000 |
| MQ 消息 QPS (入) | ~0.06 | ~6 | ~600 |
| Worker 数 | 4 (单机) | 20 (4台) | 200+ (50台) |
| 平均构建耗时 | 2s | 2s | 2s |
| Worker 吞吐 | 120/min | 600/min | 6000/min |
| RabbitMQ 节点 | 1 (单机) | 3 (集群) | 3-5 (quorum) |
| Git 存储 | ~10GB | ~1TB | ~100TB (需分布式存储) |

**水平扩展路径**: Build Worker 是无状态的 → 增加实例即可。RabbitMQ 竞争消费者模式天然支持多消费者。Git 存储到 100TB 级需引入分布式文件系统或对象存储。

## 14. Go 依赖新增

```
go get github.com/rabbitmq/amqp091-go   # AMQP 0-9-1 客户端
go get github.com/go-git/go-git/v5      # 已添加
```
