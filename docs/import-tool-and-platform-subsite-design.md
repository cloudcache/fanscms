# 导入工具与平台官网子站详细设计

日期: 2026-04-08  
状态: Draft v1（先设计、后实现）

---

## 实施基线文档（编码前以此为准）

- RBAC + 创作者计划联动实施规格：`docs/rbac-capability-plan-implementation-spec.md`
- 导入工具实施规格：`docs/import-tool-implementation-spec.md`

执行顺序：

1. 先完成 RBAC + 创作者计划联动。  
2. 再启动导入工具编码。  

---

## 1. 背景与目标

本设计解决两件事：

1. 提供一套可扩展的内容导入工具，支持 `Hugo / Ghost / WordPress`，并重点处理三者导航配置差异。
2. 明确“自托管”定义：不是用户部署独立程序，而是**平台自身也作为一个创作者子站运行**，用来承载官网、功能介绍、计划页、文档与使用说明。

---

## 2. 设计范围

### 2.1 In Scope

- 导入工具的架构、数据流、API、任务模型、幂等与回滚策略。
- Hugo / Ghost / WordPress 的内容、媒体、分类标签、导航映射策略。
- 平台“官网+文档”子站的产品与技术落地方案。

### 2.2 Out of Scope（本阶段不实现）

- 100% 还原三方平台主题渲染行为。
- 全自动修复所有短代码/插件语法。
- WordPress 插件生态的完整兼容。

---

## 3. 核心原则

- 安全优先：导入文件、URL、HTML 一律先过安全检查。
- 可追溯：每条导入记录都可追踪到源数据与导入任务。
- 可回放：导入失败可重试，已导入可按任务回滚。
- 租户隔离：最终写入必须带 `tenant_id`，管理员只在查询层做“全局视图”。
- 兼容优先级：先保证“可用+可控”，再逐步提高“高保真”。

---

## 4. 总体架构

```mermaid
flowchart LR
  A["Upload (zip/json/xml)"] --> B["Source Detector"]
  B --> C["Adapter (Hugo/Ghost/WP)"]
  C --> D["Canonical Model Builder"]
  D --> E["Preflight Validator"]
  E --> F["Import Planner"]
  F --> G["Import Executor (Job)"]
  G --> H["DB + Media Storage"]
  G --> I["Import Mapping Ledger"]
  H --> J["Trigger Tenant Full Build"]
  G --> K["Import Report (warnings/errors)"]
```

---

## 5. 统一中间模型（Canonical Import Model）

导入器先把源数据转换为统一结构，再由执行器写入现有表：

- `SiteMeta`: 站点标题、描述、语言、时区、SEO 基础项。
- `NavTree`: 导航树（支持层级），导入到 `tenant.settings.navigation`（当前前端可降级为平铺）。
- `Posts`: 标题、slug、摘要、正文、状态、发布时间、作者映射、封面。
- `Taxonomy`: 分类、标签（保留源 slug 与 display name）。
- `Media`: 源 URL/文件、目标存储路径、hash、mime、尺寸。
- `Pages`: 关于页、计划页、文档页等静态内容。
- `Redirects`: 可选，先记录后续接入路由层。

---

## 6. 三类源系统的导航设计

### 6.1 Hugo

导航来源优先级：

1. `config/_default/menus.*`（yaml/toml/json）
2. 根配置 `config.toml|yaml|json` 下 `menu.main`
3. 内容前置参数（`menu`）补充

字段映射：

- `name/title` -> `label`
- `url/pageRef` -> `url`（`pageRef` 需先解析到站内路径）
- `weight` -> `order`
- `parent` -> 层级关系
- `params` -> `meta`（保留）

约束：

- 支持 2 层导航；超过 2 层记录 warning 并降级平铺。

### 6.2 Ghost

导航来源：

1. Ghost 导出 JSON 中的 settings/navigation（若存在）
2. 通过 Ghost Admin API 拉取 `navigation` / `secondary_navigation`（token 模式）
3. 都不可得时，按页面与置顶文章生成默认导航

说明：

- Ghost 导航不在主题里定义，因此主题包导入不等于导航导入。
- 保留 `primary/secondary` 分组，当前前端先展示 primary，secondary 进入 footer。

### 6.3 WordPress

导航来源优先级：

1. WXR 导出中的 `nav_menu` 与 `nav_menu_item`
2. WP REST API（`menus` 或兼容插件端点）
3. fallback：固定页（About/Docs/Pricing）自动建主导航

映射策略：

- `menu_item.title` -> `label`
- `menu_item.url` -> `url`
- `menu_order` -> `order`
- `menu_item_parent` -> 层级
- 链接到站内 post/page 时，先经 `slug 映射表` 重写成导入后的站内路径

### 6.4 导航字段级映射总表

| Canonical 字段 | Hugo | Ghost | WordPress |
|---|---|---|---|
| `label` | `name/title` | `navigation[].label` | `post_title` (`nav_menu_item`) |
| `url` | `url/pageRef` | `navigation[].url` | `_menu_item_url` 或目标 post/page permalink |
| `order` | `weight` | 数组原顺序 | `menu_order` |
| `parent` | `parent` | 暂不支持（多数为扁平） | `menu_item_parent` |
| `target` | `params.target` | `navigation[].target`（如可得） | `_menu_item_target` |
| `group` | 默认 `primary` | `primary/secondary` | 默认 `primary` |
| `meta` | `params` | 扩展字段 | item meta |

### 6.5 导航存储结构建议（兼容当前实现）

当前系统 `UpdateNavigationRequest` 为扁平 `{label,url}`。为兼容三方导入，建议升级为：

```json
{
  "navigation": [
    {
      "id": "nav_1",
      "label": "Docs",
      "url": "/docs",
      "order": 10,
      "group": "primary",
      "target": "_self",
      "children": [
        { "id": "nav_1_1", "label": "API", "url": "/docs/api", "order": 11, "group": "primary" }
      ],
      "meta": { "source": "hugo", "source_id": "menu.docs" }
    }
  ]
}
```

兼容策略：

- 读：若 `children/group/order` 缺失，按旧结构处理。
- 写：前端编辑器先只编辑一级菜单，保留扩展字段不丢失。
- 渲染：主题层先渲染 `group=primary`，`secondary` 放 footer。

---

## 7. 导入流程（任务化）

### 7.1 阶段 A：Preflight

- 解压安全检查（Zip Slip、超大文件、可执行文件、符号链接）。
- 格式识别（Hugo/Ghost/WP）与版本探测。
- 生成兼容报告：
  - 可导入项数量
  - 不支持语法清单
  - 冲突预测（slug 重名、重复媒体 hash）

### 7.2 阶段 B：Plan

- 生成“导入计划”并等待用户确认：
  - 是否覆盖现有导航
  - slug 冲突策略（跳过/重命名/覆盖）
  - 状态映射（草稿是否发布）
  - 是否导入评论/作者

### 7.3 阶段 C：Execute

- 分批写入（建议每批 100）。
- 顺序：`SiteMeta -> Taxonomy -> Media -> Posts/Pages -> Navigation -> Build`。
- 每批记录 checkpoint，失败可从上一个 checkpoint 恢复。

### 7.4 阶段 D：Verify

- 抽样校验链接可达、图片可访问、导航可渲染。
- 生成最终报告（成功/失败/警告/跳过项）。

---

## 8. 数据与接口设计

### 8.1 新增表（建议）

- `import_jobs`
  - `id, tenant_id, source_type, status, options_json, report_json, created_by, created_at, finished_at`
- `import_artifacts`
  - `id, job_id, file_path, sha256, size_bytes, detected_type`
- `import_mappings`
  - `id, job_id, entity_type, source_id, source_slug, target_id, target_slug, action`
- `import_checkpoints`
  - `id, job_id, stage, cursor, payload_json, created_at`

### 8.2 API（Creator 侧）

- `POST /creator/imports`：创建导入任务（上传文件/源连接信息）。
- `GET /creator/imports/:id/preflight`：查看预检报告。
- `POST /creator/imports/:id/execute`：按确认参数执行导入。
- `GET /creator/imports/:id`：任务状态与统计。
- `GET /creator/imports/:id/report`：导入报告。
- `POST /creator/imports/:id/rollback`：按 mapping 逆向回滚。

---

## 9. 幂等、冲突与回滚

### 9.1 幂等键

- `job_id + entity_type + source_id/source_slug` 作为幂等唯一键。

### 9.2 冲突策略

- `slug` 冲突三选一：`skip / suffix / overwrite`（默认 `suffix`）。
- 媒体冲突按 hash 去重。
- taxonomy 采用 `(tenant_id, slug)` 唯一键，避免跨租户污染。

### 9.3 回滚策略

- 仅回滚该 `job_id` 写入的记录（依据 `import_mappings`）。
- 回滚后触发一次全量构建。
- 若用户在导入后手工编辑过同一内容，回滚提示冲突并改为“人工确认”。

---

## 10. 安全策略

- 上传包限制：大小、文件类型、层级深度、压缩比。
- HTML/Markdown 过滤：阻断脚本注入，危险标签白名单化。
- 外链媒体抓取使用 allowlist + 超时 + content-type 校验。
- 管理员与租户权限隔离：管理员可看全局，导入执行仍严格绑定目标 tenant。
- 任务日志脱敏：不记录 token、cookie、完整密钥。

---

## 11. 平台官网/文档“子站自托管”方案

### 11.1 产品定义

平台自身创建一个系统级租户（建议 slug：`platform`），使用与创作者一致的子站机制托管：

- 官网首页（定位、能力、案例）
- 计划与定价页
- 文档中心（快速开始、功能说明、FAQ）
- 更新日志与迁移指南

### 11.2 内容结构建议

- `/`：平台首页
- `/plans`：平台计划介绍
- `/docs`：文档目录
- `/docs/getting-started`、`/docs/billing`、`/docs/migration/*`
- `/changelog`

### 11.3 技术落地

- 使用现有 `tenant + content + build + theme` 全链路，不开新 CMS 栈。
- 平台文档站启用独立主题（docs 风格）与独立导航配置。
- 官方域名绑定到该 tenant（如 `docs.xxx.com` / `www.xxx.com`）。
- 发布流程：
  - 方案 A：后台编辑发布（最快落地）
  - 方案 B：Git 同步到该 tenant（后续增强）

### 11.4 与创作者计划联动

- 平台计划介绍页直接读取 creator plan 配置或发布流程产物，避免手工重复维护。
- 文档页中的截图/参数示例版本化，跟随发版节奏更新。

### 11.5 信息架构与首批页面清单

| 一级 | 二级 | 内容归属 | 发布频率 |
|---|---|---|---|
| 首页 | 能力总览、案例、CTA | 市场/产品 | 月更 |
| 产品 | 功能模块、对比页 | 产品 | 双周 |
| 计划 | Free/Pro/Business 说明 | 商业化/运营 | 变更即更 |
| Docs | 入门、配置、API、FAQ | 开发者关系/工程 | 周更 |
| Migration | Hugo/Ghost/WP 迁移指南 | 工程 | 里程碑更新 |
| Changelog | 版本发布记录 | 工程 | 每次发布 |

### 11.6 发布工作流（平台子站）

1. 文档作者在平台子站后台创建/编辑内容（后续可接 Git）。  
2. 提交后进入审核状态（至少 1 位 reviewer）。  
3. 审核通过触发 `tenant full build`。  
4. 构建成功后自动刷新 CDN/缓存。  
5. 失败回滚到上一个成功构建版本。  

### 11.7 与“创作者计划文档子站”一致性要求

- 官网与文档都运行在同一子站技术栈，避免双系统维护。
- 计划价格、功能权限、API 示例以系统配置为准，禁止手工硬编码。
- 所有对外说明文档必须可在该子站内被搜索、可追溯到更新时间与版本。

---

## 12. 平台能力抽象（RBAC × Creator Plan）

目标：把“现有平台能力”抽象成统一权限对象，覆盖 `菜单权限 / 数据权限 / 操作权限`，并与创作者计划关联，形成一套可执行的授权体系。

### 12.1 三层权限模型

1. 菜单权限（Menu Permission）
- 决定“看不看得见入口、能不能进入页面”。
- 示例：`menu.creator.settings.domain`、`menu.creator.visitor_plans`、`menu.creator.templates`。

2. 数据权限（Data Permission）
- 决定“能看到哪些数据范围、哪些字段”。
- 典型范围：`self`（本人）、`tenant`（本租户）、`global`（平台管理员）。
- 示例：`data.content.read.tenant`、`data.order.read.tenant`。

3. 操作权限（Action Permission）
- 决定“能不能执行动作”。
- 示例：`action.content.publish`、`action.domain.create`、`action.theme.install_paid`、`action.import.execute`。

### 12.2 授权判定链路（后端）

统一判定公式：

`Allow = RoleBase ∩ PlanCapability ∩ DataScope ∩ Quota`

- `RoleBase`：现有 `pkg/middleware/rbac.go` 的最低角色门槛（`RequireRole`）。
- `PlanCapability`：创作者计划是否包含该能力（布尔能力或能力包）。
- `DataScope`：请求数据是否在可访问范围（tenant/own/global）。
- `Quota`：是否超过配额（复用 `plangate.CheckQuota`）。

约束规则：

- 计划只能影响 `creator.*` 命名空间，不能越权获得 `admin/super_admin` 能力。
- 管理员全局查看能力由角色决定，不由计划授予。
- 即使菜单可见，操作仍需逐次鉴权（防止前端绕过）。

### 12.3 能力字典与计划绑定（数据模型建议）

新增能力字典（建议）：

- `capability_catalog`
  - `code`（唯一，如 `action.domain.create`）
  - `layer`（menu/data/action）
  - `resource`（content/domain/theme/payment/...）
  - `operation`（read/create/update/delete/publish/...）
  - `scope`（self/tenant/global，可空）
  - `quota_key`（可空，如 `custom_domains`）
  - `status`

- `role_capabilities`
  - 角色基线能力（如 creator/editor/admin 对应默认能力集合）

- `creator_plan_capabilities`
  - 计划附加/限制能力（allow/deny），用于同一角色下按计划分层。

兼容策略（不破坏现状）：

- 保留当前 `creator_plans.features`（`PlanFeatures`）作为 quota 与布尔开关源。
- 新增 `creator_plan_capabilities` 做细粒度覆盖。
- 迁移阶段按“先读旧字段、再读新能力表”双轨运行。

### 12.4 能力命名规范（建议）

- 菜单：`menu.{domain}.{module}.{page}`
- 数据：`data.{resource}.{verb}.{scope}`
- 操作：`action.{resource}.{verb}`

示例：

- `menu.creator.settings.navigation`
- `menu.creator.settings.billing`
- `data.content.read.tenant`
- `action.content.publish`
- `action.domain.create`
- `action.payment.custom_config`
- `action.theme.install_paid`
- `action.build.priority`

### 12.5 现有能力抽象映射（首批）

| 现有模块 | 菜单权限 | 数据权限 | 操作权限 | 计划关联 |
|---|---|---|---|---|
| 内容管理 | `menu.creator.contents.list` | `data.content.read.tenant` | `action.content.create/update/publish/delete` | `custom_pages`（数量） |
| 分类标签 | `menu.creator.taxonomy` | `data.taxonomy.read.tenant` | `action.taxonomy.create/update/delete` | 无/可扩展 |
| 外观设计 | `menu.creator.settings.design` | `data.tenant.read.self` | `action.design.update` | `custom_branding` |
| 导航设置 | `menu.creator.settings.navigation` | `data.tenant.read.self` | `action.navigation.update` | 默认可用 |
| 域名管理 | `menu.creator.settings.domain` | `data.domain.read.tenant` | `action.domain.create/delete/verify` | `custom_domains`（配额） |
| 访客订阅 | `menu.creator.visitor_plans` | `data.visitor_plan.read.tenant` | `action.visitor_plan.create/update/delete` | `visitor_plans`（配额） |
| 支付设置 | `menu.creator.settings.payment` | `data.payment_settings.read.tenant` | `action.payment.custom_config` | `custom_payment` |
| 主题市场 | `menu.creator.themes.marketplace` | `data.theme.read.global` | `action.theme.install_paid` | `paid_themes` |
| 构建优先级 | （无独立菜单） | `data.build.read.tenant` | `action.build.priority` | `priority_build` |
| OpenAPI | `menu.creator.settings.api`（新增） | `data.api_key.read.tenant` | `action.api_key.create/revoke` | `api_access` |

### 12.6 与前端 Creator 菜单联动

现状：`frontend/src/app/creator/layout.tsx` 使用静态 `NAV_ITEMS`。  
目标：改为“服务端下发 + 前端过滤”。

新增接口建议：

- `GET /creator/permissions`
  - 返回：
    - `menus`：可见菜单 code 列表
    - `actions`：可执行动作 code 列表
    - `data_scopes`：资源作用域
    - `quota`：配额与当前用量

前端规则：

- 侧边栏由 `NAV_ITEMS` 的 `permissionCode` 过滤可见性。
- 按钮级别（如“发布”“添加域名”）用 `actions` 做禁用与提示。
- 命中 plan 限制统一显示 `upgrade_url` 与当前计划信息。

### 12.7 中间件与服务层落点

后端新增两类能力校验：

- 路由级：`RequireCapability("action.domain.create")`
- 服务级：`CheckDataScope(resource, tenantID, userID, role)`

推荐执行顺序：

1. JWT 与角色校验（现有）。  
2. 能力校验（menu/action）。  
3. 数据作用域校验（tenant/owner/global）。  
4. 配额校验（plangate）。  
5. 业务执行。  

### 12.8 实施路径（增量）

- Phase A：整理 `capability_catalog` 与现有路由/按钮映射，不改行为。
- Phase B：新增 `GET /creator/permissions`，先用于前端菜单显示。
- Phase C：在高风险接口接入 `RequireCapability`（域名、支付、主题付费、模板编辑）。
- Phase D：引入 `creator_plan_capabilities`，把计划差异从硬编码迁移到能力绑定。
- Phase E：全量替换静态菜单与散落判断，统一到能力中心。

---

## 13. 里程碑（建议）

- M1（1 周）：导入框架 + Preflight + Hugo 内容与导航导入
- M2（1 周）：Ghost 导入（含导航来源双通道）
- M3（1.5 周）：WordPress WXR 导入 + 冲突处理
- M4（0.5 周）：回滚、报告、可观测性补齐
- M5（1 周）：平台官网文档子站上线（先后台编辑流）

---

## 14. 验收标准（DoD）

- 三类源各有至少 1 套真实样本导入成功。
- 导航可见且顺序正确，链接有效率 >= 99%。
- 导入任务可重试、可追踪、可回滚。
- 导入后触发构建并可在公网域名访问。
- 平台官方首页、计划页、文档页已在官方子站上线。
- 创作者中心菜单/按钮可由权限下发动态控制，与计划能力一致。

---

## 15. 已知风险与对策

- WordPress 导出格式差异大：适配器抽象 + 分层探测 + 报告化降级。
- 旧内容短代码/插件依赖：保留原文并标注 warning，不在导入阶段硬改。
- 大体量媒体导入耗时：异步任务 + 分片并发 + 断点续传。
- 导入后 SEO 断链：保留 source permalink 映射，后续接入 redirects。
- 能力模型与旧逻辑并存期复杂：采用双轨判定并增加审计日志。

---

## 16. 下一步实现建议

先做 `Hugo Importer MVP`：

1. 支持 Hugo `config + content + static` 导入。  
2. 支持 `menu.main` 到 `tenant.settings.navigation` 映射。  
3. 输出 Preflight 报告与导入报告。  
4. 导入后自动触发全量构建。  

并行启动 `RBAC 能力中心 MVP`：

1. 新建 `capability_catalog` 与首批 creator 菜单/动作能力定义。  
2. 新增 `GET /creator/permissions` 并改造 Creator 侧边栏动态过滤。  
3. 在 `AddDomain/UpdateDesign/CreatorUpdatePaymentSettings` 接入能力校验。  

完成后，再并行扩展 Ghost 和 WordPress 适配器。
