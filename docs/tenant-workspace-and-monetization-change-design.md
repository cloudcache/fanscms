# 多租户 Hugo 工作区主控与内容变现接管详细变更设计

日期: 2026-05-09  
状态: Design v1  
范围: `builder` / `importer` / `tenantfs` / `router` / `manifest` / `contents` / `visitor_plans` / `content_purchases` / 多租户 Hugo 工作区 / 整站迁移 / 付费内容接管

---

## 0. 文档目的

这份文档是在上一份审查报告 [multi-tenant-hugo-control-and-monetization-review.md](/Users/chenliliang/Documents/cms/docs/multi-tenant-hugo-control-and-monetization-review.md) 基础上的下一层设计稿。

目标不是再解释“为什么现在割裂”，而是把后续真正要做的变更设计落清楚，直接回答以下问题：

1. 现有代码和数据库到底已经具备了哪些基础能力
2. 为什么这些能力拼不成“多租户 Hugo 主控工作区”闭环
3. 为什么这些能力也还拼不成“多租户内容变现接管”闭环
4. 需要补哪些表、目录、构建层、导入模式、访问契约和兼容策略
5. 如何在不一次性推翻现有平台主题和内容导出链路的前提下平滑迁移

---

## 1. 审查结论

### 1.1 结论一句话

当前系统已经具备了：

- 多租户站点基础模型
- 主题选择与租户主题隔离
- 内容导入与构建队列
- 路由级付费内容分流
- 订阅和单篇购买数据模型

但系统的第一等对象仍然是“数据库内容 + 主题目录 + fallback 注入”，而不是“租户 Hugo 工作区”。

因此：

- Hugo 相关能力表现为“半兼容”
- 付费内容相关能力表现为“链路可跑，但契约分散”
- 主题导入、整站迁移、在线编辑、构建、路由和支付仍然不是同一套模型在驱动

### 1.2 这次设计的主张

平台下一阶段要把核心对象切换为：

`Tenant Site Workspace = base theme/site + imported artifact + tenant overlay + cms runtime overlay`

构建器不再自己猜 Hugo 模板查找逻辑，而是为 Hugo 组装完整工作区，然后让 Hugo 自己按 lookup order 工作。  
但这不等于平台退出构建过程。相反，平台必须在构建阶段显式插入自己的站点接管能力，包括：

- 登录 / 注册 / 订阅 / 购买相关运行时入口
- 付费内容 gate partial / shortcode / data contract
- route 级访问规则与页面变体元数据
- Router 所需的保留路由与 manifest

变化点在于：这些能力不再散落在 `contents`、`manifest.json`、`router/access-check` 的临时拼接里，也不再主要靠 postprocess 强插，而是收敛为统一的访问契约和 `cms runtime overlay`。

---

## 2. 当前代码与数据库基线

## 2.1 租户、主题、域名、Git 基线

当前租户主模型在 [internal/tenant/model.go](/Users/chenliliang/Documents/cms/internal/tenant/model.go)：

- `tenants`
- `tenant_theme_config`
- `tenant_git_config`
- `tenant_domains`

现状判断：

- `tenant_theme_config` 只能表达“当前激活主题 + params + custom_css”
- `tenant_git_config` 只是预留，当前服务层并未形成 Git 同步闭环
- `tenant_domains` 已能承载域名绑定，但与 Hugo 工作区的 `baseURL`、多语言站点 URL、整站迁移后的 canonical 站点定义还未统一

这说明今天的“租户站点配置”还是主题导向，不是工作区导向。

## 2.2 构建输入基线

当前构建输入由 [internal/build/publisher.go](/Users/chenliliang/Documents/cms/internal/build/publisher.go) 预取，再由 [internal/render/ssg.go](/Users/chenliliang/Documents/cms/internal/render/ssg.go) / builder 消费。

当前预取模型主要包含：

- `TenantBuildConfig`
- 已发布内容
- 分类 / 标签
- 点赞 / 评论计数
- 访客 plan 的 `tier_level`

现状判断：

- 这是典型的 DB-first build payload
- payload 并不表达 Hugo 工作区的文件层状态
- payload 也不表达 `config/_default`、`layouts/`、`assets/`、`data/`、`i18n/`、`module mounts`

所以 builder 现在构建的是“平台组装后的简化站点”，不是“租户原生 Hugo 站点”。

## 2.3 租户文件系统基线

当前租户文件系统在 [pkg/tenantfs/tenantfs.go](/Users/chenliliang/Documents/cms/pkg/tenantfs/tenantfs.go)。

现有目录结构只有：

- `{root}/{slug}/themes/{theme_name}`
- `{root}/{slug}/public`
- `{root}/{slug}/uploads`

现状判断：

- 这足够支撑“租户隔离 + 主题安装 + 静态输出”
- 但远不够支撑“Hugo 工作区主控”

缺失的一等目录包括：

- `config/_default`
- `content`
- `layouts`
- `assets`
- `data`
- `i18n`
- `archetypes`
- `static`
- `cms/runtime`

这正是当前 builder、theme、import 分裂的物理根源。

## 2.4 内容与导入基线

当前内容模型在 [internal/content/model.go](/Users/chenliliang/Documents/cms/internal/content/model.go)。  
当前导入模型在 [internal/importer/model.go](/Users/chenliliang/Documents/cms/internal/importer/model.go)。

现有 `contents` 已具备：

- `layout`
- `visibility`
- `access_policy`
- `pricing_rule`
- `single_price`
- `meta_json`
- `language`

现有导入模型已具备：

- `import_jobs`
- `import_artifacts`
- `import_mappings`
- `import_checkpoints`
- `import_warnings`

现状判断：

- `contents` 已经开始承载 Hugo 与付费内容的混合语义
- 但缺少 Hugo 原生内容结构的关键字段
- 导入表可以承载“内容迁移任务”，但还承载不了“整站工作区迁移结果”

今天的导入更接近 `content import`，还不是 `full-site import`。

## 2.5 路由与访问控制基线

当前静态输出索引在 [pkg/manifest/manifest.go](/Users/chenliliang/Documents/cms/pkg/manifest/manifest.go)。  
当前 Router 鉴权桥接在 [internal/router/access.go](/Users/chenliliang/Documents/cms/internal/router/access.go)。  
后端 access-check 入口在 [cmd/server/main.go](/Users/chenliliang/Documents/cms/cmd/server/main.go)。

当前链路已经具备：

- `manifest.json` 记录页面是否受保护
- `router` 基于 `manifest` 判定 public / protected
- `access-check` 按 creator/admin/subscription/purchase 做授权
- `visitor_plans` + `visitor_subscriptions`
- `content_purchases`

现状判断：

- 路由接管骨架是成立的
- 但访问规则的表达仍然是“内容字段 + manifest 字段 + 查询参数 + SQL 判断”的分散组合
- 主题层还没有稳定、明确的“受限内容输出契约”

---

## 3. 核心问题定义

## 3.1 Hugo 问题不是单纯的 layout 问题

当前看起来最明显的问题是模板查找、fallback 和 inject 很割裂，但根因不是“查找算法写得不够全”，而是我们把 Hugo 站点拆成了几段不同来源的语义：

1. 数据库里的内容、菜单、params
2. 主题目录里的 layouts / assets / data
3. fallback 注入的 `_default` 模板和 partial
4. postprocess 强插的 auth bar / credit / bootstrap
5. Router 再对 HTML 输出做 public/protected 接管

这五段语义今天不是一个工作区在统一驱动，所以再补 lookup 规则也只会继续增长特殊分支。

## 3.2 内容结构今天不可逆

当前系统还没有完整保存 Hugo 的内容物理结构与逻辑结构，例如：

- 原始文件路径
- branch bundle / leaf bundle / regular page
- `_index.md` 语义
- section path
- 原始 front matter
- page bundle 资源关系

因此导入后很难整站还原，builder 再导出时只能“尽量生成像样的内容树”。

## 3.3 付费能力今天是“能力存在，但契约未统一”

当前系统已经有：

- 内容级可见性
- tier 级别
- 单篇购买
- 路由级接管

但以下部分仍分裂：

- 编辑器里怎么定义区块级付费
- 构建器怎么表示同一路由的多个可见性变体
- 主题如何稳定渲染 teaser / CTA / upgrade prompt
- Router 如何以稳定规则判断是否进入 full / blur / public

## 3.4 如何消解 builder / theme / import 的核心割裂

这一节专门回答前文指出的核心矛盾：

> 问题不是“某个主题不兼容”，而是我们把 Hugo 主题当成了“模板皮肤”，但 Hugo 生态里的很多项目实际上是“站点骨架 + 配置 + mounts + assets + layouts + i18n + content 约定”的整体。

也就是说，今天真正割裂的不是某几个模板文件，而是三条链路说的不是同一种对象：

- `import` 看到的是“内容包”
- `theme` 看到的是“模板目录”
- `builder` 看到的是“临时导出的 Hugo 站点”

Hugo 自己处理站点的方式并不是这样分裂的。  
Hugo 看到的是一个统一文件系统，然后在这个统一文件系统上按 lookup order 决定：

- 哪份 config 生效
- 哪个 layout 命中
- 哪些 assets/data/i18n 可见
- 哪个 theme/module 参与最终输出

所以要解决这个矛盾，方法不是继续增加 fallback 或继续扩写 `themeProvidesLayout()`，而是把三条链都收敛到同一个“站点工作区 revision”。

### 3.4.1 从“主题皮肤模型”切换到“站点工作区模型”

旧模型：

```text
DB content + theme dir + fallback inject + postprocess
```

新模型：

```text
tenant site workspace
  = base site/theme layer
  + tenant overlay layer
  + cms runtime layer
  -> materialized workspace
  -> Hugo lookup order
```

这个切换意味着：

- `theme` 不再只是“皮肤”
- `import` 不再只是“导内容”
- `builder` 不再只是“导出 markdown 再跑 Hugo”

三者都变成同一个 workspace lifecycle 的不同入口。

### 3.4.2 `theme` 如何被重新定义

在新模型下，主题不再只是 `theme_name + layouts/`，而是 `base layer` 的一种来源。

它可以携带：

- `config/_default/*`
- `layouts/`
- `assets/`
- `data/`
- `i18n/`
- `static/`
- 某些 content 结构约定

因此：

- Doks 这类“layout 少，但 config/module/content 约定强”的主题不会再先天残缺
- PaperMod 这类“模板完整，但 params/assets/output 依赖多”的主题不会再被强行压扁成平台自己的简化 config

也就是说，我们不再要求主题“适配平台猜出来的 Hugo 子集”，而是让平台承认主题本来就是站点骨架的一部分。

### 3.4.3 `import` 如何被重新定义

旧模型里，`import` 的主目标是把内容写进 DB。  
这会导致站点一进入平台就被拆碎：

- `layouts/` 丢失
- `assets/` 丢失
- `data/` 丢失
- `i18n/` 丢失
- `config/_default/*` 被压扁
- `module mounts` 丢失

新模型里，`full_site import` 的主目标变成：

- 生成一个 `workspace revision`
- 保留完整站点文件树
- 同时提取其中可结构化的内容进入 DB

换句话说：

- DB 继续是 CMS 的业务读写层
- 但 imported site 的完整文件系统不再被丢弃

这一步直接修复了“builder 根本拿不到完整 Hugo 语义输入”的问题。

### 3.4.4 `builder` 如何被重新定义

旧模型里，builder 做了两次不该它做的事：

1. 在 Hugo 前猜主题能力
2. 在 Hugo 后补页面能力

所以它既不像真正的站点组装器，也不像纯粹的发布器。

新模型里，builder 的职责被收敛成三件事：

1. 把 `base layer + tenant overlay + cms runtime layer` 组装成 `materialized workspace`
2. 调用 Hugo 在这个完整工作区上按原生 lookup order 构建
3. 根据访问规则生成 `public / protected / manifest v2`

这样 builder 终于回到正确的位置：

- 它不再判断“这个主题算不算支持 list/single”
- 它也不再主要靠 postprocess 去硬改第三方主题输出
- 它负责的是“站点输入组装”和“站点输出分发”

### 3.4.5 为什么 `cms runtime layer` 不会重新制造割裂

一个容易误解的点是：既然又加了一层 `cms runtime layer`，会不会只是换个名字继续 patch？

答案是否定的，关键区别在于它进入系统的方式不同。

旧 patch 方式：

- 构建前猜主题缺什么
- 构建后看 HTML 少什么再补什么

新 runtime 方式：

- 在构建前把登录、注册、订阅、购买、gate、CTA、reserved route 模板作为显式工作区文件写进去
- Hugo 在 lookup order 中自然看到这些文件
- Router 再消费 builder 统一产出的 route/access contract

所以 runtime layer 不是“事后补丁层”，而是“构建前已知的低优先级能力层”。

### 3.4.6 三条链如何收敛成一条链

最终收敛关系应当是：

```text
import
  -> workspace revision

theme
  -> workspace base layer

editor / DB
  -> workspace overlay

builder
  -> materialized workspace
  -> Hugo build
  -> routes/access/variants

router
  -> consume manifest v2
```

这条链成立后：

- import 不再在一开始就毁掉 Hugo 语义
- theme 不再只是“模板皮肤”
- builder 不再是猜测器 + 补丁器
- Router 不再自己拼装规则

大家都围绕同一个 `workspace revision` 说话。

### 3.4.7 这如何对应到前文目标模式

前文的目标模式：

1. 解析租户 active workspace revision
2. 生成 materialized workspace
3. 将 DB 管理的内容变更写入 tenant overlay
4. 将平台接管能力写入 cms runtime overlay
5. 由 runtime overlay 向 Hugo 暴露登录、注册、订阅、购买、gate、CTA、保留路由模板与访问规则数据
6. 调用 Hugo 构建
7. 读取 HTML 与 route metadata 进行 variant synthesis
8. 产出 `public/`, `protected/blur/`, `protected/full/`, `manifest v2`

其本质就是把三条原本拆裂的链条重排为同一个流水线：

- `import` 负责把来源站点转成 revision
- `theme` 负责提供 base layer
- `builder` 负责物化 workspace 与输出变体
- `router` 负责消费统一 manifest

所以“怎么解决核心矛盾”的答案其实可以压缩成一句话：

**不再让 import、theme、builder 分别维护各自的 Hugo 子模型，而是只允许它们共同读写同一个租户站点工作区模型。**

---

## 4. 设计目标

## 4.1 闭环 1: 多租户 Hugo 工作区主控

平台需要让每个租户拥有一个“可被平台主控、可被 Hugo 原生消费、可被编辑器操作”的站点工作区，覆盖：

- 内容编辑
- 所见即所得预览
- 内容导入
- 整站迁移
- 主题管理
- 配置管理
- 域名绑定
- 构建发布

## 4.2 闭环 2: 多租户内容变现接管

平台需要让每个租户在同一站点工作区内定义并发布：

- 整篇付费
- 区块付费
- 登录后可见
- 订阅后可见
- 指定 tier 可见
- 单篇购买

并由 builder、manifest、router、登录注册订阅流程共同执行。

## 4.3 设计原则

1. Hugo lookup order 交还给 Hugo，不在 builder 里硬模拟
2. 工作区层次清晰，导入/主题/编辑器都写入同一套站点模型
3. 优先保留源站结构，而不是导入后立刻扁平化
4. 付费访问规则要单点定义、多处消费
5. 对现有平台主题与 DB-first 内容流保持向后兼容

---

## 5. 目标架构

```mermaid
flowchart TD
    A["Tenant Workspace Record"] --> B["Workspace Revision"]
    B --> C["Layer 1: Base Theme or Imported Site"]
    B --> D["Layer 2: Tenant Editable Overlay"]
    B --> E["Layer 3: CMS Runtime Overlay"]
    C --> F["Materialized Hugo Workspace"]
    D --> F
    E --> F
    F --> G["Hugo Build"]
    G --> H["Variant Synthesizer"]
    H --> I["public/ protected/ manifest v2"]
    I --> J["Router + Access Check"]
```

### 5.1 新的一等对象

新架构下的一等对象不是“主题”也不是“导入任务”，而是：

- `tenant site workspace`
- `workspace revision`
- `workspace layer`
- `route access contract`

### 5.2 工作区分层

每个租户的站点工作区由三个逻辑层构成：

1. `base layer`
   来源可以是平台主题、市场主题、自定义主题、整站导入结果或 Git 仓库
2. `tenant overlay`
   存放租户在 CMS 中修改的内容、页面、配置、菜单、局部 layout 覆盖
3. `cms runtime overlay`
   存放平台在构建阶段注入、并在运行时生效的能力，例如登录入口 partial、注册/订阅 CTA、付费短代码、访问规则数据文件、Router 所需 manifest 数据文件

设计要求：

- Hugo 实际构建时必须看到完整文件树
- fallback 不再是构建器预判主题能力后的补洞，而是 runtime overlay 中的最低优先级层
- 登录、注册、订阅、购买、付费区块 gate 这些平台接管能力必须在 runtime overlay 中显式存在，不能依赖主题“碰巧”兼容
- 第三方主题能否正常运行，取决于其工作区被保留得够不够完整，而不是平台猜得够不够多

---

## 6. 工作区数据模型设计

## 6.1 新增表: `tenant_site_workspaces`

用途：描述一个租户当前站点工作区的主记录，替代“只知道 theme_name”的视角。

建议字段：

- `id`
- `tenant_id`
- `mode`
  取值建议：`managed_theme` / `hugo_theme` / `imported_site` / `git_synced`
- `source_type`
  取值建议：`platform_theme` / `marketplace_theme` / `custom_zip` / `full_site_zip` / `git_repo`
- `active_revision_id`
- `base_theme_id`
- `base_theme_name`
- `import_artifact_id`
- `repo_url`
- `repo_branch`
- `workspace_status`
  取值建议：`active` / `locked` / `migrating` / `broken`
- `capabilities_json`
  描述此工作区是否允许在线编辑 layout、config、assets、data 等
- `settings_json`
  工作区级附加设置，例如 preview 行为、lock 策略、mount 策略
- `created_at`
- `updated_at`

兼容策略：

- 现有 `tenant_theme_config` 先保留
- 新表上线后，`tenant_theme_config` 逐步退化为兼容视图或过渡字段

## 6.2 新增表: `tenant_workspace_revisions`

用途：记录工作区快照版本，支撑预览、回滚、导入结果落地、Git 同步和构建一致性。

建议字段：

- `id`
- `workspace_id`
- `tenant_id`
- `revision_no`
- `parent_revision_id`
- `source`
  取值建议：`bootstrap` / `import` / `editor` / `theme_switch` / `git_sync` / `system`
- `storage_path`
  指向 revision 对应的文件树根目录
- `workspace_hash`
- `summary_json`
- `manifest_json`
  记录此 revision 包含哪些目录、挂载层、是否含 `layouts/assets/data/i18n/config`
- `status`
  取值建议：`draft` / `ready` / `building` / `published` / `failed` / `archived`
- `created_by`
- `created_at`

## 6.3 新增表: `tenant_workspace_layers`

用途：把工作区的组合关系结构化表达出来，而不是隐含在目录复制里。

建议字段：

- `id`
- `revision_id`
- `tenant_id`
- `layer_type`
  取值建议：`base_theme` / `import_site` / `tenant_overlay` / `cms_runtime`
- `source_ref`
  例如 marketplace theme id、artifact id、theme dir name
- `mount_target`
  例如 `/`, `layouts`, `assets`, `config/_default`
- `priority`
- `read_only`
- `checksum`
- `meta_json`

设计取舍：

- 不建议把每个文件都做成 DB 行作为 P0
- 更适合用 revision 目录加 manifest 的方式表达文件树
- DB 存的是索引和组合关系，不存整个站点二进制

## 6.4 扩展表: `contents`

用途：让内容能 round-trip 回 Hugo，而不是只保留“发文结果”。

P0 必补字段建议：

- `source_path`
  原始文件路径，例如 `content/docs/guides/start/index.md`
- `logical_path`
  Hugo 逻辑路径
- `bundle_kind`
  取值建议：`regular` / `leaf` / `branch` / `headless`
- `section_path`
  例如 `docs/guides`
- `source_front_matter`
  保留原始 front matter JSON
- `source_format`
  例如 `markdown`, `html`
- `workspace_revision_id`
  内容来自哪个工作区 revision

现有字段保留：

- `layout`
- `meta_json`
- `access_policy`
- `pricing_rule`
- `single_price`

这样可以保证：

- 内容还可以继续被现有 API 与编辑器消费
- 同时开始具备 Hugo 结构可逆性

## 6.5 扩展表: `import_jobs` 与 `import_artifacts`

用途：把“内容导入”和“整站迁移”拆开。

建议新增字段：

- `import_jobs.import_mode`
  取值建议：`content_only` / `full_site` / `hybrid`
- `import_jobs.target_mode`
  取值建议：`db_content` / `workspace_revision`
- `import_jobs.workspace_revision_id`
- `import_jobs.preflight_report_json`
- `import_artifacts.artifact_role`
  取值建议：`content_bundle` / `theme_package` / `site_archive`

## 6.6 扩展表: `build_jobs`

用途：构建记录需要知道自己到底在构建哪个工作区版本。

建议新增字段：

- `workspace_revision_id`
- `build_input_mode`
  取值建议：`db_export_legacy` / `workspace_overlay`
- `manifest_version`
- `workspace_hash`
- `render_summary_json`

---

## 7. 新的租户文件系统设计

## 7.1 建议目录结构

建议把当前 `tenantfs` 扩展为：

```text
{tenant_root}/
  workspaces/
    current -> revisions/000123
    revisions/
      000123/
        source/
          base/
          overlay/
          runtime/
        materialized/
          config/
          content/
          layouts/
          assets/
          data/
          i18n/
          archetypes/
          static/
          themes/
        manifest/
          workspace.json
          routes.json
  public/
  protected/
    blur/
    full/
  uploads/
  cache/
```

### 7.2 目录职责

- `source/base`
  保存平台主题、市场主题、导入站点或 Git 同步得到的基础层
- `source/overlay`
  保存租户通过 CMS 修改的内容与配置
- `source/runtime`
  保存 CMS 生成的最低优先级能力层
- `materialized`
  组装后给 Hugo 的完整工作区
- `manifest`
  保存构建前后索引与访问契约

### 7.3 为什么需要 `materialized`

原因不是为了重复存储，而是为了把这两个过程解耦：

1. revision 代表来源层与编辑结果
2. materialized workspace 代表本次给 Hugo 的最终输入

这样：

- 调试 lookup order 更容易
- 导入站和平台主题混合时更容易排查
- 预览构建可以稳定复现

## 7.4 站点工作区生命周期流程

站点工作区必须被定义成一个有清晰输入、处理中间态和输出的生命周期，而不是“导入一次、构建一次”的松散过程。

建议固定生命周期：

```text
初始化来源
  -> 建立 workspace
  -> 生成 bootstrap revision
  -> 编辑 overlay
  -> 物化 materialized workspace
  -> Hugo build
  -> 生成 route/access manifest
  -> 产出 preview 或 publish
  -> 接受下一次编辑 / import / git sync
```

### 7.4.1 生命周期阶段定义

1. `workspace_created`
   创建 `tenant_site_workspaces` 主记录
2. `revision_bootstrapped`
   根据 theme / import / git 建立首个 revision
3. `revision_draft`
   编辑器对 overlay 做变更
4. `revision_materialized`
   builder 生成完整 Hugo 输入目录
5. `revision_built`
   Hugo 完成构建
6. `revision_verified`
   manifest / route / gate 校验通过
7. `revision_previewed`
   预览可访问
8. `revision_published`
   输出切换到线上目录

### 7.4.2 触发源

必须支持以下触发源：

- `workspace_bootstrap`
- `theme_switch`
- `full_site_import`
- `content_edit`
- `data_edit`
- `layout_edit`
- `settings_edit`
- `navigation_edit`
- `domain_change`
- `plan_change`
- `git_sync`

### 7.4.3 每个阶段的输入与输出

`workspace_created`

- 输入：
  - `tenant_id`
  - `mode`
  - `source_type`
  - `base_theme_name` 或 `import_artifact_id` 或 `repo_url`
- 输出：
  - `tenant_site_workspaces`
  - 空的 `active_revision_id`

`revision_bootstrapped`

- 输入：
  - base source files
  - tenant current theme/config state
- 输出：
  - `tenant_workspace_revisions`
  - `source/base`
  - `source/overlay` 初始副本

`revision_draft`

- 输入：
  - 编辑器保存请求
  - content/data/layout/config/menu 表单
- 输出：
  - overlay 文件变更
  - 新 draft revision

`revision_materialized`

- 输入：
  - base + overlay + runtime layer
- 输出：
  - `materialized/` 完整 Hugo 工作区
  - `workspace_hash`
  - `config_conflicts`

`revision_built`

- 输入：
  - `materialized/`
  - Hugo binary
- 输出：
  - Hugo 原始输出
  - 构建日志
  - template hit 摘要

`revision_verified`

- 输入：
  - Hugo 输出
  - route/access 合约
- 输出：
  - `manifest.v2.json`
  - `routes.json`
  - `access-rules.json`
  - `build-summary.json`

`revision_published`

- 输入：
  - verified build
- 输出：
  - `public/`
  - `protected/blur/`
  - `protected/full/`
  - workspace `active_revision_id` 切换

## 7.5 站点工作区的主菜单与信息架构

为了形成完整闭环，创作者中心不应只暴露“内容”和“主题”，而应围绕站点工作区暴露完整菜单。

建议一级菜单固定为：

1. `站点概览`
2. `内容`
3. `页面与结构`
4. `导航`
5. `主题与模板`
6. `数据与资源`
7. `变现与访问`
8. `站点设置`
9. `域名与路由`
10. `导入与同步`
11. `构建与发布`

### 7.5.1 一级菜单职责

`站点概览`

- 当前 workspace mode
- active revision
- 当前主题
- 当前域名
- 上次 build 状态
- 上次 publish 时间

`内容`

- 文章、页面、section index 列表
- `logical_path`
- `bundle_kind`
- `layout`
- `access contract` 摘要

`页面与结构`

- section 树
- `_index.md` 元数据
- branch / leaf bundle 关系

`导航`

- `config/_default/menus.*`
- 自动菜单与手工菜单切换
- 多语言菜单编辑

`主题与模板`

- active theme
- theme params
- tenant override templates
- runtime capability level

`数据与资源`

- `data/`
- `static/`
- page bundle 资源
- 可视化资源引用

`变现与访问`

- 读者套餐
- 页面级访问规则
- 区块级 gate
- 订阅 / 单篇购买 CTA

`站点设置`

- `params`
- `languages`
- `taxonomies`
- `permalinks`
- `outputs`

`域名与路由`

- primary domain
- custom domains
- route map
- reserved routes

`导入与同步`

- content import
- full site import
- git sync
- preflight 报告

`构建与发布`

- build job 列表
- preview revision
- publish
- rollback

## 7.6 站点工作区核心表单规格

## 7.6.1 Workspace 创建表单

字段：

- `workspace_mode`
  `managed_theme` / `hugo_theme` / `imported_site` / `git_synced`
- `source_type`
  `platform_theme` / `marketplace_theme` / `custom_zip` / `full_site_zip` / `git_repo`
- `base_theme_name`
- `import_artifact_id`
- `repo_url`
- `repo_branch`
- `default_language`
- `multi_language_enabled`
- `preview_enabled`
- `editor_capability_profile`

校验：

- `managed_theme` 必须有 `base_theme_name`
- `full_site_zip` 必须有 `import_artifact_id`
- `git_repo` 必须有 `repo_url`

## 7.6.2 Site Settings 表单

对应 `config/_default/hugo.yaml`、`languages.yaml`、`params.yaml`。

字段：

- `site_title`
- `base_url_mode`
  `primary_domain` / `platform_subdomain`
- `default_language`
- `languages[]`
  - `code`
  - `name`
  - `weight`
  - `disabled`
  - `path_prefix_mode`
- `pagination_size`
- `enable_robots_txt`
- `enable_sitemap`
- `enable_rss`
- `theme_color`
- `logo_url`
- `favicon_url`
- `cover_url`
- `custom_head_snippets`

## 7.6.3 Navigation 表单

对应 `config/_default/menus.yaml`。

字段：

- `menu_name`
  `main` / `footer` / `sidebar`
- `language_code`
- `items[]`
  - `name`
  - `url`
  - `page_ref`
  - `weight`
  - `identifier`
  - `parent`
  - `pre`
  - `post`
  - `params`
    - `icon`
    - `badge`
    - `i18n_key`

模式字段：

- `navigation_mode`
  `auto` / `manual` / `hybrid`

## 7.6.4 Theme Settings 表单

字段：

- `active_theme_name`
- `theme_variant`
- `theme_params_json`
- `custom_css`
- `custom_js_head`
- `custom_js_footer`
- `template_overrides[]`

## 7.6.5 Access & Monetization 表单

字段：

- `default_access_mode`
- `page_access_policy`
- `block_access_policy`
- `default_cta_policy`
- `visitor_plans[]`
- `purchase_enabled`
- `subscription_enabled`
- `login_gate_copy`
- `subscribe_gate_copy`
- `purchase_gate_copy`

## 7.7 站点工作区产出矩阵

不同操作必须产出不同对象，防止“只改 DB，不改工作区”：

| 操作 | 必须产出 |
|---|---|
| 保存内容 | overlay content 文件 + 新 draft revision |
| 保存导航 | `menus.yaml` overlay + 新 draft revision |
| 保存站点设置 | `config/_default/*` overlay + 新 draft revision |
| 切换主题 | 新 base layer + 新 draft revision |
| 运行预览 | materialized workspace + preview build |
| 正式发布 | publish 目录 + active revision 切换 |
| 整站导入 | bootstrap revision + preflight report + source/base |

---

## 8. Builder 变更设计

## 8.1 当前模式

当前模式大体是：

1. 从 DB 预取内容
2. 重写站点目录
3. 拷贝主题
4. 注入 fallback
5. 跑 Hugo
6. 后处理 HTML
7. public/protected 分流

## 8.2 目标模式

目标模式改为：

1. 解析租户 `active workspace revision`
2. 生成 `materialized workspace`
3. 将 DB 管理的内容变更写入 `tenant overlay`
4. 将平台接管能力写入 `cms runtime overlay`
5. 由 runtime overlay 向 Hugo 暴露登录、注册、订阅、购买、gate、CTA、保留路由模板与访问规则数据
6. 调用 Hugo 构建
7. 读取 HTML 与 route metadata 进行 variant synthesis
8. 产出 `public/`, `protected/blur/`, `protected/full/`, `manifest v2`

这里要强调：

- builder 仍然是平台接管闭环的入口
- 只是 builder 的职责从“猜主题、补 HTML”改成了“组装完整工作区、注入显式 runtime 能力、生成访问元数据”

## 8.2.1 Builder 端到端执行流程

为了让这一段目标更直观，这里把 builder 的真实执行过程按顺序展开。  
这一节回答的不是“应该有哪些组件”，而是“builder 实际上怎么一步步把租户站点变成最终 public/protected 产物”。

### 总体顺序

```text
1. 读取 active workspace revision
2. 装载 base / overlay / runtime 三层输入
3. 把 DB 内容变更回写到 tenant overlay
4. 合成 config/_default/*
5. 生成 materialized workspace
6. 注入 cms runtime 能力文件
7. 调用 Hugo build
8. 扫描 HTML 与 route metadata
9. 生成 route/access 合约
10. 做 variant synthesis
11. 写出 public / protected / manifest v2
12. 回写 build diagnostics 与 revision 状态
```

### Step 1: 读取 `active workspace revision`

输入来源：

- `tenant_site_workspaces.active_revision_id`
- `tenant_workspace_revisions`
- `tenant_workspace_layers`
- `tenant_theme_config` 兼容字段
- `tenant_domains`

builder 读取结果：

- 当前租户使用哪个 revision
- 这个 revision 的 base layer 是平台主题、市场主题、导入站点还是 Git
- 当前租户是否还有未物化的 DB 内容、导航、站点设置覆盖
- 当前主域名和 `baseURL` 应该如何生成

这一阶段输出的是一个内存态 `BuildWorkspacePlan`，建议至少包含：

- `tenant_id`
- `workspace_id`
- `revision_id`
- `base_layers[]`
- `overlay_sources[]`
- `runtime_profile`
- `domain_profile`
- `build_mode`

### Step 2: 装载 `base / overlay / runtime` 三层输入

这一阶段 builder 不直接生成最终站点，而是先确定三类来源：

1. `base layer`
   站点基础骨架
   来源可能是：
   - `platform_theme`
   - `marketplace_theme`
   - `full_site_import`
   - `git_synced_repo`
2. `tenant overlay`
   租户在 CMS 中修改过的内容
   来源包括：
   - `source/overlay/content`
   - `source/overlay/layouts`
   - `source/overlay/data`
   - `source/overlay/config`
3. `cms runtime overlay`
   平台接管能力层
   来源包括：
   - `themes/cms-runtime`
   - `data/cms/*`
   - `static/_cms/*`

关键点：

- builder 在这里仍然不判断“主题有没有 single/list/baseof”
- builder 只负责把这三层输入准备好，让 Hugo 后续自己 lookup

### Step 3: 把 DB 内容变更回写到 `tenant overlay`

这是当前系统最关键的过渡步骤。  
因为我们现在很多内容、菜单、站点配置仍在 DB 里，所以 builder 必须先把这些 DB 状态重新投影回工作区。

回写对象包括：

- `contents`
  -> `source/overlay/content/**`
- `categories/tags`
  -> front matter / taxonomy index / section metadata
- `settings.navigation`
  -> `source/overlay/config/_default/menus.yaml`
- `tenant theme params`
  -> `source/overlay/config/_default/params.yaml`
- 租户显式站点设置
  -> `source/overlay/config/_default/hugo.yaml` 等

也就是说，DB 不再是直接给 Hugo 的 build payload，而是先被 builder 重新写回工作区。

这一步之后，builder 手里得到的是：

- 可落盘的租户 overlay 文件集
- 与 DB 一致的内容/菜单/配置快照

### Step 4: 合成 `config/_default/*`

builder 需要把多个来源的配置合成成 Hugo 真正会读取的配置文件。

输入：

- imported/base config
- tenant overlay config
- domain/profile
- runtime required config

输出：

- `materialized/config/_default/hugo.yaml`
- `materialized/config/_default/languages.yaml`
- `materialized/config/_default/menus.yaml`
- `materialized/config/_default/params.yaml`
- `materialized/config/_default/permalinks.yaml`
- `materialized/config/_default/taxonomies.yaml`
- `materialized/config/_default/outputs.yaml`
- `materialized/config/_default/module.yaml`

这一阶段的关键不是“生成配置文件”这么简单，而是把：

- 站点来源配置
- CMS 编辑结果
- 平台接管要求

收敛成 Hugo 唯一会读取的一套配置。

### Step 5: 生成 `materialized workspace`

这一阶段 builder 真正把磁盘目录组装出来。

目标目录：

```text
workspaces/revisions/<id>/materialized/
  config/_default/*
  content/**
  layouts/**
  assets/**
  data/**
  i18n/**
  static/**
  themes/active/**
  themes/cms-runtime/**
```

组装规则：

- project root 放 tenant overlay 的高优先级覆盖
- `themes/active` 放主主题
- `themes/cms-runtime` 放平台最低优先级 fallback 与接管模板

到这一步为止，builder 的核心任务已经从“导出一些 markdown”变成了“产出 Hugo 能直接跑的完整站点输入目录”。

### Step 6: 注入 `cms runtime` 能力文件

这一步是“平台接管闭环”的真正实现点。

builder 必须在 materialized workspace 里写入：

- `data/cms/access-rules.json`
- `data/cms/routes.json`
- `data/cms/auth.json`
- `data/cms/commerce.json`
- `data/cms/workspace.json`
- `layouts/partials/cms/*`
- `layouts/shortcodes/cms_*`
- `static/_cms/*`
- `themes/cms-runtime/layouts/_default/cms-login.html`
- `themes/cms-runtime/layouts/_default/cms-register.html`
- `themes/cms-runtime/layouts/_default/cms-subscribe.html`
- `themes/cms-runtime/layouts/_default/cms-purchase.html`
- `themes/cms-runtime/layouts/_default/cms-account.html`

这里必须明确：

- 登录、注册、订阅、购买、账户页不是 Router 临时补出来的
- 它们要么是 Hugo 可渲染的保留路由模板，要么是 route contract 中的保留入口
- 这些能力是 builder 在构建前写进去的

所以“平台接管”并没有被拿掉，只是从 HTML 后贴补丁，改成了构建前显式注入工作区。

### Step 7: 调用 Hugo build

这一步 builder 只做两件事：

1. 指向 `materialized/` 作为唯一 Hugo 工作目录
2. 记录 Hugo 真实命中的模板、输出和错误

此时模板查找不再由 builder 决定，而由 Hugo 自己按下面顺序处理：

- project root tenant overrides
- active theme
- cms-runtime fallback

因此：

- 如果主题自己有 `single.html`，Hugo 命中主题
- 如果主题没有，Hugo 继续命中 `cms-runtime`
- 如果租户自己 override 了 `layouts/_default/single.html`，则优先命中租户版本

这才是真正的“让 Hugo 自己 lookup order”。

### Step 8: 扫描 HTML 与 route metadata

Hugo 构建完成后，builder 读取：

- 输出 HTML 文件
- 内容到 route 的映射
- 页面级与区块级 gate 标记
- reserved route 列表
- template origin 信息

这一阶段输出中间态：

- `RouteGraph`
- `AccessGraph`
- `VariantPlan`

这三个对象的作用分别是：

- `RouteGraph`
  哪些 route 存在、来自哪里、路径是什么
- `AccessGraph`
  每个 route / block 的访问规则是什么
- `VariantPlan`
  哪些页面要 public only，哪些要 blur/full 双产物，哪些是 mixed blocks

### Step 9: 生成 `routes.json` / `access-rules.json` / `manifest v2`

builder 基于上一步的中间态生成三份核心文件：

1. `routes.json`
   站点结构视角
2. `access-rules.json`
   访问规则视角
3. `manifest.v2.json`
   Router 快速消费视角

三者的关系是：

- `routes.json` 解决“这个站点有哪些页面与保留路由”
- `access-rules.json` 解决“每个页面或区块到底怎么授权”
- `manifest v2` 解决“Router 运行时最快怎么判定该发哪个版本”

### Step 10: 做 `variant synthesis`

这是把 Hugo 原始 HTML 转成平台最终交付形态的关键步骤。

variant synthesis 按 route 分三类处理：

1. `public_only`
   直接写入 `public/`
2. `full_page_gate`
   生成：
   - `protected/full/...`
   - `protected/blur/...`
3. `mixed_blocks`
   生成：
   - 含 teaser 和 block gate 的 `protected/blur/...`
   - 完整版 `protected/full/...`
   - 如允许公开外壳，则按策略决定是否额外保留 `public/...`

注意：

- 这一步不是重新决定权限
- 权限规则已经在 `access-rules.json` 中固定
- 这一步只是根据规则把 HTML 产物拆成不同可见性版本

### Step 11: 写出最终目录

builder 最终落盘：

```text
{tenant_root}/public/
{tenant_root}/protected/blur/
{tenant_root}/protected/full/
{tenant_root}/workspaces/revisions/<id>/manifest/manifest.v2.json
{tenant_root}/workspaces/revisions/<id>/manifest/routes.json
{tenant_root}/workspaces/revisions/<id>/manifest/access-rules.json
{tenant_root}/workspaces/revisions/<id>/manifest/build-summary.json
```

Router 后续只需要：

- 读 `manifest.v2.json`
- 遇到 protected route 调 `access-check v2`
- 返回 `public` / `blur` / `full` 对应产物

### Step 12: 回写 build 状态

最后 builder 把这次执行结果写回：

- `build_jobs`
- `tenant_workspace_revisions.status`
- `tenant_site_workspaces.active_revision_id`（若 publish）
- `build_notifications`

建议回写字段至少包括：

- `workspace_revision_id`
- `build_input_mode`
- `manifest_version`
- `workspace_hash`
- `render_summary_json`
- `diagnostics_json`

## 8.2.2 一张表看懂每一步在做什么

| 步骤 | 主要输入 | 主要写出 | 目标 |
|---|---|---|---|
| 读取 revision | `tenant_site_workspaces` / `tenant_workspace_revisions` | `BuildWorkspacePlan` | 确认本次 build 的站点来源 |
| 装载三层输入 | base / overlay / runtime | layer plan | 明确工作区组成 |
| DB 回写 overlay | `contents` / settings / navigation | `source/overlay/**` | 让 DB 状态回到工作区 |
| 合成 config | base config + tenant config + runtime config | `config/_default/*` | 生成 Hugo 真正读取的配置 |
| 物化 workspace | all layers | `materialized/**` | 生成 Hugo 工作目录 |
| 注入 runtime | auth / commerce / gate / reserved routes | `data/cms/*`, `themes/cms-runtime/**` | 把平台接管能力写入站点 |
| Hugo build | `materialized/**` | 原始 HTML 输出 | 让 Hugo 自己查模板 |
| route/access 扫描 | HTML + content map | `RouteGraph`, `AccessGraph` | 形成页面与权限结构 |
| variant synthesis | HTML + access rules | `public/`, `protected/**` | 产出多可见性版本 |
| 写 manifest | route/access/variant data | `routes.json`, `access-rules.json`, `manifest.v2.json` | 给 Router 和编辑器消费 |

## 8.3 核心变化

### 变化 1: 不再用 builder 预判主题是否“提供了 layout”

原来的 `themeProvidesLayout()` 一类逻辑只能覆盖极少数常见模板。  
新方案要求：

- builder 不做 lookup order 判定
- fallback 作为 `cms runtime overlay` 中的最低优先级模板存在
- Hugo 在完整工作区上自行按原生规则查找模板

### 变化 2: `config` 不再只生成一份平台简化配置

builder 需要合成：

- imported/base 层已有配置
- tenant overlay 中的租户修改配置
- runtime overlay 的 CMS 必需配置

合成原则：

- 平台只补必要默认值，不覆盖来源站的明确配置
- 平台保留显式冲突诊断，而不是静默吞掉

### 变化 3: `postprocess` 职责收缩

`postprocess` 继续存在，但只做：

- 变体拆分
- manifest 标注
- 保留路由资源校验
- 极少量安全修补

不再默认承担：

- 通用 auth bar 注入
- Bootstrap CDN 注入
- 主题无感 DOM 强插

这些能力应改为：

- 优先通过 runtime overlay partial / shortcode / data contract / route stub 暴露
- 只有 legacy 主题才走兼容补丁

### 变化 4: 构建阶段必须注入平台接管闭环

虽然不再使用“猜模板 + 后贴补丁”的方式，但 builder 仍必须在 Hugo 构建前把以下平台能力明确注入工作区：

- 登录入口与登录后状态 partial
- 注册入口与匿名用户 CTA
- 订阅页、购买页、账户页的保留路由模板
- 付费内容 gate shortcode / partial
- 访问规则数据文件与 route contract 清单
- 主题可调用的 CTA 组件与默认样式资源

换句话说，平台不是退出主题层，而是把接管能力产品化、组件化，并作为工作区的一部分进入 Hugo。

## 8.4 Builder 输出契约升级

建议引入 `manifest v2`，每个 route 至少记录：

- `route_path`
- `content_id`
- `workspace_revision_id`
- `variant_mode`
  取值建议：`public_only` / `full_page_gate` / `mixed_blocks`
- `visibility`
- `required_tier_level`
- `requires_login`
- `supports_paid_once`
- `teaser_available`
- `template_origin`
  标记命中的是 base theme、tenant overlay 还是 cms runtime
- `gate_template`
  标记使用了哪一种 gate 组件或默认 CTA 模板
- `reserved_route`
  是否为平台接管路由，例如登录、订阅、购买、账户页

## 8.5 Builder 构建前必须生成的工作区目录

P1 起 builder 在调用 Hugo 前，必须把 `workspace revision` 物化成一个 Hugo 可直接消费的完整目录。  
该目录不是“调试产物”，而是 Hugo 构建输入的唯一真相来源。

建议最小目录如下：

```text
materialized/
  config/
    _default/
      hugo.yaml
      languages.yaml
      menus.yaml
      params.yaml
      permalinks.yaml
      taxonomies.yaml
      outputs.yaml
      module.yaml
  content/
  layouts/
  assets/
  data/
    cms/
      access-rules.json
      routes.json
      auth.json
      commerce.json
      workspace.json
  i18n/
  archetypes/
  static/
    _cms/
      css/
      js/
      img/
  themes/
    active/
    cms-runtime/
```

生成规则：

1. `content/`
   来自 `source/base/content` 与 `source/overlay/content` 的合并结果；若内容仍由 DB 主控，则先把 DB 内容导出到 `source/overlay/content` 再参与合并
2. `layouts/`
   只放租户显式覆盖的 template；不放通用 fallback
3. `assets/` / `data/` / `i18n/` / `static/`
   先放租户 overlay，再补站点源层可编辑内容
4. `themes/active`
   放当前主主题或导入站点附带主题
5. `themes/cms-runtime`
   放平台 runtime 能力层与最低优先级 fallback
6. `config/_default/*`
   由 base config、tenant config、runtime config 合成，禁止只生成一份扁平 `config.yaml`

实施要求：

- 每次 build 都必须生成一份可落盘重放的 `materialized/`
- build diagnostics 里要记录这次 materialization 的输入 revision、hash、生成文件计数和冲突摘要
- 构建失败时不得删除 `materialized/`，否则无法排查 lookup order 与配置冲突

## 8.6 Builder 构建前必须生成的模板、组件与保留资源

builder 在构建前必须把以下 runtime 能力放入 `themes/cms-runtime` 或 namespaced project files 中。

### 8.6.1 低优先级 fallback 模板

这些模板只能放在 `themes/cms-runtime/layouts/`，不能放到项目根 `layouts/`，否则会覆盖第三方主题：

```text
themes/cms-runtime/layouts/
  _default/
    baseof.html
    single.html
    list.html
    taxonomy.html
    term.html
    404.html
    cms-login.html
    cms-register.html
    cms-subscribe.html
    cms-purchase.html
    cms-account.html
  index.html
```

用途：

- 当主题没有提供对应模板时，让 Hugo 自己在 theme chain 中继续命中 `cms-runtime`
- 当主题提供了这些模板时，由主题自己接管，platform 不再硬插 DOM

### 8.6.2 namespaced partial / shortcode / render hook

这些文件可以安全放在 project root 或 runtime theme 中，因为它们使用 `cms/*` 命名空间，不会和常见主题命名冲突：

```text
layouts/partials/cms/
  auth_nav.html
  login_cta.html
  subscribe_cta.html
  purchase_cta.html
  gate.html
  gate_block.html
  gate_page.html
  account_links.html
  paywall_notice.html

layouts/shortcodes/
  cms_gate.html
  cms_teaser.html
  cms_subscribe_button.html
  cms_login_button.html

layouts/_default/_markup/
  render-link.cms-auth.html
  render-heading.cms-anchor.html
```

用途：

- 主题显式接入时，直接调用这些组件
- 主题未接入时，由 `cms-runtime` 的 fallback template 主动调用

### 8.6.3 Builder 必须生成的数据文件

```text
data/cms/
  access-rules.json
  routes.json
  auth.json
  commerce.json
  workspace.json
```

字段要求：

- `access-rules.json`
  页面级与区块级访问规则、gate mode、tier/purchase 条件
- `routes.json`
  所有 route 的 path、kind、layout、reserved 标记、canonical、redirect 信息
- `auth.json`
  登录、注册、账户页 URL，cookie domain，登录态轮询端点
- `commerce.json`
  订阅页、购买页、plan 列表摘要、内容购买 CTA 配置
- `workspace.json`
  当前 revision、theme、language、overlay 来源、capability profile

### 8.6.4 Builder 必须生成的保留静态资源

```text
static/_cms/css/
  auth-shell.css
  commerce-shell.css
  paywall.css

static/_cms/js/
  auth-bridge.js
  gate-actions.js
  account-shell.js

static/_cms/img/
  lock.svg
  subscribe.svg
  account.svg
```

要求：

- runtime 组件默认可直接工作，不依赖主题作者额外写 CSS/JS
- 主题可以覆盖样式，但不能要求平台闭环必须由主题补全

### 8.6.5 `themes/cms-runtime` 最小文件清单

以下文件是 P1 的最小文件清单，建议逐文件建账：

| 文件 | 类型 | 必须性 | 职责 |
|---|---|---|---|
| `themes/cms-runtime/layouts/_default/baseof.html` | layout | 必须 | fallback 基础壳，统一引入 `_cms` 资源与 `cms/*` partial |
| `themes/cms-runtime/layouts/_default/single.html` | layout | 必须 | 普通单页 fallback，负责调用 `gate_page` / `gate_block` |
| `themes/cms-runtime/layouts/_default/list.html` | layout | 必须 | section/list fallback |
| `themes/cms-runtime/layouts/_default/taxonomy.html` | layout | 必须 | taxonomy fallback |
| `themes/cms-runtime/layouts/_default/term.html` | layout | 必须 | taxonomy term fallback |
| `themes/cms-runtime/layouts/index.html` | layout | 必须 | 首页 fallback |
| `themes/cms-runtime/layouts/_default/404.html` | layout | 必须 | 404 fallback |
| `themes/cms-runtime/layouts/_default/cms-login.html` | layout | 必须 | 登录页壳 |
| `themes/cms-runtime/layouts/_default/cms-register.html` | layout | 必须 | 注册页壳 |
| `themes/cms-runtime/layouts/_default/cms-subscribe.html` | layout | 必须 | 订阅页壳 |
| `themes/cms-runtime/layouts/_default/cms-purchase.html` | layout | 必须 | 单篇购买页壳 |
| `themes/cms-runtime/layouts/_default/cms-account.html` | layout | 必须 | 账户页壳 |
| `themes/cms-runtime/layouts/partials/cms/auth_nav.html` | partial | 必须 | 登录态/匿名态顶部入口 |
| `themes/cms-runtime/layouts/partials/cms/gate.html` | partial | 必须 | 通用 gate 分发器 |
| `themes/cms-runtime/layouts/partials/cms/gate_page.html` | partial | 必须 | 整页 gate UI |
| `themes/cms-runtime/layouts/partials/cms/gate_block.html` | partial | 必须 | 区块 gate UI |
| `themes/cms-runtime/layouts/partials/cms/login_cta.html` | partial | 必须 | 登录 CTA |
| `themes/cms-runtime/layouts/partials/cms/subscribe_cta.html` | partial | 必须 | 订阅 CTA |
| `themes/cms-runtime/layouts/partials/cms/purchase_cta.html` | partial | 必须 | 购买 CTA |
| `themes/cms-runtime/layouts/partials/cms/account_links.html` | partial | 必须 | 账户中心导航 |
| `themes/cms-runtime/layouts/shortcodes/cms_gate.html` | shortcode | 必须 | block/page gate 标记入口 |
| `themes/cms-runtime/data/cms/default-copies.yaml` | data | 建议 | 默认文案 |
| `themes/cms-runtime/i18n/zh.yaml` | i18n | 必须 | 中文 runtime 文案 |
| `themes/cms-runtime/i18n/en.yaml` | i18n | 必须 | 英文 runtime 文案 |
| `themes/cms-runtime/static/_cms/css/auth-shell.css` | static | 必须 | 认证壳样式 |
| `themes/cms-runtime/static/_cms/css/paywall.css` | static | 必须 | paywall 样式 |
| `themes/cms-runtime/static/_cms/js/auth-bridge.js` | static | 必须 | 登录态桥接 |
| `themes/cms-runtime/static/_cms/js/gate-actions.js` | static | 必须 | gate CTA 动作 |

逐文件规范：

- layout 文件只能依赖 `data/cms/*`、`cms/* partial`、Hugo 标准上下文
- partial 不得直接依赖某个具体主题的 DOM 结构
- static 资源必须以 `/_cms/` 前缀输出，防止污染主题静态路径

## 8.7 如何真正让 Hugo 自己执行 lookup order

这一节是实施关键。  
“让 Hugo 自己 lookup” 的意思不是完全不插入平台能力，而是平台不再在 builder 里手工判断该用哪个模板，而是把优先级变成 Hugo 可理解的文件系统与 theme/module 顺序。

### 8.7.1 物理优先级

最终优先级应固定为：

`tenant overlay project root > active theme > cms-runtime fallback`

落实方式：

1. 租户自己覆盖的 `layouts/assets/data/i18n/static` 放 `materialized/` 根目录
2. 主主题放 `materialized/themes/active`
3. CMS fallback 与接管模板放 `materialized/themes/cms-runtime`
4. 根配置里以 theme chain 或 module import 明确声明 `active` 和 `cms-runtime`

### 8.7.2 为什么 fallback 不能继续放项目根

如果把 `_default/list.html`、`_default/single.html` 这类 fallback 直接写到项目根：

- 它们会天然压过第三方主题
- Hugo 虽然在“自己 lookup”，但看到的已是平台预先篡改过的最高优先级模板

这会重新回到今天的问题。  
因此通用 fallback 只能作为低优先级 theme/module 存在。

### 8.7.3 哪些文件可以放项目根

以下内容可以放在项目根，因为它们本来就代表租户/平台对站点的显式覆盖：

- `content/` 中的租户内容
- `layouts/partials/cms/*`
- `layouts/shortcodes/cms_*`
- `data/cms/*`
- `static/_cms/*`
- 租户手工覆盖的 `layouts/*`

原则：

- namespaced CMS 组件可以放高优先级，因为它们不是为了抢第三方主题的 `_default` 命中
- 通用 fallback 页面不能放高优先级

### 8.7.4 配置合成要求

builder 必须生成一份可验证的 `config/_default/module.yaml` 或等效配置，使 Hugo 的 theme/module 链在每次构建中确定一致。

最低要求：

- 显式声明 active theme
- 显式声明 cms-runtime
- 显式声明 mounts 或目录来源摘要
- diagnostics 中记录最终 theme/module 链顺序

### 8.7.4.1 `config/_default/hugo.yaml` 合成规则

职责：

- 站点级基础开关
- `baseURL`
- `theme` 或 module 入口
- pagination / canonify / uglyURLs / defaultContentLanguage

合成优先级：

`tenant explicit override > imported/base explicit value > platform runtime default`

建议字段：

- `baseURL`
- `title`
- `theme`
- `defaultContentLanguage`
- `defaultContentLanguageInSubdir`
- `pagination.pagerSize`
- `enableRobotsTXT`
- `canonifyURLs`
- `disableKinds`
- `markup`
- `buildDrafts`
- `buildFuture`

冲突处理：

- `baseURL` 只能由域名绑定层与 tenant override 决定，imported site 的旧值只作参考，不直接透传
- `theme` 由 builder 统一生成，不允许来源站直接覆盖最终 theme chain

### 8.7.4.2 `config/_default/languages.yaml` 合成规则

职责：

- 多语言声明
- 每语言权重、名称、禁用状态、路径策略

优先级：

`tenant explicit override > imported/base language config > platform default`

字段：

- `languages.<code>.languageName`
- `languages.<code>.weight`
- `languages.<code>.disabled`
- `languages.<code>.title`
- `languages.<code>.params`
- `languages.<code>.menus`

要求：

- tenant 可以关闭某语言，但不能产生无默认语言状态
- 若 imported site 含多语言，导入器必须尽量原样保留语言代码与权重

### 8.7.4.3 `config/_default/menus.yaml` 合成规则

职责：

- 所有语言的 `main/footer/sidebar` 菜单

优先级：

`tenant manual menu > tenant auto-generated menu > imported/base menu > runtime fallback menu`

字段：

- `menus.<lang>.<menu_name>[]`
  - `name`
  - `pageRef`
  - `url`
  - `weight`
  - `identifier`
  - `parent`
  - `pre`
  - `post`
  - `params`

要求：

- `navigation_mode=manual` 时，不自动插入 menu items
- `navigation_mode=auto` 时，从 section/content/domain 生成最小菜单
- `navigation_mode=hybrid` 时，保留 tenant 手工项并补最小系统项

### 8.7.4.4 `config/_default/params.yaml` 合成规则

职责：

- 主题参数
- 平台 runtime 可安全暴露的站点 params

优先级：

`tenant theme params > imported/base params > active theme defaults > runtime fallback params`

字段分层：

- `params.brand`
  - `logo`
  - `favicon`
  - `cover`
  - `accent_color`
- `params.author`
- `params.social`
- `params.features`
- `params.cms`
  - `runtime_enabled`
  - `auth_entry_mode`
  - `commerce_entry_mode`
  - `gate_style`

要求：

- `params.cms.*` 为平台保留命名空间
- 平台不得把运行时能力散写到主题自己的任意 params key 下

### 8.7.4.5 `config/_default/permalinks.yaml` 合成规则

职责：

- section/type 的 URL pattern

优先级：

`tenant explicit override > imported/base explicit value > runtime default`

字段：

- `permalinks.posts`
- `permalinks.pages`
- `permalinks.docs`
- 其他 section-specific rules

要求：

- 若内容已导入且 `logical_path` 与历史 URL 有强绑定，导入阶段必须记录原始 permalink 策略
- permalink 变更必须触发全量 route diff

### 8.7.4.6 `config/_default/taxonomies.yaml` 合成规则

职责：

- taxonomy key 到路径的映射

优先级：

`tenant explicit override > imported/base explicit value > platform default(category/tag)`

字段：

- `taxonomies.category`
- `taxonomies.tag`
- 可选自定义 taxonomy

要求：

- 平台默认只保障 `category`、`tag`
- 若导入站使用额外 taxonomy，`full_site` 模式下必须保留

### 8.7.4.7 `config/_default/outputs.yaml` 合成规则

职责：

- Home / Page / Section / Taxonomy 的 output formats

优先级：

`imported/base explicit value > tenant explicit override > runtime minimum additions`

字段：

- `outputs.home`
- `outputs.page`
- `outputs.section`
- `outputs.taxonomy`
- `outputs.term`

要求：

- runtime 至少确保 HTML 输出可用
- 若来源站声明 RSS/JSON/Search index 等输出，导入模式下尽量保留

### 8.7.4.8 `config/_default/module.yaml` 合成规则

职责：

- theme chain / module imports / mounts 摘要

字段：

- `imports[]`
  - `path`
  - `disable`
- `mounts[]`
  - `source`
  - `target`
- `replacements`

最小约束：

- `active` 与 `cms-runtime` 都必须显式出现在最终链条里
- `cms-runtime` 必须位于 `active` 之后
- tenant overlay 不通过 module import 表达，而通过项目根目录高优先级表达

### 8.7.5 必须补的集成测试

至少需要以下用例来锁定 lookup 行为：

1. active theme 提供 `single.html`，cms-runtime 也提供
   结果必须命中 active theme
2. active theme 缺 `list.html`，cms-runtime 提供
   结果必须命中 cms-runtime
3. tenant overlay 提供 `layouts/_default/single.html`
   结果必须覆盖 active theme
4. namespaced `partials/cms/gate.html`
   主题显式调用时必须可命中
5. theme switch 后同一内容 route
   `routes.json` 与 `manifest v2` 不得漂移

## 8.8 Builder 构建后必须生成的目录与产物

Hugo 执行完成后，builder 还必须做一次受控后处理，产出最终站点目录：

```text
{tenant_root}/
  public/
  protected/
    blur/
    full/
  workspaces/
    revisions/<id>/manifest/
      manifest.v2.json
      routes.json
      access-rules.json
      build-summary.json
```

职责拆分：

1. `public/`
   完全公开内容与公开资源
2. `protected/full/`
   登录或授权后可访问的完整版页面
3. `protected/blur/`
   未授权访问时的 teaser/gate 版页面
4. `manifest.v2.json`
   Router 唯一消费的站点访问索引
5. `build-summary.json`
   记录 route 数、gate 数、reserved route 数、template origin 分布、fallback 命中分布

### 8.8.1 `manifest v2` 建议完整字段

```json
{
  "tenant_id": 2,
  "workspace_revision_id": 123,
  "build_id": "20260509-abc",
  "manifest_version": 2,
  "theme_chain": ["active", "cms-runtime"],
  "entries": [
    {
      "route_path": "/posts/hello/",
      "route_kind": "content",
      "content_id": 88,
      "language": "zh",
      "layout": "single",
      "template_origin": "active_theme",
      "variant_mode": "mixed_blocks",
      "public_path": "public/posts/hello/index.html",
      "blur_path": "protected/blur/posts/hello/index.html",
      "full_path": "protected/full/posts/hello/index.html",
      "visibility": "subscription_required",
      "requires_login": true,
      "required_tier_level": 2,
      "supports_paid_once": false,
      "teaser_available": true,
      "gate_template": "cms/gate_block",
      "reserved_route": false,
      "rule_id": "route-88-zh",
      "rule_hash": "sha256:..."
    }
  ],
  "reserved_routes": [
    {
      "route_path": "/_cms/login",
      "route_kind": "reserved_platform",
      "template_origin": "cms-runtime",
      "reserved_route": true
    }
  ]
}
```

### 8.8.2 `build-summary.json` 最低字段

- `pages_total`
- `routes_total`
- `reserved_routes_total`
- `gated_pages_total`
- `gated_blocks_total`
- `active_theme_templates_used`
- `cms_runtime_templates_used`
- `tenant_override_templates_used`
- `fallback_hits`
- `config_conflicts`
- `materialized_hash`

### 8.8.3 `routes.json` 逐字段定义

`routes.json` 是站点构建后的路由清单，偏向“站点结构与发布视角”。  
它既服务 Router，也服务编辑器、内容管理页和 route diff。

建议结构：

```json
{
  "workspace_revision_id": 123,
  "generated_at": "2026-05-09T10:00:00+08:00",
  "routes": [
    {
      "route_id": "route-88-zh",
      "route_path": "/posts/hello/",
      "canonical_path": "/posts/hello/",
      "language": "zh",
      "route_kind": "content",
      "source_kind": "leaf_bundle",
      "content_id": 88,
      "logical_path": "posts/hello",
      "source_path": "content/posts/hello/index.md",
      "layout": "single",
      "section_path": "posts",
      "reserved_route": false,
      "redirect_from": [],
      "public": true,
      "protected": true,
      "public_path": "public/posts/hello/index.html",
      "blur_path": "protected/blur/posts/hello/index.html",
      "full_path": "protected/full/posts/hello/index.html",
      "template_origin": "active_theme"
    }
  ]
}
```

字段定义：

- `workspace_revision_id`
  当前 route 集合所属 revision
- `generated_at`
  生成时间
- `routes[]`
  route 列表
- `route_id`
  route 稳定标识，推荐由 `content_id + language + route_path hash` 构成
- `route_path`
  当前 route 实际访问路径
- `canonical_path`
  canonical 路径
- `language`
  语言代码
- `route_kind`
  `content` / `section` / `taxonomy` / `term` / `reserved_platform` / `system`
- `source_kind`
  `regular_page` / `leaf_bundle` / `branch_bundle` / `generated`
- `content_id`
  关联内容 ID，无则为空
- `logical_path`
  Hugo 逻辑路径
- `source_path`
  生成该 route 的源文件
- `layout`
  最终 layout 标识
- `section_path`
  所属 section
- `reserved_route`
  是否保留路由
- `redirect_from`
  历史 alias 或 redirect 来源
- `public`
  是否存在 public 版本
- `protected`
  是否存在 protected 版本
- `public_path` / `blur_path` / `full_path`
  产物路径
- `template_origin`
  `tenant_overlay` / `active_theme` / `cms_runtime`

### 8.8.4 `access-rules.json` 逐字段定义

`access-rules.json` 是访问控制规则清单，偏向“谁可以看什么”的业务视角。  
它必须与 `routes.json` 一一可关联，但不和 route 结构混成同一层。

建议结构：

```json
{
  "workspace_revision_id": 123,
  "rules": [
    {
      "rule_id": "route-88-zh",
      "route_path": "/posts/hello/",
      "content_id": 88,
      "page_access": {
        "scope": "page",
        "mode": "subscription_required",
        "requires_login": true,
        "required_tier_level": 2,
        "required_plan_ids": [3, 4],
        "supports_paid_once": false,
        "cta_policy": "subscribe_first"
      },
      "blocks": [
        {
          "block_id": "b2",
          "scope": "block",
          "mode": "paid_once",
          "requires_login": true,
          "required_tier_level": 0,
          "required_plan_ids": [],
          "supports_paid_once": true,
          "cta_policy": "purchase_first",
          "teaser_mode": "keep_intro"
        }
      ]
    }
  ]
}
```

字段定义：

- `rules[]`
  route 对应的访问规则
- `rule_id`
  与 `routes.json.route_id` 或 `manifest v2.rule_id` 对齐
- `route_path`
  route 路径
- `content_id`
  关联内容 ID
- `page_access.scope`
  固定为 `page`
- `page_access.mode`
  `public` / `login_required` / `subscription_required` / `tier_required` / `paid_once` 等
- `page_access.requires_login`
  是否要求登录
- `page_access.required_tier_level`
  tier 门槛
- `page_access.required_plan_ids`
  指定 plan 白名单
- `page_access.supports_paid_once`
  是否支持单篇购买通路
- `page_access.cta_policy`
  `login_first` / `subscribe_first` / `purchase_first` / `mixed`
- `blocks[]`
  区块级规则
- `blocks[].block_id`
  block AST 稳定标识
- `blocks[].teaser_mode`
  `hide_all` / `keep_title` / `keep_intro` / `blur_content`

一致性要求：

- `routes.json` 负责站点路径与产物位置
- `access-rules.json` 负责访问策略
- `manifest v2` 负责 Router 快速消费
- 三者必须由同一 revision、同一次 build 同步生成

## 8.9 保留路由实施规格

平台接管闭环的保留路由建议固定为：

- `/_cms/login`
- `/_cms/register`
- `/_cms/logout`
- `/_cms/subscribe`
- `/_cms/purchase`
- `/_cms/account`
- `/_cms/account/subscriptions`
- `/_cms/account/purchases`

实施要求：

1. builder 必须把这些路由写入 `routes.json` 与 `manifest v2`
2. runtime overlay 必须提供这些路由的默认模板壳
3. Router 必须能识别这些 route 为 `reserved_platform`
4. 主题 CTA 一律通过 `data/cms/auth.json` 与 `data/cms/commerce.json` 获取这些 URL
5. 若未来前端壳从 Hugo fallback 切到 SPA/SSR，这些路由标识仍然保留，不影响内容 route contract

## 8.10 Gate 组件实施规格

平台至少提供四类 gate 组件：

1. `gate_page`
   整页不可见时使用
2. `gate_block`
   区块级付费或登录门槛时使用
3. `subscribe_cta`
   订阅引导
4. `purchase_cta`
   单篇购买引导

每个组件至少要支持以下输入：

- `mode`
- `required_tier_level`
- `content_id`
- `tenant_id`
- `login_url`
- `subscribe_url`
- `purchase_url`
- `teaser_html`
- `cta_variant`

默认行为：

- 未登录用户优先显示 `login_cta`
- 已登录未订阅用户显示 `subscribe_cta`
- 支持单篇购买时显示 `purchase_cta`
- 内容既可订阅又可购买时，按 `cta_policy` 决定主按钮顺序

---

## 9. Import 与整站迁移变更设计

## 9.1 导入模式拆分

明确拆成三类：

1. `content_only`
   只抽取内容、分类、标签、菜单、媒体
2. `full_site`
   尽可能保留 Hugo 站点全部工作区结构
3. `hybrid`
   保留主题和配置骨架，但内容进入平台受控模型

## 9.2 `full_site` 的导入结果

`full_site` 模式下，导入器至少要接收：

- `config/`
- `content/`
- `layouts/`
- `assets/`
- `data/`
- `i18n/`
- `static/`
- `archetypes/`
- `themes/` 或 module 引用信息

导入后：

- 落地为一个 `workspace revision`
- 同时提取可结构化的内容到 `contents`
- 保存原始 `source_path`、`bundle_kind`、`front matter`

这意味着“导入”不再只是把内容入库，而是创建可构建、可预览、可回滚的完整站点基线。

## 9.3 预检报告要回答什么

新的 preflight 需要明确给出：

- 是否检测到完整 Hugo 工作区
- 是否依赖 Hugo Modules / npm / PostCSS / 外部 binary
- 是否存在平台暂不支持的 output format / mount 方式
- 是否可以转成 `managed editable`
- 是否只能作为 `site-locked imported workspace`

## 9.4 主题导入与整站导入的关系

以后不应再把“主题导入”和“整站导入”混成一件事。

建议定义三种交付态：

1. `managed theme`
   平台理解它的参数、模板契约和编辑面
2. `compatible hugo theme`
   平台能运行，但编辑能力有限
3. `site-locked workspace`
   平台保留整站结构并负责构建、域名、登录、订阅，但不承诺通用化在线编辑

---

## 10. 编辑器与所见即所得设计约束

## 10.1 预览必须基于同一个工作区 revision

否则仍会出现“编辑器看到 A、builder 输出 B”。

因此：

- 编辑保存时先写 overlay
- 生成新 revision
- 预览和正式构建都基于这个 revision

## 10.2 编辑器可操作面分层

不是所有租户都开放同样的编辑能力。

建议按工作区能力开放：

- 内容编辑
- 菜单编辑
- theme params 编辑
- config 编辑
- layout 覆盖编辑
- assets/data/i18n 编辑

能力来源：

- `tenant_site_workspaces.capabilities_json`
- creator plan feature limits
- 工作区 mode

## 10.3 内容编辑的数据最小单元

平台需要同时支持：

- 整篇访问规则
- 区块访问规则
- Hugo front matter passthrough
- page bundle 资源关联

所以内容编辑存储不能只剩“Markdown 正文 + 少量结构化字段”，而要保留：

- block AST
- 原始 front matter
- logical path
- bundle kind
- gate annotations

## 10.4 从平台主题修复到完整 Hugo 可视化编辑闭环

这部分对应 [platform-theme-review-and-creator-strategy.md](/Users/chenliliang/Documents/cms/docs/platform-theme-review-and-creator-strategy.md) 的进一步演化。

那份文档解决了两件重要但仍然偏局部的问题：

1. 平台主题从 GoEngine 迁到 Hugo 时的变量和模板兼容问题
2. 创作者中心围绕发布中心、变现中心、升级中心的产品组织问题

它的价值在于：

- 证明了平台主题必须真正说 Hugo 的语言
- 证明了内容发布、变现、套餐设置、构建预览必须走一条链

但它仍然是“主题修复 + 创作者工作流重组”的视角，还没有把“整站工作区”立为第一等对象。

向本站点工作区闭环演化时，需要做四个升级：

1. 从“修平台主题变量映射”升级到“所有站点输入都进入 workspace revision”
2. 从“发布后给一个预览链接”升级到“预览与正式构建使用同一 materialized workspace”
3. 从“内容和套餐双向关联”升级到“access contract + route contract + gate component”
4. 从“主题模板修复”升级到“tenant overlay / active theme / cms-runtime 的完整 lookup 链”

因此，这份文档把那份文档里的“平台主题修复”吸收为：

- active theme 的 Hugo 化
- platform themes 的 runtime-overlay compatible 规范
- 创作者中心发布/变现流程对 workspace revision 的前台入口

## 10.5 从 CloudCannon 路线图到完整站点工作区闭环

这部分对应 [cloudcannon-hugo-implementation-roadmap.md](/Users/chenliliang/Documents/cms/docs/cloudcannon-hugo-implementation-roadmap.md) 的进一步演化。

那份文档已经给出了很强的能力拼图：

- `AccessPolicyV3`
- `AccessManifestV2`
- `ContentWorkspace`
- Source / Content / Data / Visual Editor 的回源矩阵
- Git provider / preview site / 协作流

它的不足不在能力定义，而在“对象还是 content-centric，不是 site-workspace-centric”。

要演化成完整闭环，需要做五个收敛：

1. 把 `ContentWorkspace` 扩展为 `Site Workspace + Content Workspace`
2. 把 `AccessManifestV2` 扩展并并入本设计的 `manifest v2 + routes.json + access-rules.json`
3. 把 Visual Editor 的保存目标从“组件 props / front matter / data files”提升到“workspace revision 中的 overlay 文件集”
4. 把 preview site 从“分支预览能力”提升到“任意 revision 可预览能力”
5. 把 Git / editor / build / access-check 都挂到同一个 workspace lifecycle 上

换句话说：

- CloudCannon 路线图给了编辑器和访问控制的能力模型
- 本文档把这些能力放回到一个租户站点工作区里统一编排

## 10.6 Hugo 可视化编辑与内容管理闭环实施规格

完整闭环下，编辑器不再是“单内容页的附属品”，而是工作区的一组视图。

建议固定四类编辑视图：

1. `Content Editor`
   编辑 `content/` 与 front matter，对应文章、页面、section index
2. `Data Editor`
   编辑 `data/` 与一部分 `config/_default/params.*`
3. `Theme/Template Editor`
   编辑 `layouts/`、`assets/`、局部 partial override
4. `Visual Editor`
   在可映射组件场景下编辑页面块、front matter、data source 绑定

四类视图必须共享以下底层约束：

- 读取同一个 `workspace revision`
- 保存写入 `source/overlay`
- 每次保存都生成新的 draft revision
- 预览与发布均基于该 revision materialize

### 10.6.1 Visual Editor 首版可视化范围

首版不承诺“任意 Hugo 主题完全可视化”，而是按 capability profile 分层：

1. `platform-native`
   平台主题，支持完整可视化编辑
2. `runtime-compatible`
   支持部分可视化，至少可识别文章区块、hero、toc、cta、导航
3. `site-locked`
   仅支持 source/data/content 编辑，不承诺通用可视化拖拽

### 10.6.2 Visual Editor 的组件识别来源

组件识别不应来自 HTML 反向猜测，而应来自：

- front matter schema
- `data/` 文件 schema
- 平台声明的 component contract
- 可选的 theme capability descriptor

也就是说，Visual Editor 的基础不是“看 build 后页面长什么样”，而是“知道这个 workspace 里哪些文件、哪些 front matter、哪些 partial 可以被安全编辑”。

### 10.6.3 内容管理闭环

站点工作区闭环下，内容管理页至少要同时看到：

- 内容逻辑路径 `logical_path`
- bundle kind
- route path
- 当前 layout
- access contract 摘要
- 所属 workspace revision
- 是否被 theme/data/layout override 影响

这样创作者管理的不是抽象的 DB 列表，而是站点工作区中的真实页面对象。

---

## 11. 变现接管契约设计

## 11.1 统一访问规则模型

建议把内容访问控制统一抽象为 `access contract`：

- `scope`
  取值建议：`page` / `block`
- `mode`
  取值建议：`public` / `login_required` / `subscription_required` / `tier_required` / `paid_once`
- `required_plan_ids`
- `required_tier_level`
- `price_rule`
- `cta_policy`

内容表中的 `visibility`、`access_policy`、`pricing_rule` 可以继续保留，但应被约束为同一个 contract 的不同投影。

## 11.2 Builder 如何消费 access contract

builder 不负责支付扣款逻辑本身，但必须负责把“内容访问规则”转换成完整站点可运行的前台契约。  
因此 builder 至少要做四件事：

1. 输出 route 访问元数据
2. 生成对应的可见性变体
3. 把 gate / teaser / CTA 所需模板能力注入 runtime overlay
4. 为登录、注册、订阅、购买保留路由生成可发布页面入口

变体建议：

- `public`
  完全可公开访问
- `blur`
  保留 teaser、标题、SEO 和引导 CTA
- `full`
  授权后访问的完整页面

补充要求：

- 如果内容是整页订阅门槛，builder 需要生成 route 级 gate 元数据
- 如果内容是区块级付费，builder 需要保留 teaser + block gate 标记
- 如果站点主题没有提供自定义 gate 组件，builder 注入的 runtime overlay 默认组件必须可直接工作

## 11.3 Theme 如何消费 access contract

主题不应该知道支付细节，但需要拿到稳定的模板上下文。

建议在 runtime overlay 中提供：

- `.Site.Data.cms.access`
- `.Site.Data.cms.routes`
- `.Site.Data.cms.auth`
- `partials/cms/gate.html`
- `partials/cms/auth_nav.html`
- `partials/cms/subscribe_cta.html`
- `partials/cms/login_cta.html`
- `shortcodes/cms_gate.html`
- `layouts/_default/_markup/render-link.cms-auth.html`

主题只需要决定：

- 受限内容放在哪里渲染
- teaser 和 CTA 用什么 UI 呈现

如果主题不消费这些组件：

- 平台仍需通过 runtime overlay 提供默认可工作的受限页、订阅入口页和账户相关页
- 对 legacy 主题才保留有限 postprocess 兼容

## 11.4 Router / access-check v2

当前 access-check 是按查询参数拼接。  
下一版建议改为：

- Router 从 `manifest v2` 直接读取 route rule
- 请求后端 `access-check v2`
- 参数尽量收敛为：
  - `tenant_id`
  - `route_path`
  - `content_id`
  - `rule_id` 或 `rule_hash`

后端只负责：

- JWT 用户身份
- creator/admin bypass
- active subscription / tier qualification
- one-time purchase qualification

这样规则来源更单一，也更适合缓存和排查。

补充要求：

- `access-check v2` 仍然是闭环里的关键一环，不能被弱化
- 只是它不再自己拼装规则，而是消费 builder 产出的统一 route contract

---

## 12. 域名、路由与站点 URL 设计

## 12.1 域名绑定继续复用现有表

`tenant_domains` 仍可作为域名绑定主表。  
需要补的是它与工作区构建的统一关系：

- `active primary domain` 决定 canonical site URL
- 没有自定义域名时，回退到平台子域
- 构建时 `baseURL` 从工作区与域名绑定共同决定

## 12.2 保留平台接管路由

平台需要保留一组保留路由用于登录、注册、订阅、购买、账户中心，例如：

- `/_cms/login`
- `/_cms/register`
- `/_cms/subscribe`
- `/_cms/purchase`
- `/_cms/account`

主题可以通过 partial/CTA 引导用户进入这些路由，但不应自己实现完整认证与订阅流程。

这些保留路由不是“纯 Router 层动态页面”的概念，而应在构建阶段就进入站点契约：

- 要么由 runtime overlay 提供对应模板与静态入口
- 要么由 Router 对保留前缀统一接管
- 最终都必须体现在 `manifest v2` 与 route contract 中，确保站点、Router、支付流程是一条闭环链路

---

## 13. 向后兼容与迁移策略

## 13.1 对现有租户的默认迁移

现有基于 `tenant_theme_config` 的租户在迁移时可自动创建：

- 一个 `tenant_site_workspace`
- 一个 bootstrap revision
- 一个 base layer 指向当前平台主题或市场主题
- 一个 overlay 层承载当前 DB 导出的内容

这样旧租户仍能沿用现有 builder 逻辑，只是被包装进新模型。

## 13.2 Legacy 与新模式并行

P0-P1 阶段允许两种构建输入模式并行：

- `db_export_legacy`
- `workspace_overlay`

切换条件：

- 新导入的整站项目直接进入 `workspace_overlay`
- 旧租户按 tenant 级别逐步迁移

## 13.3 对平台主题的兼容

平台现有 fallback 模板和 postprocess 逻辑不能立即删除。  
建议分三层兼容：

1. `legacy platform theme`
   继续允许 fallback/postprocess
2. `runtime-overlay compatible theme`
   优先走 partial/data/shortcode 契约
3. `full-site imported workspace`
   只保留最小 router/manifest 接管

---

## 14. 分阶段实施建议

## 14.1 P0: 模型与目录落地

- 新增 `tenant_site_workspaces`
- 新增 `tenant_workspace_revisions`
- 新增 `tenant_workspace_layers`
- 扩展 `contents`, `import_jobs`, `build_jobs`
- 扩展 `tenantfs`
- 为旧租户补 bootstrap workspace

## 14.2 P1: Overlay Builder

- builder 支持 `workspace_overlay` 模式
- 生成 `materialized workspace`
- runtime overlay 最低优先级接管 fallback
- runtime overlay 注入登录、注册、订阅、购买、gate、CTA、保留路由模板
- 产出 `manifest v2`

## 14.3 P2: Full-Site Import

- 导入器支持 `full_site`
- preflight 输出工作区能力报告
- 导入结果直接生成 workspace revision

## 14.4 P3: 编辑器与预览闭环

- 编辑器读写 overlay
- revision 化预览
- 内容结构保留 `logical_path` 与 `bundle_kind`

## 14.5 P4: Monetization Contract v2

- access contract 统一
- builder 生成 route rule
- builder 生成 auth/subscription/purchase 入口契约
- router/access-check 升级 v2
- 主题 partial/shortcode 契约稳定

## 14.6 P5: Git 与高级站点同步

- 启用 `tenant_git_config`
- 支持 Git 导入、增量同步、回滚
- 将 Git 仓库作为一种 base layer 来源

---

## 15. 风险与关键取舍

## 15.1 不建议把整个工作区直接存进数据库

原因：

- 文件数量大
- 二进制资源多
- 回滚与 diff 成本高

更合理方案：

- DB 存工作区索引、revision、layer 关系
- 文件树落租户文件系统

## 15.2 不建议继续扩大 builder 的硬编码 lookup 模拟

原因：

- Hugo lookup 组合过多
- 第三方主题约定差异大
- 补得越多，builder 语义越重

正确方向是：

- 完整组装工作区
- 让 Hugo 判断模板命中

## 15.3 不建议把所有第三方主题都承诺成“完全可视化编辑”

建议按能力分级，而不是给出虚假的全兼容承诺：

- 能运行
- 能导入
- 能整站托管
- 能有限配置
- 能完全受控编辑

---

## 16. 本设计的最终判断

要同时完成：

1. 多租户 Hugo 主控工作区
2. 多租户内容变现接管

核心不是继续增加 fallback，也不是继续把主题导入和内容导入混为一谈，而是把平台升级成：

`workspace-controlled Hugo platform with route-level monetization contract`

也就是：

- 站点由工作区驱动
- 构建由 revision 驱动
- 导入由工作区工件驱动
- 访问控制由统一 contract 驱动

只要这一层收住，Doks、PaperMod、整站迁移、在线编辑、主题覆盖、域名绑定、登录订阅接管，才会开始变成同一条链，而不是今天这样各自补洞。

---

## 17. 主规格整合原则

本节替代原本准备拆出的三份子文档：

1. `tenant-workspace-schema-migration-spec`
2. `workspace-overlay-builder-implementation-spec`
3. `full-site-import-and-access-contract-spec`

原因不是这些主题不重要，而是：

- 一旦拆开，术语和边界容易漂移
- 实现时会按子文档局部最优推进，偏离主设计
- builder / import / schema 三条线会重新各自定义自己的子模型

因此，本文件现在被定义为：

- 唯一主规格
- 唯一术语源
- 唯一字段定义源
- 唯一流程定义源

后续所有实现和评审，都应回指本文件中的对应章节，而不是再派生新的平行设计稿。

## 18. 设计到当前代码的逐模块映射

本节的作用不是列文件清单，而是明确：

- 现有代码里什么已经存在
- 什么可以复用
- 什么需要收缩
- 什么需要新增
- 每个模块在新设计里扮演什么角色

### 18.1 工作区与租户基础层

| 设计对象 | 当前代码 | 当前状态 | 新职责 | 动作 |
|---|---|---|---|---|
| `tenant_site_workspaces` | `internal/tenant/model.go` 中 `TenantThemeConfig` / `TenantGitConfig` | 只表达 theme/git 片段 | 提升为工作区主记录 | 新增表与 model；`TenantThemeConfig` 退化为兼容视图 |
| `tenant_workspace_revisions` | 无 | 缺失 | 工作区 revision 生命周期 | 新增 `internal/workspace` 或 `internal/tenant/workspace_*` model/service |
| `tenant_workspace_layers` | 无 | 缺失 | base/import/overlay/runtime 组合关系 | 新增 model/service |
| tenant 工作目录 | `pkg/tenantfs/tenantfs.go` | 只有 `themes/public/uploads` | 扩展到 `workspaces/revisions/...` | 扩展 `tenantfs`，保留旧路径兼容 |
| 域名绑定 | `internal/tenant/model.go` 的 `TenantDomain` | 已可用 | 成为 `baseURL` 生成来源 | 复用，增加工作区构建映射 |

### 18.2 Builder 主流程层

| 设计步骤 | 当前代码 | 当前状态 | 新职责 | 动作 |
|---|---|---|---|---|
| 读取 build 输入 | `internal/build/publisher.go`, `internal/render/ssg.go` | DB-first payload | 先读 workspace revision，再补 DB overlay | 保留 payload 预取，但改成 workspace-aware |
| 构建框架入口 | `internal/build/framework.go` | 当前是 `ExportToHugo -> InjectFallback -> Hugo -> PostProcess` | 改为 `Plan -> Materialize -> RuntimeInject -> Hugo -> VariantSynthesis` | 该文件为主要重构入口 |
| 内容导出 | `internal/build/content_exporter.go` | 直接导出简化 Hugo 站点 | 改为“DB 回写 tenant overlay 文件” | 大改，保留 front matter / taxonomy 生成能力 |
| section / taxonomy 结构 | `internal/build/sections.go`, `internal/build/menu.go` | 有部分导出逻辑 | 作为 overlay/materialize 的子步骤 | 复用后重组 |
| fallback 注入 | `internal/build/inject.go` | 当前偏“猜主题能力再补文件” | 改为只组装 `cms-runtime` 低优先级层 | 收缩职责，去掉 capability 猜测 |
| HTML 后处理 | `internal/build/postprocess.go` | 当前承担 auth/credit/bootstrap/paid split | 改为 `variant synthesis + manifest 标注 + 少量校验` | 大改，移除通用 DOM 强插职责 |
| Hugo 执行 | `internal/build/hugo_plugin.go` | 可复用 | 接收 `materialized/` 作为唯一输入 | 复用为执行器层 |
| 构建状态模型 | `internal/build/model.go` | 已有 `BuildJob`, `DiagnosticsJSON` | 增加 workspace-aware 字段 | 扩表 + model 更新 |
| manifest 写出 | `pkg/manifest/manifest.go` | 现为 v1，字段较少 | 扩展为 v2 或新增 v2 writer | 改造该包或新增 `pkg/manifestv2` |

### 18.3 Import 与整站迁移层

| 设计对象 | 当前代码 | 当前状态 | 新职责 | 动作 |
|---|---|---|---|---|
| import job 生命周期 | `internal/importer/model.go`, `internal/importer/service.go` | 已有 job/artifact/mapping/warning | 扩展支持 `full_site` / `workspace_revision` | 复用并扩表 |
| Hugo 站点解析 | `internal/importer/parser.go` | 当前偏 content-only | 扫描完整 workspace，保留 config/layouts/assets/data/i18n | 重点重构 |
| 导入静态文件 | `internal/importer/service.go` + `tenantfs` | 仅落 `static/` 到 tenant data | 变成落 `source/base/**` | 重构落盘目标 |
| 导入后执行 | `internal/importer/service.go` | 直接写 DB 内容、菜单、静态文件 | 先生成 bootstrap revision，再抽取结构化内容 | 主流程重构 |
| 导入与构建衔接 | `buildPublisher.PublishBuild` | 现可触发 build | 改为触发 workspace revision build | 复用 |

### 18.4 Theme 与模板管理层

| 设计对象 | 当前代码 | 当前状态 | 新职责 | 动作 |
|---|---|---|---|---|
| 平台主题管理 | `internal/template/handler.go`, `internal/template/theme.go` | 仍是 theme-centric | 成为 workspace base source 管理入口之一 | 保留上传/读取能力，改写落点 |
| theme upload | `internal/template/handler.go` | 验证 zip + 解压 theme | 可继续作为 `platform_theme` / `custom_zip` 来源 | 复用，增加 workspace bootstrap |
| tenant template edit | `internal/template/handler.go` | 文件级读写 | 改为读写 `source/overlay/layouts/**` | 改路径与权限模型 |
| theme compat patch | `internal/build/theme_compat.go` | 现在是主题兼容修补 | 变为导入/构建时的显式 compat 阶段 | 保留但边界收缩 |

### 18.5 Router 与访问控制层

| 设计对象 | 当前代码 | 当前状态 | 新职责 | 动作 |
|---|---|---|---|---|
| Router protected/public 选择 | `internal/router/router.go`, `pkg/manifest/manifest.go` | 已支持 public/protected | 改为消费 `manifest v2` + reserved routes | 重构读取层 |
| access-check client | `internal/router/access.go` | 通过 query 拼接参数 | 改为传 `route_path + rule_id/hash` | 收敛参数 |
| access-check server | `cmd/server/main.go` | 已支持 creator/admin/subscription/purchase | 改为消费 `access-rules.json` 对应 contract | 保留业务判断，改输入模型 |
| 购买/订阅数据 | `internal/plangate/model.go`, `internal/purchase/model.go`, `internal/subscription/model.go` | 已有 plan/subscription/purchase 基础 | 继续作为 contract 的业务来源 | 复用，不改业务本体 |

### 18.6 编辑器与工作区视图层

| 设计对象 | 当前代码 | 当前状态 | 新职责 | 动作 |
|---|---|---|---|---|
| 内容模型 | `internal/content/model.go` | 已有 layout/meta/access/pricing | 增加 `logical_path/bundle_kind/source_path/...` | 扩表与 API 升级 |
| 站点设置 | 现分散在 `Tenant.Settings`, `TenantThemeConfig`, navigation settings | 分散 | 收敛到 `config/_default/*` overlay 编辑 | 需要新的 service/view model |
| 主题/模板编辑 | 现有 template handler | 有基础 | 成为 workspace overlay 编辑器的一部分 | 复用界面/接口思路，改文件根 |
| Visual Editor | 参考 `docs/cloudcannon-hugo-implementation-roadmap.md` | 设计存在，代码未闭环 | 读写同一 workspace revision | 后续新增 |

### 18.7 三份原拟拆分规格如何被本节覆盖

原 `tenant-workspace-schema-migration-spec` 覆盖于：

- §6 工作区数据模型设计
- §18 设计到当前代码的逐模块映射
- §19 设计到数据库迁移的逐表变更清单

原 `workspace-overlay-builder-implementation-spec` 覆盖于：

- §8 Builder 变更设计
- §8.2.1 Builder 端到端执行流程
- §8.5 ~ §8.10 目录、runtime、lookup、manifest 规格
- §18.2 Builder 主流程层

原 `full-site-import-and-access-contract-spec` 覆盖于：

- §9 Import 与整站迁移变更设计
- §11 变现接管契约设计
- §12 保留平台接管路由
- §18.3 Import 与整站迁移层
- §18.5 Router 与访问控制层

## 19. 设计到数据库迁移的逐表变更清单

本节是数据库与迁移的唯一清单。  
目标不是立刻给出最终 SQL，而是把所有必须发生的表级变更、回填关系、双写阶段和切换顺序固定下来。

### 19.1 新增表清单

#### 19.1.1 `tenant_site_workspaces`

用途：

- 租户站点工作区主记录
- 替代“只有 theme_name”的全局站点视角

建议字段：

- `id` bigint unsigned pk
- `tenant_id` bigint unsigned not null unique
- `mode` varchar(32) not null
- `source_type` varchar(32) not null
- `active_revision_id` bigint unsigned null
- `base_theme_id` bigint unsigned null
- `base_theme_name` varchar(128) null
- `import_artifact_id` bigint unsigned null
- `repo_url` varchar(512) null
- `repo_branch` varchar(128) null
- `workspace_status` varchar(32) not null default `active`
- `capabilities_json` json null
- `settings_json` json null
- `created_at`
- `updated_at`

索引与约束：

- `uk_workspace_tenant (tenant_id)`
- `idx_workspace_mode (mode)`
- `fk_workspace_tenant -> tenants.id`
- `fk_workspace_artifact -> import_artifacts.id`

回填规则：

- 每个现有 `tenant` 自动生成一条 workspace
- `mode` 初始根据 `tenant_theme_config.theme_mode` 推导
- `base_theme_name` 初始取 `tenant_theme_config.theme_name`

#### 19.1.2 `tenant_workspace_revisions`

用途：

- 工作区 revision 历史
- 支撑预览、回滚、构建与导入

建议字段：

- `id` bigint unsigned pk
- `workspace_id` bigint unsigned not null
- `tenant_id` bigint unsigned not null
- `revision_no` bigint unsigned not null
- `parent_revision_id` bigint unsigned null
- `source` varchar(32) not null
- `storage_path` varchar(1024) not null
- `workspace_hash` varchar(128) null
- `summary_json` json null
- `manifest_json` json null
- `status` varchar(32) not null default `draft`
- `created_by` bigint unsigned null
- `created_at`

索引与约束：

- `uk_workspace_revision_no (workspace_id, revision_no)`
- `idx_revision_tenant_status (tenant_id, status)`
- `fk_revision_workspace -> tenant_site_workspaces.id`

回填规则：

- 每个新建 workspace 自动生成 `revision_no = 1` 的 bootstrap revision
- `storage_path` 指向 tenantfs 新目录下的 revision 根

#### 19.1.3 `tenant_workspace_layers`

用途：

- 显式表示 base/import/overlay/runtime 的组合关系

建议字段：

- `id` bigint unsigned pk
- `revision_id` bigint unsigned not null
- `tenant_id` bigint unsigned not null
- `layer_type` varchar(32) not null
- `source_ref` varchar(512) null
- `mount_target` varchar(255) not null default `/`
- `priority` int not null
- `read_only` tinyint(1) not null default 0
- `checksum` varchar(128) null
- `meta_json` json null
- `created_at`

索引与约束：

- `idx_layer_revision_priority (revision_id, priority)`
- `idx_layer_tenant_type (tenant_id, layer_type)`
- `fk_layer_revision -> tenant_workspace_revisions.id`

回填规则：

- bootstrap revision 至少写两层：
  - `base_theme`
  - `tenant_overlay`
- P1 builder 启用后再自动写入 `cms_runtime`

### 19.2 现有表扩展清单

#### 19.2.1 `contents`

新增字段：

- `source_path` varchar(1024) null
- `logical_path` varchar(1024) null
- `bundle_kind` varchar(32) null
- `section_path` varchar(512) null
- `source_front_matter` json null
- `source_format` varchar(32) null
- `workspace_revision_id` bigint unsigned null

索引建议：

- `idx_contents_tenant_logical (tenant_id, logical_path(255))`
- `idx_contents_revision (workspace_revision_id)`
- `idx_contents_bundle_kind (bundle_kind)`

回填规则：

- 旧内容初始用当前 `slug/type/categories` 推导 `logical_path` 与 `section_path`
- 无法准确推导 `bundle_kind` 时默认 `leaf` 或 `regular`，并在 summary 中标记“legacy inferred”

#### 19.2.2 `import_jobs`

新增字段：

- `import_mode` varchar(32) null
- `target_mode` varchar(32) null
- `workspace_revision_id` bigint unsigned null
- `preflight_report_json` json null

索引建议：

- `idx_import_jobs_mode (tenant_id, import_mode, status)`
- `idx_import_jobs_revision (workspace_revision_id)`

#### 19.2.3 `import_artifacts`

新增字段：

- `artifact_role` varchar(32) null

用途：

- 区分 `content_bundle` / `theme_package` / `site_archive`

#### 19.2.4 `build_jobs`

新增字段：

- `workspace_revision_id` bigint unsigned null
- `build_input_mode` varchar(32) null
- `manifest_version` int null
- `workspace_hash` varchar(128) null
- `render_summary_json` json null

索引建议：

- `idx_build_jobs_revision (workspace_revision_id)`
- `idx_build_jobs_input_mode (tenant_id, build_input_mode, status)`

#### 19.2.5 `tenant_theme_config`

处理原则：

- 不立刻删除
- 在迁移阶段作为兼容源继续存在

新增或调整：

- 可选增加 `workspace_mode_shadow` 仅作过渡观察；不是长期真相字段

长期方向：

- 其“激活主题选择”语义下沉到 `tenant_site_workspaces + tenant_workspace_layers`

#### 19.2.6 `tenant_git_config`

处理原则：

- 暂保留
- 与 `tenant_site_workspaces.repo_url/repo_branch` 并存过渡

长期方向：

- 作为 git 凭据与 webhook 细节表保留
- 站点来源语义迁到 workspace 主记录

### 19.3 逐表迁移顺序

#### Phase A: 只加不切

1. 新增：
   - `tenant_site_workspaces`
   - `tenant_workspace_revisions`
   - `tenant_workspace_layers`
2. 扩展：
   - `contents`
   - `import_jobs`
   - `import_artifacts`
   - `build_jobs`
3. 现网所有读路径保持不变

#### Phase B: 回填 bootstrap workspace

对每个现有 tenant：

1. 创建 `tenant_site_workspaces`
2. 创建 bootstrap `tenant_workspace_revisions`
3. 创建 bootstrap `tenant_workspace_layers`
   - `base_theme`
   - `tenant_overlay`
4. 更新 workspace 的 `active_revision_id`

#### Phase C: 双写阶段

进入双写后：

- 旧内容保存：
  - 继续写 `contents`
  - 同时生成/更新 overlay 文件
- 主题切换：
  - 继续写 `tenant_theme_config`
  - 同时更新 workspace base layer
- build：
  - 继续支持 legacy payload
  - 同时写 `workspace_revision_id/build_input_mode`

#### Phase D: 新读路径切换

切换顺序建议：

1. builder 先改读 `tenant_site_workspaces.active_revision_id`
2. import 再改为优先生成 workspace revision
3. router 最后改读 `manifest v2`

原因：

- builder 是中枢，先切它最有价值
- import 生成的 revision 必须有 builder 可消费
- router 最后切换，避免运行时路径先漂

### 19.4 迁移期间的禁止事项

为防止设计偏离，迁移阶段明确禁止：

1. 禁止删除 `tenant_theme_config`、`tenant_git_config` 旧表后再上新 builder
2. 禁止 builder 在没有 `workspace_revision_id` 的情况下只写新 manifest、不写旧兼容状态
3. 禁止 import 在未生成 bootstrap revision 时直接把 `full_site` 当 `content_only` 落库
4. 禁止 router 在 `access-rules.json` 未稳定前自行发明 v2 权限推导逻辑

### 19.4.1 工作区内容唯一来源不变量

这一组不变量用于钉死 `import / editor / builder` 在内容层的唯一真相源，避免再次退回 `DB content + 临时导出树` 的双模型：

1. Hugo 在任何模式下只读取工作区文件树，不直接读取 `contents` 表。
2. 对 Hugo 来说，唯一内容来源永远是 `materialized/content/**`。
3. `materialized/content/**` 只能由 `source/base/content/** + source/overlay/content/**` 合并得到。
4. `source/runtime` 可以注入运行时数据、模板、shortcode、i18n、保留路由，但不得成为业务内容的第二来源。
5. `contents` 是内容索引、编辑状态、权限/价格元数据和查询投影，不是 Hugo 构建时的平行内容真相源。
6. 所有 DB 主控内容在 build 前都必须先物化为 Hugo 兼容的 markdown/front matter/目录结构，再交给 Hugo。
7. `content_only` 模式下：
   - DB 是编辑主控源
   - 但 build 前必须导出到 `source/overlay/content/**`
   - Hugo 仍然只读取文件树
8. `hybrid` 模式下：
   - `source/base` 负责主题/配置骨架
   - 内容主权由平台接管
   - `source/base/content/**` 不作为最终内容主源
   - Hugo 读取的是 `source/overlay/content/**` 物化结果
9. `full_site` 模式下：
   - `source/base/content/**` 是导入站点的原始基线
   - 平台后续修改必须写到 `source/overlay/content/**`
   - overlay 同路径覆盖 base
   - Hugo 读取的仍是合并后的单一 `materialized/content/**`
10. `workspace_overlay` 模式下，builder 预取 `contents` 时必须按当前 revision 链取内容，并按 `logical_path/source_path/slug` 做覆盖去重，不允许再把全租户 published 内容作为第二棵平行内容树导出。

### 19.5 与三份原拟拆分规格的关系

原 `tenant-workspace-schema-migration-spec` 现在由本节完整承接，包含：

- 新表设计
- 现有表扩展
- 回填策略
- 双写阶段
- 切换顺序
- 禁止事项

原 `workspace-overlay-builder-implementation-spec` 在数据库层需要的所有字段，已在：

- `tenant_site_workspaces`
- `tenant_workspace_revisions`
- `tenant_workspace_layers`
- `build_jobs`
- `contents`

中统一定义。

原 `full-site-import-and-access-contract-spec` 在数据库层需要的所有字段，已在：

- `import_jobs`
- `import_artifacts`
- `contents`
- `build_jobs`

中统一定义。

## 20. 实施任务总表（主规格唯一跟踪表）

说明：

- `[x]` 已完成：代码已经落地并通过当前编译/测试验证
- `[~]` 部分完成：已有骨架或兼容桥，但闭环未完成
- `[ ]` 未完成：主规格定义存在，但代码尚未落地

### 20.1 P0 模型与目录落地

| 状态 | 任务 | 文件 / 接口 |
|---|---|---|
| `[x]` | 新增 `tenant_site_workspaces` | `migrations/028_workspace_foundation.sql`, `migrations/init.sql`, `internal/workspace/model.go#SiteWorkspace` |
| `[x]` | 新增 `tenant_workspace_revisions` | `migrations/028_workspace_foundation.sql`, `migrations/init.sql`, `internal/workspace/model.go#WorkspaceRevision` |
| `[x]` | 新增 `tenant_workspace_layers` | `migrations/028_workspace_foundation.sql`, `migrations/init.sql`, `internal/workspace/model.go#WorkspaceLayer` |
| `[x]` | 扩展 `contents.workspace_revision_id/source_*` | `migrations/028_workspace_foundation.sql`, `internal/content/model.go` |
| `[x]` | 扩展 `import_jobs/import_artifacts/build_jobs` 工作区字段 | `migrations/028_workspace_foundation.sql`, `internal/importer/model.go`, `internal/build/model.go` |
| `[x]` | tenant 文件系统支持 `workspaces/revisions/*`、`materialized`、`manifest`、`protected/blur/full` | `pkg/tenantfs/tenantfs.go`, `Manager.EnsureWorkspaceRevisionDirs`, `Manager.WorkspaceMaterializedDir`, `Manager.WorkspaceManifestDir` |
| `[x]` | bootstrap workspace/revision/layer 服务 | `internal/workspace/service.go`, `Service.EnsureBootstrapWorkspace`, `Service.BootstrapTenantTx` |
| `[x]` | 新 tenant 创建时自动 bootstrap workspace | `internal/tenant/service.go`, `Service.SetWorkspaceBootstrapper`, `Service.CreateForCreator` |
| `[x]` | legacy tenant 在 build publish 前自动补 bootstrap workspace | `internal/build/publisher.go`, `BuildPublisher.SetWorkspaceService`, `BuildPublisher.PublishBuild` |
| `[x]` | bootstrap revision 生命周期状态流转 | 已补入 `CreateDraftRevision`、`CreateDraftRevisionForTenant`、`MarkRevisionBuilding`、`MarkRevisionMaterialized`、`MarkRevisionBuilt`、`MarkRevisionVerified`、`MarkRevisionPreviewed`、`MarkRevisionFailed`、`PublishRevision`、`RollbackToRevision`；`CreateDraftRevisionForTenant` 现在会优先复用与当前 `active_revision` 对应的最新 `draft/building/materialized/built/verified/previewed` editor revision，而不是每次 preview 都新建 revision；builder 已通过 phase hook 回写 `materialized -> built -> verified -> published`，并在 `preview` reason 下跳过 live output swap、改回写 `previewed` 而非 `published`，同时把 preview build 输出持久化到 `workspaces/revisions/<id>/preview/`；`/admin/contents/:id/preview` 与 `/creator/contents/:id/preview` 现在都会创建或复用 tenant draft revision、落真实 revision storage path/layers 并触发 `workspace_overlay` preview build，同时返回 `preview_status_url` 与独立 preview 站点 `preview_url`；`/creator/workspace/revisions/current` 与 `/admin/workspace/revisions/current` 已可查询当前 shared draft/previewed revision 及其 latest build snapshot，并直接返回 `preview_url`，`/creator/workspace/revisions/:id` 与 `/admin/workspace/revisions/:id` 可查询指定 revision 的最新 build 状态；`/creator/workspace/revisions/:id/preview/*path` 与 `/admin/workspace/revisions/:id/preview/*path` 保留为 API 侧受控文件访问，新增 `/_preview/revisions/:id/*path` 作为独立 preview 站点路由，支持 Authorization 或 `access_token/token` query 访问持久化 preview 输出；`/creator/workspace/revisions/:id/rollback` 与 `/admin/workspace/revisions/:id/rollback` 也已接入 rollback 入口与 rebuild；`admin/creator` 内容更新与 markdown 保存链现在也会统一调用 `CreateDraftRevisionForTenant` 并把 `contents.workspace_revision_id` 绑定到共享 draft revision，避免编辑保存继续游离在 revision 生命周期之外；`import` 执行链现在也会先创建或复用 `RevisionSourceImport` draft revision，把 `import_jobs.workspace_revision_id` 与导入内容的 `contents.workspace_revision_id` 一起绑定到该 revision，并以 `workspace_overlay` 模式触发导入后的全量构建；publish 时会激活 `active_revision_id`、归档旧 published revision、回写 `summary_json/manifest_json/workspace_hash`：`internal/workspace/lifecycle.go`, `internal/workspace/revisions.go`, `internal/workspace/handler.go`, `internal/content/handler.go`, `internal/creator/handler.go`, `internal/block/handler.go`, `internal/importer/service.go`, `internal/build/executor.go`, `internal/workspace/lifecycle_test.go`, `internal/workspace/handler_test.go`, `pkg/tenantfs/tenantfs.go` |
| `[~]` | 现网 migration 执行与回填脚本 | 已提供可执行回填命令 `tools/workspace-backfill` 与 `workspace.Service.BackfillTenantWorkspaces`，支持批量/单租户/dry-run 与残缺 workspace 修复；待现网实际执行：`tools/workspace-backfill/main.go`, `internal/workspace/backfill.go`, `internal/workspace/backfill_test.go` |

### 20.2 P1 Overlay Builder

| 状态 | 任务 | 文件 / 接口 |
|---|---|---|
| `[x]` | `build_jobs -> MQ -> executor -> framework` 贯通 `workspace_revision_id/build_input_mode` | `pkg/mq/messages.go`, `internal/build/publisher.go`, `internal/build/executor.go`, `FrameworkBuildRequest` |
| `[x]` | 引入 `BuildWorkspacePlan` | `internal/build/workspace_plan.go`, `BuildFramework.resolveWorkspacePlan` |
| `[x]` | Hugo workspace 支持 revision-aware `materialized/` 路径 | `internal/build/framework.go`, `internal/build/workspace_plan.go` |
| `[x]` | 构建后写第一版 `manifest.v2.json/routes.json/access-rules.json/build-summary.json` | `internal/build/access_artifacts.go`, `BuildFramework.writeAccessArtifacts` |
| `[x]` | `materialized/data/cms/*` runtime 数据注入骨架 | `internal/build/runtime_overlay.go`, `BuildFramework.writeRuntimeOverlayData` |
| `[x]` | builder 主链已去掉项目根 `InjectFallback`，收敛成 `ExportToHugo -> RuntimeOverlay/Materialize -> Hugo -> VariantSynthesis`；`workspace_overlay` 主链不再经过通用 `PostProcess` DOM 强插，`PostProcess` 已退回 `db_export_legacy` 兼容壳 | `internal/build/framework.go`, `internal/build/runtime_overlay.go`, `internal/build/source_layers.go`, `internal/build/plugin.go`, `internal/build/framework_postprocess_gate_test.go` |
| `[x]` | `materialized/` 物化器已收口到 `source/base/* -> source/overlay/* -> source/runtime/*` 的唯一构建前来源链 | `source/base` 已不再只承载 `themes/active`，现在也能参与 `content/config/data/layouts/assets/i18n/static/archetypes` 的完整 base layer 物化，overlay 同路径覆盖 base，runtime 再覆盖 overlay；tenant static 已改写入 `source/overlay/static`，`i18n merge` / `lang fallback stubs` / `data/cms/runtime.json` 已改写入 `source/runtime/{i18n,content,data}`，`cms-runtime` 的 `module import` 也已先写回 `source/overlay/config/_default/module.yaml` 再统一进入 `materialized/`；`source/base`、`source/overlay`、`source/runtime` 的根级工件现在也都会按同样顺序物化进入 `materialized/`，不再只复制 base root files；`source/base` 的 active theme 同步会先清旧目录，`source/runtime` 的生成目录也会在每次 build 前显式重置，并且旧的 `materialized -> source` 反向同步辅助函数已移除；同时在 `workspace_overlay` 模式下已经增加 source-plan 校验和 runtime overlay 防退回约束，禁止再偷偷直接写 `materialized`，只有 `db_export_legacy` 兼容路径保留旧兜底 | `internal/build/framework.go`, `internal/build/source_layers.go`, `internal/build/content_exporter.go`, `internal/build/runtime_overlay.go`, `internal/build/workspace_plan.go`, `internal/build/source_layers_test.go`, `internal/build/runtime_overlay_test.go` |
| `[x]` | `config/_default/*` 合成器 | `internal/build/content_exporter.go`, `writeHugoConfig`, `buildSynthesizedHugoConfig`, `writeConfigDefaults` |
| `[x]` | `themes/cms-runtime` 最小文件清单落盘 | 已落盘 `themes/cms-runtime/layouts/index.html`、`_default/baseof|single|list|taxonomy|term|404|cms-*.html`、`layouts/partials/cms/*`、`layouts/shortcodes/cms_gate|cms_subscribe_cta|cms_purchase_cta.html`、`data/cms/default-copies.yaml`、`i18n/zh.yaml|en.yaml`、`static/_cms/css/*`、`static/_cms/js/*`，并补入 fallback partial/static/i18n 资产 | `internal/build/runtime_overlay.go`, `internal/build/runtime_overlay_test.go` |
| `[x]` | fallback 从“项目根注入”完全改为“低优先级 runtime theme” | 构建主链已不再调用 `InjectFallbackBundle`；fallback partial/static/i18n 仅写入 `themes/cms-runtime`，不再写项目根通用 fallback | `internal/build/framework.go`, `internal/build/runtime_overlay.go`, `internal/build/runtime_overlay_test.go` |
| `[x]` | route metadata 扫描与 template hit 记录已补到当前 builder 架构的完成口径 | 已写出 `route-metadata.json` 与 `template-hits.json`；前者不再从 `manifest.v2` 反推，而是直接消费最终 `routesDocument + accessRulesDocument`，补入 `template_hit_path`、`template_candidates`、`resolved_layout`，并把 Hugo `--templateMetrics` 的模板执行计数映射回 route 级 `template_render_count/template_cached_count/template_cache_potential`；同时 `route-metadata.json` 现在会显式记录 `logical_path/source_path/source_layer/contract_source`、`template_resolution_mode`、`template_metric_matched/template_metric_key`、`template_confidence`，能解释一条 route 的内容来自 `base/overlay/runtime/generated` 哪一层、contract 从哪来、模板命中是精确匹配还是候选匹配；后者记录完整的 Hugo 模板执行摘要；`build-summary.json` 已回填 `template_origin` 分布、`fallback_hits`、`materialized_hash`。当前剩余不是 builder 缺项，而是 Hugo CLI 本身没有逐路由原生命中回报，系统因此采用“materialized lookup + template metrics”的解释模型 | `internal/build/access_artifacts.go`, `internal/build/route_metadata.go`, `internal/build/hugo_plugin.go`, `internal/build/access_artifacts_test.go`, `internal/build/hugo_plugin_test.go` |
| `[x]` | `variant synthesis` 改为 `contract -> scan -> plan -> synthesize` 主链 | runtime overlay、variant plan 与 final access artifacts 现在都已复用同一套 `routesDocument + accessRulesDocument`；`writeRuntimeOverlayData()` 会先把 `data/cms/routes.json` 与 `access-rules.json` 落到 runtime overlay，随后 framework 会从 `materialized/data/cms` 的落盘 contract 回读，`buildVariantPlan()` 再直接消费它并结合 HTML marker 构建显式 variant plan，`writeAccessArtifacts()` 也已改为消费同一套 contract 文档来产出 legacy `manifest.json`、`manifest.v2`、`route-metadata.json`、`template-hits.json` 与 `build-summary.json`；首页 `home/system route` 与 `reserved route` 现在也都会生成显式 `public` access rule，整体 contract 已是一条 route 对应一条主 rule；content route contract 已改成优先扫描 `source/base/content/**/*.md + source/overlay/content/**/*.md`，overlay 同路径覆盖 base，并在 `workspace_overlay` 模式下禁止再偷偷回落到内存 `contents` 记录，只有 `db_export_legacy` 兼容路径才保留旧回退；导出到 content 文件里的 paid/access 元数据也已能保留 `paid_once/tier` 细节供扫描回收；`writeAccessArtifacts()` 不再依赖运行时 `paidPages` 集合，而是按最终输出目录里的 `public/blur/full` 实际产物反推 route 保护状态，最后统一落 `public/ protected/**` | `internal/build/framework.go`, `internal/build/runtime_overlay.go`, `internal/build/access_artifacts.go`, `internal/build/content_contract_scan.go`, `internal/build/content_contract_scan_test.go`, `internal/build/variant_synthesis_test.go`, `internal/build/runtime_overlay_test.go`, `internal/build/access_artifacts_test.go` |

### 20.3 P2 Full-Site Import

| 状态 | 任务 | 文件 / 接口 |
|---|---|---|
| `[x]` | `import_jobs` 增加 `import_mode/target_mode/workspace_revision_id/preflight_report_json` | `internal/importer/model.go`, migrations |
| `[x]` | `import_artifacts.artifact_role` | `internal/importer/model.go`, migrations |
| `[x]` | importer 测试表结构已同步新字段 | `internal/importer/service_test.go` 现在已统一使用 `mustCreateImporterExecutionSchema()` 建立包含 `import_mode/target_mode/workspace_revision_id/preflight_report_json`、workspace、build job、layer 等新字段的执行级测试表结构，并驱动 `content_only/hybrid/full_site/blocked/retry-build` 回归。 |
| `[x]` | `content_only/full_site/hybrid` 三种导入模式 | `CreateJobRequest/ExecuteRequest` 与 `import_jobs.import_mode/target_mode` 已成为 importer 的一等字段；`content_only` 已由 `TestServiceExecute_MultiLanguageMap` 覆盖原 DB 内容导入链，`hybrid` 已由 `TestServiceExecute_HybridPersistsWorkspaceBaseAndBuildJob` 覆盖“保留站点骨架但不保留 `content/`”的执行链，`full_site` 已由 `TestServiceExecute_FullSiteComplexWorkspacePreservesBaseAndQueuesBuild` 覆盖完整工作区保留与构建编排。 |
| `[x]` | full-site preflight 报告 | preflight 现在会输出结构化工作区能力报告，包含 `workspace_roots/missing_workspace_roots/workspace_files_total/requires_hugo_modules/has_vendored_hugo_modules/requires_hugo_module_download/requires_module_mounts/requires_custom_outputs/requires_npm/requires_postcss/requires_tailwind/has_vendored_node_modules/requires_frontend_install/frontend_lockfiles/frontend_package_manager/go_proxy_configured/npm_registry_configured/builder_can_resolve_hugo_modules/builder_can_resolve_frontend_deps/build_ready_in_current_builder/hard_build_blockers/unsupported_workspace_features/recommended_import_mode/managed_editable/site_locked_workspace`，并回写到 `import_jobs.preflight_report_json`；对于检测到 `module mounts/custom outputs` 的站点，推荐模式会提升到 `full_site`；`module mounts/custom outputs` 现在保留为能力标记，不再被误报成硬性 `unsupported_workspace_features`；`_vendor/node_modules` vendored 依赖也不会再被误报成必须外部拉取；当 `hard_build_blockers` 非空时，execute 会显式进入 `build_blocked`，后续可通过 `POST /creator/imports/:id/retry-build` 复用原 revision/base 直接重试构建；`managed_editable / compatible_workspace / site_locked_workspace` 也已落成实际运行约束：`internal/importer/service.go`, `internal/importer/parser.go`, `internal/importer/service_test.go`, `internal/importer/handler.go`, `internal/workspace/capabilities.go`, `internal/content/handler.go`, `internal/creator/handler.go`, `internal/block/handler.go` |
| `[x]` | 导入结果写入 `workspace revision + source/base` | `hybrid/full_site` execute 已会把保留工作区文件落到 `workspaces/revisions/<id>/source/base`，并按模式切换是否保留 `content/`；导入到 `contents` 的结构化内容会保留 `source_path/logical_path/bundle_kind/section_path/source_front_matter/source_format`，builder 导出 overlay 时优先尊重这些 Hugo 路径语义；`workspace_overlay` MQ 预取内容已改成按当前 revision 链取内容并按 `logical_path/source_path/slug` 覆盖去重；`import_execute` 首轮 full-site 构建里，如果 `source/base/content` 已有同一 `logical_path` 的基线文件，exporter 会跳过对应 overlay 内容导出，避免导入当次复制出第二棵 overlay 树；如果 `source/base/config`、根级 `config.*` 或 `source/base/content/_index.md` 已存在，首轮导入构建也会跳过 overlay 合成 config 和 synthetic home，优先保留导入站点基线；对 `imported_site/full_site_zip` 工作区，framework 会优先沿用导入站点自己的 Hugo config/theme 解析语义，不再默认把 tenant 当前主题注入成 `active` 去覆盖导入站点；runtime 保留路由布局也已写到项目根 `layouts/_default/cms-*.html`；当站点既依赖外部模块/前端依赖、又没有 vendored 依赖且当前 builder 未配置可解析 mirror/registry 时，execute 会显式完成导入但不 queue build：`summary_json.build.stage=build_blocked`、workspace 状态落为 `locked`，后续 `retry-build` 可直接基于原 revision 重新写入能力报告、把 workspace 拉回 `migrating` 并 queue 真正的 `workspace_overlay` 全量构建；复杂 full-site 夹具 `TestServiceExecute_FullSiteComplexWorkspacePreservesBaseAndQueuesBuild` 已验证 `root config.* + config/_default/* + layouts/assets/data/i18n/archetypes + vendored _vendor/node_modules + 多语言 content bundle` 会完整落入 `source/base`、保留内容结构元数据并排队构建。 |
| `[x]` | 保留 `config/layouts/assets/data/i18n/static` | parser 已会保留并落盘 `config/`、根级 `config.*`、`layouts/`、`assets/`、`data/`、`i18n/`、`static/`、`archetypes/`、`themes/`、`content/`、`go.mod/package.json/postcss/tailwind`、vendored `node_modules/**`、vendored Hugo modules `_vendor/**` 等工作区文件，同时继续保留原有 `StaticFiles` 兼容路径；`materializeWorkspaceFromSources()` 也会把 `source/base` 的根级工件以及 `node_modules/_vendor` 目录一并复制到 `materialized/`，让 `config.toml/go.mod/package.json/postcss/tailwind`、vendored 前端依赖与 vendored Hugo modules 真正参与构建；builder 也已为 imported workspace 准备本地 `HUGO_CACHEDIR/.hugo-mod/.frontend-cache/npm`、`node_modules/.bin` 路径和 PostCSS/Tailwind 运行时诊断，并在 `node_modules` 缺失时按锁文件策略尝试安装前端依赖。 |
| `[x]` | 导入后 bootstrap revision / active revision 切换 | import execute 已会创建或复用 `RevisionSourceImport` draft revision，绑定 `import_jobs.workspace_revision_id` 与导入内容的 `contents.workspace_revision_id`，并以 `workspace_overlay` 模式触发全量构建；导入 summary 现在会显式回写 `build_job_id/build_input_mode/workspace_revision_id` 与 `build_queued` 状态，workspace 也会先进入 `migrating`；build executor 在 `import_execute` 成功/失败时会把 `import_jobs.summary_json` 回写成 `published/build_failed`，同步 `active_revision_id`、`workspace_hash`，并把 workspace 状态收敛为 `active/broken`；`Rollback()` 现在也已优先回滚到本次导入 revision 的 `parent_revision_id`，通过 `RollbackToRevision()` 重新激活父 revision，再用 `workspace_revision_id + workspace_overlay + full_rebuild` 排队 `import_rollback` 构建，`TestServiceRollback_FullSiteReactivatesParentRevisionAndQueuesWorkspaceBuild` 已覆盖这条闭环：`internal/importer/service.go`, `internal/importer/service_test.go`, `internal/build/executor.go`, `internal/build/executor_artifacts_test.go`, `internal/workspace/service.go` |

### 20.4 P3 编辑器与预览闭环

| 状态 | 任务 | 文件 / 接口 |
|---|---|---|
| `[x]` | workspace revision 预览模型 | shared draft revision、`preview_status_url`、`preview_url`、`/creator|admin/workspace/revisions/current`、`/creator|admin/workspace/revisions/:id`、`/creator|admin/workspace/revisions/:id/preview/*path`、独立 `/_preview/revisions/:id/*path` 站点路由以及 preview build 输出持久化都已落地：`internal/workspace/revisions.go`, `internal/workspace/handler.go`, `internal/build/executor.go`, `internal/content/handler.go`, `internal/creator/handler.go`, `internal/workspace/handler_test.go`, `internal/workspace/lifecycle_test.go` |
| `[x]` | overlay 内容编辑回写 `source/overlay/content` | admin/creator 内容更新与 markdown 保存现在不再只绑定 `workspace_revision_id`，还会在 editor draft revision 下把当前内容写回 `workspaces/revisions/<id>/source/overlay/content/**`；回写会保留 Hugo front matter、categories/tags、layout/meta_json、访问策略与 paid block 标记，并由 `TestSyncOverlayContentWritesWorkspaceOverlayFile` 覆盖：`internal/workspace/overlay_content.go`, `internal/workspace/overlay_content_test.go`, `internal/content/handler.go`, `internal/creator/handler.go`, `internal/block/handler.go` |
| `[x]` | overlay 模板编辑回写 `source/overlay/layouts` | creator live 路由 `/creator/template-tree`、`/creator/templates/*path` 与 admin tenant 路由 `/admin/tenants/:id/template-tree`、`/admin/tenants/:id/templates/*path` 现在都不再直接读写 tenant 主题目录，而是统一接到 shared draft revision 的 `workspaces/revisions/<id>/source/overlay/layouts/**`；读取采用 `current draft overlay -> parent revision overlay -> parent revision base -> theme layouts` 的回退顺序，写入一律落 overlay，并由 `TestCreatorTemplateRoutesWriteWorkspaceOverlayLayouts` 与 `TestCreatorTemplateRoutesUseWorkspaceOverlayLayouts` 覆盖：`internal/tenant/handler.go`, `internal/tenant/handler_template_overlay_test.go`, `internal/template/handler.go`, `internal/template/handler_workspace_test.go`, `cmd/server/main.go` |
| `[x]` | 站点设置编辑回写 `source/overlay/config/_default/*` | `PUT /creator/site`、`/creator/site/design`、`/creator/site/navigation`、`/creator/site/menus`、`/creator/site/seo`、`/creator/site/localization` 现在都会先校验 `site_locked_workspace`，再统一创建或复用 shared draft revision，回写 `workspaces/revisions/<id>/source/overlay/config/_default/hugo.yaml|languages.yaml|menus.yaml|params.yaml`，并在存在自定义样式时同步写入 `workspaces/revisions/<id>/source/overlay/static/css/custom.css`；随后以 `workspace_overlay + workspace_revision_id` 触发 full rebuild，不再让站点设置停留在 DB：`internal/workspace/overlay_site_config.go`, `internal/workspace/overlay_site_config_test.go`, `internal/tenant/handler.go` |
| `[x]` | Visual Editor 能力识别/组件编辑 | 已按纠正后的边界完成为 `Markdown-first` 的可视化结构编辑层，而不是重造一个独立所见即所得编辑器：creator/admin 现在都可通过 `/workspace/visual-editor` 读取当前 revision 的 `capability_tier`、`target_mode`、`editable_surfaces`、`visual_components`、`preview_url` 与底层 `workspace_profile`，并可通过 `/creator|admin/contents/:id/visual-editor` 读取内容级组件 contract，再通过 `/creator|admin/contents/:id/visual-editor/components/:component` 保存 `hero/toc/access_gate/article_blocks` 到同一 shared draft revision；`article_blocks` 复用 markdown 保存链，front matter/access gate 复用内容更新链，保存后会统一回写 `source/overlay/content/**` 并在已发布内容上触发 `workspace_overlay` build。现有内容编辑页已经接入 `VisualEditorPanel` 与共享 `ContentPreviewCanvas`：页面 `title` 仍由页面字段维护，正文 heading 的可视化结构编辑范围明确限定为 `H2~H6`；`profile.blocks` 已覆盖 `heading / paragraph / paid_block / callout / embed / figure / video / youtube / bilibili / gallery / details / codeblock / button / divider / table`，并支持结构导航、定位、拖拽排序、字段编辑、快捷插入、正文工作区直接编辑、实时预览，以及围绕当前块前后插入正文、提示块、会员区块、表格、折叠块、按钮块、代码块和分隔块；块间插入条与当前块附近插入条都已收成折叠式交互。不支持的细节明确回退到 Markdown，因此这项按主规格的正确口径已完成：`internal/workspace/handler.go`, `internal/workspace/handler_test.go`, `internal/content/visual_editor.go`, `internal/content/visual_editor_test.go`, `internal/content/handler.go`, `internal/creator/handler.go`, `frontend/src/components/VisualEditorPanel.tsx`, `frontend/src/components/ContentPreviewCanvas.tsx`, `frontend/src/app/creator/contents/[id]/edit/page.tsx`, `frontend/src/app/admin/contents/[id]/edit/page.tsx`, `frontend/src/app/admin/contents/[id]/edit/MarkdownEditor.tsx`, `frontend/src/lib/api.ts`, `frontend/src/types/index.ts` |
| `[x]` | 预览与正式 build 共享同一 revision/materialized workspace | preview 已复用 shared draft revision，并把输出持久化到同一 revision 目录；导入、内容更新、admin/creator markdown 保存、模板编辑、站点设置更新、内容状态变更、删除、回滚以及 batch publish/unpublish/delete 现在都绑定同一 `workspace_revision_id`，统一以 `workspace_overlay` 触发正式 build；删除路径还会同步清理 `source/overlay/content/**` 中的旧文件，避免 revision 内容树残留：`internal/workspace/revisions.go`, `internal/workspace/overlay_content.go`, `internal/workspace/overlay_content_test.go`, `internal/build/executor.go`, `internal/content/handler.go`, `internal/creator/handler.go`, `internal/block/handler.go`, `internal/tenant/handler.go`, `cmd/server/main.go` |

### 20.5 P4 Monetization Contract v2

| 状态 | 任务 | 文件 / 接口 |
|---|---|---|
| `[x]` | builder 写第一版 `manifest v2` | `internal/build/access_artifacts.go` |
| `[x]` | builder 写第一版 `routes.json` | `internal/build/access_artifacts.go` |
| `[x]` | builder 写第一版 `access-rules.json` | `internal/build/access_artifacts.go` |
| `[x]` | builder 写第一版 `build-summary.json` | `internal/build/access_artifacts.go` |
| `[x]` | access contract 已补到 page/block 业务闭环所需字段 | builder 现在会基于 active visitor plans 产出完整 `required_plan_ids`，不仅 page rule 带 `mode/required_tier_level/supports_paid_once`，`mixed_blocks/paid_once/tier_required/subscription_required` 的 block rules 也会带显式 `required_plan_ids`；workspace content scan 与 legacy block markdown 解析两条路径都已统一生成这套 contract | `internal/build/access_analysis.go`, `internal/build/content_contract_scan.go`, `internal/build/access_artifacts.go`, `internal/build/runtime_overlay.go`, `internal/build/publisher.go`, `internal/build/executor.go`, `pkg/mq/messages.go`, `internal/render/ssg.go` |
| `[x]` | 保留路由进入 contract 文件并切换到运行时 `/_cms/*` | builder 现在会在 reserved route contract、`auth.json.reserved_routes`、runtime scaffold、final manifest/routes/access artifacts 中统一写出 `/_cms/login|register|logout|subscribe|recharge|purchase|account|account/subscriptions|account/purchases`；router 也已统一接管这些运行时路由，并把受保护页登录跳转改成 `/_cms/login?return_to=...`：`internal/build/access_artifacts.go`, `internal/build/runtime_overlay.go`, `internal/router/router.go`, `internal/router/auth_pages.go` |
| `[x]` | router 读取 `manifest v2` | `internal/router/manifest_cache.go`, `pkg/manifest/manifest.go`, `manifest.LoadFromDir` |
| `[x]` | access-check v2 改为消费 `access-rules.json` | router 现在只按 contract 携带 `tenant_id + route_path + rule_id`，不再继续把 `required_tier/has_paid_once/content_id` 这类 legacy 派生参数拼进 access-check 请求；server 先按 `access-rules.json` 解析 rule，再从 rule 派生 `content_id` 用于 one-time purchase 判断，随后统一按 `page_access + blocks + required_plan_ids` 做判定，`public/login_required/subscription_required/tier_required/paid_once/mixed_blocks` 都走同一套 contract 逻辑；active subscription、tier level、one-time purchase、active plan ids 都已汇入统一 snapshot，原先的 legacy purchase/subscription/tier fallback 分支已从主判定链移除 | `internal/router/access.go`, `internal/router/access_rules_cache.go`, `cmd/server/access_rules.go`, `cmd/server/main.go` |
| `[x]` | 注册/登录/订阅/充值/购买/账户的 Hugo runtime route 闭环 | `themes/cms-runtime` scaffold、reserved route contract、router 接管与 tenant-domain 内嵌页互链已经统一到 `/_cms/*`；`login/register/subscribe/recharge/purchase/account` 主流程都已进入同一 runtime route 体系：`/_cms/account` 已接入 `/api/v1/users/me`、`/api/v1/subscriptions/me/access`、`/api/v1/my-subscriptions`、`/api/v1/site/:slug/purchases`、`/api/v1/wallet/me` 汇总当前用户、访问状态、订阅数、购买数与灵余额，并对待支付订阅/购买直接给出状态页入口；`/_cms/account/subscriptions` 已支持取消订阅，并且待支付订阅会携带 `order_no/payment_channel/amount/currency` 摘要并直接链接到 `/_cms/subscribe?order_no=...` 状态页；`/_cms/subscribe` 现在会基于 `order_no` 轮询订单状态、展示 receipt-style 字段、在 `order.status=paid` 后继续查询 `/api/v1/my-subscriptions` 确认订阅是否真正生效，并在成功/失败/处理中三种终态下给出明确前台动作与回跳；`/_cms/recharge` 已接入 `/api/v1/wallet/config`、`/api/v1/wallet/me`、`POST /api/v1/wallet/recharge` 与 `GET /api/v1/wallet/recharge/:order_no`，支持按支付渠道创建充值订单、轮询充值状态、展示 receipt-style 字段并在充值成功后回跳账户或原支付场景；`/_cms/account/purchases` 已展示真实购买记录并链接到状态页；内容购买这边已经复用 creator payment gateway / `orders` / payment webhook 主链，`/_cms/purchase` 既支持 `content_id + return_to` 发起真实 `price/purchased/purchase` 调用，也支持 `purchase_id` 回看单笔购买状态，页面会展示 receipt-style 字段，并在 `paid/failed/cancelled/pending_payment` 各分支下给出确认中自动刷新、重试或回跳动作；当灵支付购买返回 `40200` 余额不足时，页面也会直接引导到 `/_cms/recharge` 继续完成充值后返回。账户资料编辑、安全设置等更泛化的会员中心能力不再阻塞这一条 runtime route 闭环任务 |
| `[x]` | gate page / gate block / CTA 组件真实模板 | 已生成并改为消费 `data/cms/auth.json` / `commerce.json` 的 gate/CTA partial 与 shortcode，运行时主题与项目根都具备对应模板资产：`internal/build/runtime_overlay.go`, `internal/build/runtime_overlay_test.go`, `layouts/partials/cms/*`, `shortcodes/cms_*` |

### 20.6 P5 Git 与高级站点同步

| 状态 | 任务 | 文件 / 接口 |
|---|---|---|
| `[~]` | 保留旧 `tenant_git_config` 与 build git checkout 兼容 | `internal/build/executor.go`, `internal/tenant/service.go` |
| `[ ]` | git repo 成为 workspace base source | `tenant_site_workspaces.repo_url/repo_branch` 仅有 schema，未形成主链 |
| `[ ]` | git synced repo -> workspace revision | 未落地 |
| `[ ]` | git pull / webhook -> revision 演进 | 未落地 |

### 20.7 当前闭环判断

| 闭环 | 当前状态 | 说明 |
|---|---|---|
| 多租户 Hugo 工作区主控 | `[~]` | 代码主链已经收口：workspace schema/bootstrap、builder materialized 主链、full-site import、overlay 编辑、config 合成、runtime theme、preview/shared revision 都已闭环；当前未清零的只剩 `P0-1` 现网 migration/backfill 实际执行，以及 `P5` Git 作为 workspace base source / revision 演进 |
| 多租户内容变现接管 | `[x]` | builder、router、access-check、gate 模板、`/_cms/login|register|subscribe|recharge|purchase|account*` runtime route 已统一切到同一套访问契约和接管链上；当前剩余工作已转移到 `P2/P3/P5` 的整站导入、可视化编辑与 Git 演进，不再阻塞变现接管闭环本身 |

### 20.8 下一阶段未完成任务（按当前实施顺序）

1. `[x]` 让 builder 在 Hugo 前写完整 `materialized/data/cms/*` 与 runtime config/component 目录
2. `[x]` 实现 `config/_default/*` 合成器
3. `[x]` 把 `source/base + source/overlay + source/runtime -> materialized` 物化器补齐
4. `[x]` 把 `themes/cms-runtime` 最小文件清单真正落到磁盘
5. `[x]` 让 router 切到读取 `manifest v2`
6. `[x]` 让 access-check 切到消费 `access-rules.json`
7. `[x]` 重构 importer 到 `full_site -> workspace revision`

### 20.9 历史依赖顺序与当前剩余项

以下顺序原本用于按“谁阻塞谁”推进实现。当前文档中的 `P1/P2/P3/P4` 主线已经按该顺序清零，因此这里改为同时标注历史依赖和当前真实状态，避免把已完成阶段误看成未完成。

#### 20.9.1 第一层：必须先清掉的底座

1. `[~]` `P0 / 现网 migration 执行与回填脚本`
   - 依赖前提：无
   - 阻塞后续：`full-site import`、`workspace revision` 切换、编辑器保存、git 同步
   - 不清掉它，后面所有依赖 revision 的功能都只能停留在测试/局部路径

2. `[x]` `P0 / bootstrap revision 生命周期状态流转`
   - 依赖前提：workspace schema 与 bootstrap service
   - 阻塞后续：import 后 revision 激活、preview revision、publish/rollback、git revision 演进
   - 这一项要先把 `draft/materialized/built/verified/published/archived` 主状态补全

#### 20.9.2 第二层：先把 Builder 主链收口

3. `[x]` `P1 / source/base + source/overlay + source/runtime -> materialized 物化器补齐`
   - 依赖前提：P0 revision 生命周期可用
   - 阻塞后续：full-site import、编辑器回写、preview 共享 revision、git base source
   - 这是整个 Hugo 工作区模型的主干

4. `[x]` `P1 / fallback 从“项目根注入”完全改为“低优先级 runtime theme”`
   - 依赖前提：materialized 物化器、`themes/cms-runtime` 文件清单
   - 阻塞后续：真正让 Hugo 自己按 lookup order 工作
   - 不清掉它，builder 仍然保留“构建前猜一轮、构建后补一轮”的旧残影

5. `[x]` `P1 / 真实 route metadata 扫描与 template hit 记录`
   - 依赖前提：Hugo 已在完整 materialized workspace 上运行
   - 阻塞后续：variant synthesis、diagnostics、theme/import/editor 的可解释性
   - 这一步负责把 “Hugo 实际命中了谁” 记录下来

6. `[x]` `P1 / variant synthesis 改为 HTML 扫描 + route contract 驱动`
   - 依赖前提：route metadata/template hit 已可产出
   - 阻塞后续：稳定生成 `public/ protected/blur/ protected/full/ manifest v2`
   - 这是 builder 主链从旧 paid postprocess 迁出的最后一步

#### 20.9.3 第三层：在 Builder 稳定后清 Access Contract

7. `[x]` `P4 / access contract 补全到完整 block/page 业务闭环`
   - 依赖前提：variant synthesis 与 route metadata 稳定
   - 当前状态：已经有第一版 block rule，但未完全闭环
   - 阻塞后续：router/access-check 的最终切换、购买/订阅/混合内容的稳定判定

8. `[x]` `P4 / access-check v2 完整消费 access-rules.json`
   - 依赖前提：完整 access contract
   - 阻塞后续：付费内容闭环能否真正按 contract 工作
   - 当前已进入 page/block 一部分判定，但还没完全替代 legacy 推导逻辑

9. `[x]` `P4 / 注册、登录、订阅、购买、账户 runtime route 闭环`
   - 依赖前提：runtime theme、access contract、access-check v2
   - 阻塞后续：真正的多租户内容变现接管闭环
   - 这一步要把 `/_cms/*` 页面的模板、动作、路由契约统一收口

#### 20.9.4 第四层：再做 Full-Site Import

10. `[x]` `P2 / content_only、full_site、hybrid 三种导入模式`
    - 依赖前提：materialized 物化器、revision 生命周期
    - 阻塞后续：整站迁移与主题骨架导入

11. `[x]` `P2 / full-site preflight 报告`
    - 依赖前提：导入模式定义完成
    - 阻塞后续：站点兼容性判断、迁移风险提示

12. `[x]` `P2 / 保留 config/layouts/assets/data/i18n/static`
    - 依赖前提：preflight 与 parser 扩展
    - 阻塞后续：真正导入 Hugo 站点骨架

13. `[x]` `P2 / 导入结果写入 workspace revision + source/base`
    - 依赖前提：上面三项完成
    - 阻塞后续：整站导入后能否走统一 builder 主链

14. `[x]` `P2 / 导入后 bootstrap revision / active revision 切换`
    - 依赖前提：revision 生命周期、import 结果已落 source/base
    - 阻塞后续：导入完成即预览、导入完成即发布的闭环

#### 20.9.5 第五层：再做编辑器与预览闭环

15. `[x]` `P3 / workspace revision 预览模型`
    - 依赖前提：revision 生命周期、builder 主链、import 主链
    - 阻塞后续：预览与正式站点同构

16. `[x]` `P3 / overlay 内容编辑回写 source/overlay/content`
    - 依赖前提：preview revision 模型、materialized 物化器
    - 阻塞后续：内容可视化编辑

17. `[x]` `P3 / overlay 模板编辑回写 source/overlay/layouts`
    - 依赖前提：preview revision 模型、materialized 物化器
    - 阻塞后续：主题/模板在线编辑

18. `[x]` `P3 / 站点设置编辑回写 source/overlay/config/_default/*`
    - creator 站点设置六条更新链已统一改成 `draft revision -> overlay config/static writeback -> workspace_overlay full rebuild`
    - 依赖前提：preview revision 模型、config synthesis
    - 阻塞后续：站点设置可视化管理

19. `[x]` `P3 / 预览与正式 build 共享同一 revision/materialized workspace`
    - preview、导入、内容更新、admin/creator markdown 保存、模板编辑、站点设置更新、状态变更、删除、回滚和 batch 路径都已绑定 shared draft revision 并走 `workspace_overlay`
    - 依赖前提：上面三个 overlay 写回路径都成立
    - 阻塞后续：所见即所得闭环

20. `[x]` `P3 / Visual Editor 能力识别 / 组件编辑`
    - `/creator|admin/workspace/visual-editor` 已提供能力分层、可编辑面与可识别组件清单；`/creator|admin/contents/:id/visual-editor` 已提供内容级组件 contract，`/creator|admin/contents/:id/visual-editor/components/:component` 已提供 `hero/toc/access_gate/article_blocks` 的组件保存入口；`VisualEditorContentProfile` 已能从 markdown 中稳定产出 `heading / paragraph / paid_block / callout / embed / figure / video / youtube / bilibili / gallery / details / codeblock / button / divider / table` 结构块；creator/admin 内容编辑页已接入 `VisualEditorPanel` 与共享 `ContentPreviewCanvas`，支持 `Hero / TOC / Gate / Pricing / 正文块 / 收费区块 / 常见 shortcode / 表格块` 的表单、plan 快选、快捷插入、页面内定位高亮、结构块上移/下移/删除与拖拽排序，以及预览画布对 `Hero/TOC/Gate/Pricing/Markdown` 的点击回写、Hero/TOC/Gate/Pricing 内联保存、收费区块模式直接改写、正文块/收费区块/表格块/inner shortcode 的正文内联编辑、实时预览与基础拖拽排序，并补入正文标题导航、正文块导航与正文工作区；正文工作区现已能直接展开 `heading / paragraph / paid_block / table / callout / embed / figure / video / youtube / bilibili / gallery / details / codeblock / button / divider` 并在预览区本体内完成编辑，同时已支持围绕当前块前后插入正文、提示块、会员区块、表格、折叠块、按钮块、代码块和分隔块，并把块间插入条与当前块附近插入条都收成折叠式交互。按纠正后的主规格口径，这一项完成的是一层 `Markdown-first` 的可视化结构编辑层：页面 `title` 仍由页面字段维护，正文 heading 的可视化结构编辑范围明确限定为 `H2~H6`，不支持的细节继续回退到 Markdown
    - 依赖前提：preview、overlay 写回、runtime contract 稳定
    - 这是编辑器层最上层能力，必须最后做

##### 20.9.5.1 `P3 / Visual Editor` 实施分解

为避免偏离“workspace revision + Hugo 文件树唯一真相源”主线，`Visual Editor` 只允许沿下面 5 个子阶段推进：

1. `[x]` `P3-VE-1 VisualBlock AST`
   - 将 markdown/front matter/access contract 投影成稳定的 `VisualEditorContentProfile.blocks`
   - 第一版已纳入 `heading`、`paragraph`、`paid_block` 以及常见 shortcode / table 结构块：`callout / embed / figure / video / youtube / bilibili / gallery / details / codeblock / button / divider / table`
   - 后续再扩展 `image paragraph`、更细粒度正文片段块
   - 不允许直接绕过 markdown 文件维护另一套前端内容真相源

2. `[x]` `P3-VE-2 Block Navigation / Canvas Bridge`
   - 让侧边面板、预览画布和 markdown 编辑器共同消费同一套 block 标识
   - 现已完成标题导航、收费块导航、正文块导航、预览点击回写，且 `VisualEditorPanel` 已开始消费 `profile.blocks` 做结构导航与基础拖拽排序

3. `[x]` `P3-VE-3 Block Inline Editing`
   - 让 `Hero / TOC / Gate / Pricing / paid_block body` 可以在画布内直接修改
   - 保存后仍必须回写 `source/overlay/content/**`

4. `[x]` `P3-VE-4 Block Reorder / Structural Editing`
   - 基于 `VisualBlock AST` 做块级排序、增删和更丰富的块类型编辑
   - 第一版已补入 `paid_block`、`heading section` 以及常见 shortcode 结构块的 `move up/down/remove/update-fields` 操作，后端通过 `block_operation` 复用现有 markdown/revision/build 主链，前端 `VisualEditorPanel` 与 `ContentPreviewCanvas` 已开始共同消费这条能力
   - 必须确保回写结果仍是 Hugo 可接受的 markdown/front matter
   - 页面级 `title` 仍由 front matter / 内容主字段维护，不与正文 heading 混用；正文 heading 的可视化结构编辑范围明确限定为 `H2~H6`

5. `P3-VE-5 Markdown-first Visual Layer`
   - `[x]` 预览画布已支持 Hero/TOC/Gate/Pricing 内联编辑，`heading / paragraph / paid_block / shortcode / table` 的点击定位、正文直接编辑、实时预览、常见结构块插入，以及 `paid_block / shortcode / table / paragraph` 的基础拖拽排序；侧边结构导航也已补入基础拖拽排序，正文工作区已能按文档顺序直接展开 `heading / paragraph / paid_block / table / callout / embed / figure / video / youtube / bilibili / gallery / details / codeblock / button / divider`，并对这些正文工作区块提供基础拖拽、点击预览直接进入编辑、编辑框自动聚焦、统一快捷键保存/取消，以及围绕当前块前后直接插入正文、提示块、会员区块、表格、折叠块、按钮块、代码块和分隔块，并把块间插入条与当前块附近插入条都收成折叠式交互
   - 这一阶段的目标不是重新实现一个成熟通用 WYSIWYG，而是提供一层以 Markdown/Hugo 文件树为唯一真相源的可视化结构编辑层：支持的块直接改，不支持的细节明确回退到 Markdown
   - 页面 `title` 仍由页面字段维护，正文 heading 的可视化结构编辑范围明确限定为 `H2~H6`；因此这一阶段按纠正后的边界定义已完成

#### 20.9.6 第六层：最后接 Git

21. `[ ]` `P5 / git repo 成为 workspace base source`
    - 依赖前提：source/base 物化路径、import/base layer 模型稳定

22. `[ ]` `P5 / git synced repo -> workspace revision`
    - 依赖前提：git base source 可落地、revision 生命周期可切换

23. `[ ]` `P5 / git pull / webhook -> revision 演进`
    - 依赖前提：git synced repo 与 revision 切换稳定

#### 20.9.7 可直接作为后续实现顺序的清零队列

按当前真实状态，剩余待清零队列已经收缩为 4 项：

1. `[~]` `P0-1` 现网 migration 执行与回填脚本
2. `[~]` `P5-0` 保留旧 `tenant_git_config` 与 build git checkout 兼容收口
3. `[ ]` `P5-1` git repo 成为 workspace base source
4. `[ ]` `P5-2` git synced repo -> workspace revision -> pull/webhook 演进
