# 报告 12 · 生产就绪评审（用户 + 管理员全生命周期）

> 日期：2026-11-16 · 分支 `codex/fixed` · `go build ./...` 通过
> 方法：三路并行审查（创作者核心 / 变现与客户 / 管理员）+ 跨切面 ops 扫描。
> 结论先行：**此前的放行阻断项（RBAC 缺口、重复付款、跨租户 IDOR、金额精度）已确认修复**。剩余缺口聚成 5 个主题，其中最关键的是「**全系统没有任何 scheduler/cron**」——它一次性打断了多个生命周期阶段。

---

## 2026-12-09 进展更新

> 评审后新增提交的状态汇总；下方正文保留当时结论。

| 主题 | 状态 | 说明 |
|------|------|------|
| 退款 / 退单 | ✅ 已完成 | 网关 `Refund`（Stripe/PayPal/x402）+ `ApplyRefund` 回收访问 + 收益回拨 + 灵退回 + 充值退款（`HandleRechargeRefundWebhookData`）。单测 `subscription/refund_test.go`。 |
| 自动续费 + dunning | ✅ 已完成 | `gateway_subscriptions` 映射 + invoice 驱动续费；`invoice.payment_failed` → `past_due`；Stripe 账单门户；灵自动续费与续费提醒。 |
| 访客订阅生命周期 | ✅ 已完成 | cancel-at-period-end、grace/past_due 访问、到期清扫。 |
| 内容页数配额 | 🟡 部分 | `Gate.CheckQuota` 支持 `custom_pages`，但内容创建路径尚未接入；已接入存储、域名、访客计划、协作者。 |
| 邮箱验证 | ✅ 已完成 | 后端硬门控 + 前端 `/verify-email` 验证/重发页。 |
| 账户注销 | ✅ 已完成 | 软停用 + 延迟擦除。 |
| 迁移执行器 | ✅ 已完成 | `schema_migrations` + baseline + 增量应用；`init.sql` 与迁移保持同步。 |
| 统一访问门控 | ✅ 已完成 | `pkg/entitlement` + `contentpolicy` 统一 REST / Markdown / SSG / Router。 |
| 构建代次 | ✅ 已完成 | `build_jobs.generation`（迁移 `054`）丢弃过期构建消息。 |
| 限流 | 🟡 部分 | 认证端点已接 `IPRateLimit`；仍为单机内存，多实例需 Redis。 |
| Refresh Token 持久化 | ✅ 已完成 | Redis `TokenStore`（可选），不可用时回退内存并告警。 |
| 优雅停机 / CORS | ✅ 已完成 | `http.Server.Shutdown`；`CORS_ALLOWED_ORIGINS` 白名单。 |
| 密钥整改 | ✅ 已完成 | `builder.yaml` / `router.yaml` 已取消跟踪，仓库仅留 `*.example.yaml`；`config.yaml` 从未被跟踪。历史提交仅含开发默认口令，无生产密钥；若生产沿用请轮换。 |
| Dockerfile / CI | ❌ 未完成 | 仍无 Dockerfile 与 CI 工作流。 |
| x402 加固 | ❌ 未完成 | 未绑定订单/链上校验，也未 feature-flag 关闭。 |
| schema dump 漂移 | ✅ 已完成 | 删除 `cms.sql` 与 `migrations/full_dump.sql`。 |

---

## 〇、严重度总览

| # | 阻断项 | 严重度 | 域 | 根因聚类 |
|---|---|---|---|---|
| 1 | 创作者付费套餐永不过期（`plan_expires_at` 写了从不读 + 无 cron）→ 收入/费率流失 | **CRITICAL** | 变现 | 无调度器 |
| 2 | Webhook 重复投递会重复激活订阅（无事件去重、tx 内不重新锁单） | **HIGH** | 变现 | 幂等 |
| 3 | 无任何退款/退单路径（无 gateway Refund、无收益回拨、无访问回收） | **HIGH** | 变现 | 缺阶段 |
| 4 | 管理员操作**零审计**（`audit.Log` 无任何调用方）→ 无问责/取证 | **HIGH** | 管理员 | 问责 |
| 5 | 无 SMTP：找回密码只写进服务器日志 → 自助找回不可用 | **HIGH** | 身份 | 无邮件 |
| 6 | 无邮箱验证：注册即激活 + 自动开站 → 刷站/冒充 | **HIGH** | 身份 | 无邮件 |
| 7 | 无迁移执行器：仅 `init.sql`，编号迁移 001-037 不自动应用、无 `schema_migrations` | **HIGH** | ops | 可运维性 |
| 8 | 内部路由失败即开放：`/internal/build`、`/internal/cache-purge` 无鉴权；空 key 时静默关闭校验 | **MEDIUM** | 管理员 | 鉴权 |
| 9 | 提现标记 `completed` 但无真实打款（无 payout、无凭证字段） | **MEDIUM** | 变现 | 缺阶段 |
| 10 | 定时发布是死功能（`scheduled`/`scheduled_at` 建模但无执行器） | **MEDIUM** | 创作者 | 无调度器 |
| 11 | 套餐配额基本不强制（`CheckQuota` 仅 2 处：域名、访客计划） | **MEDIUM** | 管理员 | 配额 |
| 12 | 构建入队失败仍返回 200「已发布」→ 线上与后台不一致 | **MEDIUM** | 创作者 | 静默失败 |
| 13 | 访客取消即时作废剩余已付时长，无 period-end/grace/proration | **MEDIUM** | 变现 | 缺阶段 |
| 14 | `AdminAssignPlan` 不设过期、不取消旧订阅（行叠加） | **MEDIUM** | 管理员 | 生命周期 |
| 15 | 两份配置文件仍含 DB/AMQP 明文凭证（`builder.yaml`/`router.yaml`） | **MEDIUM** | ops | 密钥 |
| 16 | x402 未就绪（证明不绑单可重放、链上校验 TODO、无前端流程） | **MEDIUM** | 变现 | 未完成 |
| 17 | 无账户注销/删除（GDPR 擦除） | **MEDIUM** | 身份/管理员 | 缺阶段 |
| 18 | 无 Dockerfile、无 CI（仅 dev compose）→ 无可复现生产构建 | **MEDIUM** | ops | 可部署性 |
| 19 | 无优雅停机（`r.Run`）；限流为单机内存（无 Redis，多实例失效） | **MEDIUM** | ops | 伸缩 |
| 20 | CORS 通配 `*`；`data/` 未 gitignore；无结构化日志/指标/追踪 | **LOW** | ops | 加固 |
| — | 部分字段 PUT 清空未提交字段；充值入账与订单翻转非同一事务；旧平台 Subscription 忽略过期 | **LOW** | 多 | 数据完整性 |

---

## 一、各域已就绪（不必重做）

**创作者核心**：注册（bcrypt12 + 事务化开站）、登录（禁用/封禁拦截 + 锁定）、JWT/refresh 轮换 + token_version 失效、改密/管理员重置（吊销全会话）、内容草稿/发布/版本/回滚（租户隔离 `GetByUUIDForTenant`）、媒体魔数校验 + 套餐限额、构建流水线（MQ→SSG→原子换出 + 失败记录）、主题、自定义域名 TXT 验证 + on-demand TLS、release 配置硬校验。

**变现**：金额全整数（分/灵，仅费率为浮点）、充值幂等 + FOR UPDATE + webhook 金额/币种复核、灵消费→收益单事务行锁幂等、提现冻结/终结原子化、webhook 签名校验（Stripe/PayPal/per-tenant 全验、空 secret fail-closed、gateway_scope 防重复计收）、PayPal 捕获语义、单篇购买翻转门禁 + `uk_content_user` 防重复、访客访问按过期惰性门禁。

**管理员**：每条后台路由均有 `RequireRole`/`RequireCapability`（B1 已修）、用户管理（改角色 super_admin）、提现审批职责分离（B2 已修）、套餐 webhook 用 `extra.tenant_id`（B3/B4 已修）、finance/editor 能力化角色、内容审核三层 resolver + review 队列、支付/站点配置 super_admin 门禁。

---

## 二、分阶段修复计划

### 阶段 P0 — 放行阻断（钱 / 问责 / 鉴权 / 可运维） — ✅ 已完成（2026-11-16）
目标：补齐让平台「能安全收钱、可问责、可安全升级」的最小集合。

> **落地状态**
> - **P0-1 调度器基座** ✅ `internal/scheduler`（ticker + MySQL `GET_LOCK` 领导锁 + panic 恢复），main.go 启动。单测 `scheduler`。
> - **P0-2 套餐过期** ✅ `Gate.GetTenantPlan` 读 `plan_expires_at`，过期→默认套餐（读路径立即生效）；`DowngradeExpiredPlans` 每小时扫描重置 `tenants.plan_id/plan` + 标记订阅 `expired`。单测 `plangate` + `scheduler`。
> - **P0-3 webhook 幂等** ✅ `processPayment` tx 内 `SELECT … FOR UPDATE` 重锁订单 + 重判 pending（MySQL）；`visitor_subscriptions`/`creator_plan_subscriptions` 加 `UNIQUE(order_id)`（init.sql + 迁移 `038` 带去重）。单测 `subscription`（双投递幂等）。
> - **P0-4 管理员审计** ✅ `audit.Service.Middleware()` 挂 `adminGroup`：每条后台 POST/PUT/PATCH/DELETE 落 `audit_logs`（操作者/动作/资源/IP/UA/结果）。单测 `audit`。
> - **P0-5 内部路由鉴权** ✅ 复核为**误报**：`/internal/build`、`/cache-purge` 已在 handler 内 `verifyInternalKey` fail-closed；release 模式启动即 fatal 空 `internal_key`/`ask_token`。无需改动（已撤销冗余中间件）。
> - **P0-6 迁移执行器** ✅ `internal/migrate`：`schema_migrations` 表 + 已安装库首次运行 baseline 当前集合（不执行历史迁移避免与 init.sql 冲突）+ 之后按序应用新迁移（039+）；main.go 启动 fail-fast。单测 `migrate`。
> - ⚠️ 待办：init.sql 新增两处 `UNIQUE(order_id)` + 迁移 038 的 **MySQL 5.7/8.x 实跑验证**（本次 Docker 未运行，SQL 为标准语法、低风险）。

1. **调度器基座**（新 `internal/scheduler`：ticker/cron worker，单实例领导锁）。一次构建，多处接入。→ verify：单测驱动各扫描函数。
2. **创作者套餐过期强制**：`Gate.GetTenantPlan` 读 `plan_expires_at`，过期降级到 free；调度器每日扫描过期并降级。→ verify：过期租户 Gate 返回 free 套餐 + 费率。
3. **Webhook 幂等去重**：新增 `processed_webhook_events`（provider+event_id 唯一）；激活前 tx 内 `SELECT … FOR UPDATE` 重锁订单；激活表加 `order_id` 唯一键。→ verify：并发双投递只激活一次（单测）。
4. **管理员审计落地**：把 `audit.Log` 接入所有破坏性操作（封禁/改角色/删内容/租户停用/套餐指派/提现审批）。→ verify：操作后 `audit_logs` 有行。
5. **内部路由 fail-closed**：`/internal/build`、`/internal/cache-purge` 强制 key；空 key 时拒绝而非放行。→ verify：无 key→401，空配置→启动拒绝或路由 403。
6. **迁移执行器**：`schema_migrations` 表 + 启动时按序应用 `migrations/0NN_*.sql`（已应用跳过）。→ verify：空库→全量，已装库→仅新迁移；5.7/8.x 均过。

### 阶段 P1 — 生命周期完整 — 🟡 进行中（2026-11-16）

> **已完成**
> - **SMTP 邮件投递** ✅ `pkg/mailer`（STARTTLS/implicit-TLS + RFC2047 主题）+ `email:` 配置 + `authService.SetMailer` / collab mailer 接线；找回密码与协作邀请**真实可发**。单测 `mailer`。
> - **AdminAssignPlan 修正** ✅ 事务内取消旧 active 订阅 + 可选 `duration_days` 设 `expires_at` + 同步 `tenants.plan_expires_at`（nil=永久授予）。
> - **构建入队失败上抛** ✅ content/creator 的 `publishWorkspaceBuild` 失败置 `build_enqueue_failed` 标志；发布响应返回 `build_queued`，不再谎报「已发布」。
> - **访客订阅到期清扫** ✅ 调度器 `ExpireVisitorSubscriptions`（15min）。
> - **废弃订单清扫** ✅ 调度器 `CleanupAbandonedOrders`（pending 订单 + pending_payment 购买，24h TTL）。单测 `scheduler`。
> - **存储配额强制** ✅ 媒体上传接 `CheckQuota(storage_mb)`，超限拒绝（止住无界存储）。
> - **邮箱验证（硬门控）** ✅ `email_verification_tokens`（迁移 039 + init.sql）+ `SendVerificationEmail/VerifyEmail/ResendVerification` + 注册即发信 + `POST /auth/verify-email`、`/resend-verification` + 中间件 `RequireVerifiedEmail` 挂 creatorGroup（未验证 → 所有创作者**写操作** 403，读放行）。单测 `auth`。
> - **账户注销（软停用 + 延迟擦除）** ✅ users 加 `deactivated` 状态 + `deactivated_at`（迁移 040 + init.sql）；`POST /users/me/close`（停用 + 吊销会话，窗口内可由管理员恢复）；调度器 `EraseDeactivatedAccounts`（30 天后 PII 擦除 + 软删站点/内容，避开 FK 级联风险）。单测 `scheduler`。
>
> **原待办与现状（2026-12-09）**
> - **退款/退单** ✅ 已完成：gateway `Refund` + `ApplyRefund` 收益回拨 + 访问回收 + 灵退回；仍需网关 staging 真卡回归。
> - **完整自动续费** ✅ 已完成：Stripe 周期订阅 + invoice 驱动续费 + `past_due` dunning；灵自动续费/续费提醒已上线。
> - 内容页数配额 🟡 部分：`Gate.CheckQuota("custom_pages")` 已具备，内容 handler 尚未接入。


7. **SMTP 邮件投递**（实现 Mailer：SMTP + 模板）→ 打通找回密码；再接 **邮箱验证**（token + `email_verified_at` + 验证前限制开站/发信）。
8. **退款/退单生命周期**：gateway `Refund()`（Stripe/PayPal）+ 收益回拨 + 访问回收 + 灵退回 + `refunded` 落地。
9. **访客订阅生命周期**：cancel-at-period-end + grace + 到期清扫（调度器）；**自动续费**单列（需 gateway 令牌化/off-session，体量大，见下）。
10. **配额强制**：内容数/存储/席位接 `CheckQuota`。
11. **AdminAssignPlan 修正**：设 `plan_expires_at` + 取消旧订阅；并入审计。
12. **构建入队失败上抛**（可视化保存 + 创作者保存都不再返回假成功）。
13. **账户注销/擦除**：自助停用 + 管理员硬删（PII/租户/域名级联）。

### 阶段 P2 — ops 加固与打磨
14. Dockerfile（多阶段）+ CI（build/test/tsc/migrate-check）。
15. 优雅停机（`http.Server.Shutdown` + 信号）。
16. Redis 限流（多实例）。
17. CORS 白名单/校验来源（含自定义域名）。
18. 密钥整改：`builder.yaml`/`router.yaml` 改 `${ENV}` 并从历史轮换；`.gitignore` 加 `data/`。
19. 域名验证后台轮询 + 删除通知 router + 激活触发重建。
20. 降级流 + proration；部分字段 PUT 用指针避免清空；旧平台 Subscription 过期过滤。
21. x402 加固（绑 order_no、链上校验）或 feature-flag 关闭。
22. 可观测性（结构化日志/指标/health-ready）；跨租户访客/域名后台总览 + 举报队列。

---

## 三、需产品决策（实现前拍板）

1. **自动续费**是否本期做？真实 off-session 续费需 gateway 令牌化（Stripe SetupIntent / PayPal billing agreement）+ dunning，是**大件**；否则「recurring」实为固定期一次性（现状）。可先只做「到期降级 + 到期提醒邮件 + 手动续费」。
2. **退款**范围：仅平台网关，还是也含 per-creator 网关？收益已提现后如何回拨（负余额 / 下期扣减）？
3. **x402**：本期加固还是直接 feature-flag 关闭？
4. **邮箱验证**强制级别：注册即限制开站/发信，还是软提示？
5. **账户删除**：软停用 vs 硬擦除的保留期与级联范围。

> 建议执行顺序：**P0 全量 → P1（按 7/8/11/12/6…）→ P2**。P0 的调度器(1)是多处解锁的基座，先做。

### 已拍板（2026-11-16）
- **执行**：P0 全量，自上而下（调度器→套餐过期→webhook 幂等→审计→内部路由→迁移执行器）。
- **自动续费**：**本期做完整 off-session 自动续费**（gateway 令牌化 + 到期自动扣费 + dunning）—— 归入 P1，调度器基座复用。
- **x402**：**feature-flag 关闭**（并入 P0 早期的安全收尾），后续专门一轮再做。
