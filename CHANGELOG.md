# Changelog

本项目尚未打语义化版本标签。以下按日期记录主要功能与修复；更细的提交历史见 `git log`。

格式参考 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)。

---

## [Unreleased] — 2026-12-09

### Added

- 新增 `pkg/entitlement` 与 `pkg/contentpolicy`，统一 REST API、Markdown 端点、Go SSG 与 Router 的页面/内容块访问判定（订阅、套餐等级、单篇购买、平台订阅）。
- 构建任务新增 `build_jobs.generation`（迁移 `054`）与 MQ 消息代次：合并入队时递增，Worker 丢弃过期消息，避免旧快照覆盖新产物。
- 新增邮箱验证页 `/verify-email`，支持验证令牌与重新发送验证邮件。
- 新增 `RequireActiveUser` 中间件：每次请求回查用户状态与角色，封禁/停用/改角色即时生效。
- 管理后台订单、内容、会员 Newsletter、个人资料、钱包充值等页面补充对应功能与状态展示。

### Changed

- 充值退款/退单（`HandleRechargeRefundWebhookData`）与网关退款路径补齐，退款后回收访问权限。
- 网关 Webhook 增加租户授权校验；内容购买改为事务化的 prepare/rollback，避免半成品订单。
- 提现打款补充凭证、参考号与确认时间；后台打款审批继续使用职责分离能力门控。
- 订阅状态统一纳入 `past_due`（宽限/逾期仍可访问），前后台展示一致。
- 访问门控默认隐藏支付宝/微信充值选项，仅保留已接入的 Stripe / PayPal。
- 维护型 CLI（`import-taxonomy-backfill`、`residual-contents`、`workspace-backfill`）从 `cmd/` 移至 `tools/`；全新安装不需要它们。

### Fixed

- 修复构建失败页面仍出现在列表/站点地图/RSS 的问题：失败页面从结构索引中剔除。
- Go SSG 在受保护页面上输出整页模糊预览（而不是仅模糊标记块），并为租户构建生成 `access-rules.json`。
- 修复套餐升级 Webhook 按 `creator_id` 解析租户导致升级错租户/不生效的问题（改按 `extra.tenant_id`）。
- 套餐升级增加方向守卫：暂不允许同价/降价切换（无 proration 前避免损失剩余付费时长）。

### Security

- 取消跟踪 `config/builder.yaml`、`config/router.yaml`（本地配置仅保留在磁盘），仓库只保留 `*.example.yaml` 模板；`config/config.yaml` 从未被跟踪。
- 全量扫描确认历史提交仅含开发默认口令 `cms_password`，无生产密钥。若生产环境沿用该默认口令，请轮换 MySQL / RabbitMQ 密码与 JWT secret。

### Removed

- 删除过时且与迁移集漂移的 `cms.sql` 与 `migrations/full_dump.sql`；`migrations/init.sql` 为唯一权威基线。
- 迁移执行器新增 `054` 的 schema 探测，已由 `init.sql` 初始化的库不会重复执行。

---

## 2026-12-01

### Added

- 会员数据分群与留存分析、会员 Webhook 投递日志与重试。
- Stripe 周期订阅：`gateway_subscriptions` 关联本地订阅，按 invoice 驱动续费，支持 `invoice.payment_failed` 进入 `past_due`（dunning）。
- 会员导入/导出与会员 Webhook。
- Newsletter 活动预览/编辑。

### Fixed

- 修复续费与取消冲突，明确区分平台会员与创作者。
- 修复重复 invoice 导致重复续费订单（按 invoice id 幂等）。
- 修复公开内容策展查询与平台发现流排序。

---

## 2026-11-30

### Added

- 会员标签、分群与 Newsletter。
- 灵（Ling）自动续费开关与续费提醒。
- Resend 邮件服务商支持；会员生命周期通知。
- 魔法链接登录与 Stripe 账单门户。
- 退款网关（Stripe/PayPal/x402）与收益回拨、访问回收、灵退回。
- 提现打款确认 UI。
- 定时发布、事务化组合编辑、文件路径包含校验。
- 上传大包体/zip 炸弹防护。

### Fixed

- 修复会员生命周期、退款与提现打款问题。
- 修复文章生命周期与编辑器安全缺口。

---

## 2026-11-29

### Added

- 生产就绪加固：调度器基座（`internal/scheduler`，MySQL 领导锁）、套餐过期降级、Webhook 幂等、管理员审计、迁移执行器。
- SMTP 邮件投递（找回密码、协作邀请）。
- 邮箱验证（迁移 `039`）与账户注销/延迟擦除（迁移 `040`）。
- 构建失败隔离与失败内容隔离，工作区修订稳定性改进。
- 访客订阅到期清扫、废弃订单清扫、存储配额强制。

---

## 2026-07

- 平台发现页、置顶策展。
- 媒体范围请求播放与运行期短代码注入。
- 创作者组合内容类型（compose content kinds）。

---

## 2026-06

- Hugo 兼容层：内容类型、singular taxonomy、front matter、分页与 `GetPage` 兼容、主题首页保留。
- SSG 数据库解耦、工作区/修订、导入工具、多语言与 Caddy 子站。
- RBAC 能力体系、协作者/租户成员、内容策展。
- 创作者套餐、访客订阅、灵钱包、法币金额转整数（分/灵）、付费内容 v2（模糊预览）。
- 数据库外键与钱包账本幂等唯一键（迁移 `029`/`030`）。
