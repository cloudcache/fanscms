# 文档索引

本文档目录同时包含**当前实现说明**、**设计/实施计划**和**历史评审记录**。请按下表状态选择可信来源；实现以代码与 `migrations/init.sql` 为准。

**状态说明**

- ✅ **Current** — 与当前代码一致，可作为实现依据。
- 🟡 **Design / Plan** — 设计或实施计划，可能尚未全部落地。
- 🗄 **Historical** — 历史记录，仅用于追溯，不代表现状。
- ⚠️ **Caveat** — 含已废弃/未实现章节，阅读时注意文首提示。

---

## 入门与部署

| 文档 | 状态 | 说明 |
|---|---|---|
| [../README.md](../README.md) | ✅ Current | 项目概览、快速开始、构建与测试 |
| [deployment.md](deployment.md) | ⚠️ Caveat | 早期 POC 部署步骤（仅 001–003 迁移），以 `deployment-v2-router.md` 为准 |
| [deployment-docker-server-builder.md](deployment-docker-server-builder.md) | ✅ Current | Docker / server / builder 部署 |
| [deployment-v2-router.md](deployment-v2-router.md) | ✅ Current | Router + Caddy 多租户部署 |
| [test-plan.md](test-plan.md) | ✅ Current | 测试计划总览 |

## API 与需求

| 文档 | 状态 | 说明 |
|---|---|---|
| [api.md](api.md) | ⚠️ Caveat | 覆盖核心 API；钱包/提现/构建/导入/购买等新域尚未补全 |
| [software-requirements-specification-cmmi3.md](software-requirements-specification-cmmi3.md) | ✅ Current | 软件需求规格（CMMI3） |
| [content-architecture-hugo-native.md](content-architecture-hugo-native.md) | ✅ Current | Hugo 原生内容架构 |

## 架构与核心设计

| 文档 | 状态 | 说明 |
|---|---|---|
| [multi-tenant-platform-architecture.md](multi-tenant-platform-architecture.md) | ⚠️ Caveat | 宏观架构仍有效；第 5 节 WASM/AES 加密内容系统**从未实现**，实际为服务端门控 + 模糊替换 |
| [cms-router-design-v1.md](cms-router-design-v1.md) | ✅ Current | Router 设计 |
| [theme-fallback-architecture.md](theme-fallback-architecture.md) | ✅ Current | 主题回退机制 |
| [template-engine.md](template-engine.md) | ✅ Current | Go 模板引擎 |
| [creator-system.md](creator-system.md) | ✅ Current | 创作者体系 |
| [build-system-design-v2.md](build-system-design-v2.md) | ✅ Current | 构建系统设计 |
| [build-system-db-integration.md](build-system-db-integration.md) | ✅ Current | 构建系统 DB 集成 |
| [build-trigger-and-moderation-design.md](build-trigger-and-moderation-design.md) | 🟡 Design | 构建触发与审核 |
| [creator-plan-and-visitor-subscription-design.md](creator-plan-and-visitor-subscription-design.md) | ✅ Current | 创作者套餐与访客订阅 |
| [tenant-workspace-and-monetization-change-design.md](tenant-workspace-and-monetization-change-design.md) | ✅ Current | 工作区与变现变更设计（含落地清单） |

## 功能设计与计划

| 文档 | 状态 | 说明 |
|---|---|---|
| [rbac-capability-plan-implementation-spec.md](rbac-capability-plan-implementation-spec.md) | ✅ Current | RBAC 能力实现说明 |
| [rbac-capability-plan-test-plan.md](rbac-capability-plan-test-plan.md) | ✅ Current | RBAC 测试计划 |
| [import-tool-and-platform-subsite-design.md](import-tool-and-platform-subsite-design.md) | ✅ Current | 导入工具与平台子站 |
| [import-tool-implementation-spec.md](import-tool-implementation-spec.md) | ✅ Current | 导入工具实现说明 |
| [import-tool-test-plan.md](import-tool-test-plan.md) | ✅ Current | 导入工具测试计划 |
| [multilang-caddy-subsite-design.md](multilang-caddy-subsite-design.md) | ✅ Current | 多语言 Caddy 子站设计 |
| [multilang-caddy-subsite-implementation-spec.md](multilang-caddy-subsite-implementation-spec.md) | ✅ Current | 多语言实现说明 |
| [multilang-caddy-subsite-test-plan.md](multilang-caddy-subsite-test-plan.md) | ✅ Current | 多语言测试计划 |
| [design-ling-wallet.md](design-ling-wallet.md) | ✅ Current | 灵钱包设计 |
| [design-paid-content-v2.md](design-paid-content-v2.md) | ✅ Current | 付费内容 v2 |
| [cloudflare-r2-paid-blur-design.md](cloudflare-r2-paid-blur-design.md) | 🟡 Design | R2 付费模糊方案 |
| [admin-password-template-assist-design.md](admin-password-template-assist-design.md) | 🟡 Design | 管理员密码模板辅助 |
| [creator-subsite-plan-v3.md](creator-subsite-plan-v3.md) | 🟡 Plan | 创作者子站计划 |
| [frontend-template-ssg-plan.md](frontend-template-ssg-plan.md) | 🟡 Plan | 前端模板 SSG 计划 |
| [cloudcannon-hugo-implementation-roadmap.md](cloudcannon-hugo-implementation-roadmap.md) | 🟡 Plan | Hugo 兼容路线图 |
| [cloudcannon-hugo-gap-analysis.md](cloudcannon-hugo-gap-analysis.md) | ⚠️ Caveat | 差距分析低估模板函数数量（文档称 ~45，实际已远超），仅作背景参考 |
| [platform-theme-review-and-creator-strategy.md](platform-theme-review-and-creator-strategy.md) | 🗄 Historical | 平台主题与创作者策略评审 |
| [multi-tenant-hugo-control-and-monetization-review.md](multi-tenant-hugo-control-and-monetization-review.md) | 🗄 Historical | 多租户 Hugo 控制与变现评审 |

## 评审与修复记录

| 文档 | 状态 | 说明 |
|---|---|---|
| [reviews/README.md](reviews/README.md) | ✅ Current | 评审总览 + **修复状态（2026-12-09 更新）** |
| [reviews/12-production-readiness.md](reviews/12-production-readiness.md) | ✅ Current | 生产就绪评审与阶段状态 |
| [reviews/03-database.md](reviews/03-database.md) | ✅ Current | 数据库问题（含已修复标记） |
| [reviews/04-api-interface.md](reviews/04-api-interface.md) | ✅ Current | API 边界问题与修复状态 |
| [reviews/06-code-correctness.md](reviews/06-code-correctness.md) | ✅ Current | 代码正确性（含修复状态） |
| [reviews/07-security.md](reviews/07-security.md) | ✅ Current | 安全评审（含修复状态） |
| [reviews/09-journey-review.md](reviews/09-journey-review.md) | ✅ Current | 全链路走查 |
| [reviews/10-creator-center-review.md](reviews/10-creator-center-review.md) · [中文](reviews/10-创作者中心深度审查.md) | ✅ Current | 创作者中心深度评审（已标注修复） |
| [reviews/11-rbac-collab-curation-design.md](reviews/11-rbac-collab-curation-design.md) | ✅ Current | RBAC / 协作 / 策展实现说明 |
| [review-fix-plan.md](review-fix-plan.md) | 🗄 Historical | 2026-04 修正方案，已被 `reviews/` 后续报告取代 |
| [caddy-integration-error-analysis-and-fix-plan.md](caddy-integration-error-analysis-and-fix-plan.md) | 🗄 Historical | Caddy 集成问题分析 |

---

> 维护约定：新增功能设计文档请标注状态；评审文档在问题闭环后补充「修复状态」小节；`README.md` 与 `CHANGELOG.md` 随版本/批次更新。
