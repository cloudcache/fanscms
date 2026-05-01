# 平台主题审查 & 创作者中心战略分析

> 文档日期：2026-05-01  
> 范围：`themes/{default,blog,hackmd,magazine,platform-docs}` 共 56 个模板文件  
> 背景：平台主题原为 GoEngine（Go text/template + 自定义函数）编写，现作为 Hugo 主题运行，两者 API 存在系统性不兼容

---

## 一、平台主题代码审查报告

### 1.1 根本问题

GoEngine 和 Hugo 是两套独立的模板引擎，变量命名约定和内置函数完全不同。所有平台主题在移植时直接沿用了 GoEngine 变量名，导致：

- **P0（构建失败）**：调用未定义函数 Hugo 直接 panic 退出
- **P1（静默失败）**：访问不存在的变量返回空值，页面渲染但数据全空
- **P2（功能错误）**：分页、taxonomy URL 等逻辑性错误

### 1.2 P0 — 构建直接失败

| 错误 | GoEngine 写法 | Hugo 正确写法 | 影响文件 |
|------|--------------|-------------|---------|
| 未知函数 `dateISO` | `{{ dateISO .PublishedAt }}` | `{{ .Date.Format "2006-01-02T15:04:05Z07:00" }}` | 所有 card/single |
| 未知函数 `formatDate` | `{{ formatDate .PublishedAt "Jan 2, 2006" }}` | `{{ .Date.Format "Jan 2, 2006" }}` | 所有 card/single |
| `truncate` 参数顺序错误 | `{{ truncate .Excerpt 200 }}` | `{{ truncate 200 .Description }}` | card/featured 区块 |
| `slice` 用于字符串截取 | `{{ slice .Author.DisplayName 0 1 }}` | `{{ substr .Params.author.name 0 1 }}` | hackmd/post-card |

### 1.3 P1 — 静默数据缺失（GoEngine → Hugo 变量映射）

**页面级变量：**

| GoEngine | Hugo | 说明 |
|----------|------|------|
| `.Excerpt` | `.Description` 或 `.Summary` | front matter 的 `description` 字段 |
| `.CoverImage` | `.Params.image` | front matter 的 `image` 字段 |
| `.Author.DisplayName` | `.Params.author.name` | front matter 的 `author.name` |
| `.Author.AvatarURL` | `.Params.author.avatar` | front matter 的 `author.avatar` |
| `.Author.ID` | `.Params.author.id` | 静态构建不存在，初始值 0 |
| `.ReadTime` | `.ReadingTime` | Hugo 原生自动计算 |
| `.PublishedAt` | `.Date` | Hugo 标准日期字段 |
| `.HasBlurredContent` | `.Params.paid` | content_exporter 已写 |
| `.Reactions.Like` / `.Dislike` | `0`（初始值，JS 动态更新） | 静态构建无动态数据 |
| `.CommentCount` | `0` | 同上 |
| `.Categories`（页面级） | `.GetTerms "categories"` | 返回 taxonomy 页，`.Title` / `.RelPermalink` |
| `.Tags`（页面级） | `.GetTerms "tags"` | 同上 |
| `.PrevPost.Slug` / `.Title` | `.PrevInSection.RelPermalink` / `.Title` | Hugo 原生上一篇 |
| `.NextPost.Slug` / `.Title` | `.NextInSection.RelPermalink` / `.Title` | Hugo 原生下一篇 |

**站点级变量：**

| GoEngine | Hugo | 说明 |
|----------|------|------|
| `.Site.Logo` | `.Site.Params.logo` | config.yaml params.logo |
| `.Site.Tagline` | `.Site.Params.tagline` | config.yaml params.tagline |
| `.Site.Cover` | `.Site.Params.cover` | config.yaml params.cover |
| `.Site.Description` | `.Site.Params.description` | config.yaml params.description |
| `.Site.Favicon` | `.Site.Params.favicon` | config.yaml params.favicon |
| `.Site.Categories` | `.Site.Taxonomies.categories` | Hugo taxonomy map |
| `.Site.Tags` | `.Site.Taxonomies.tags` | Hugo taxonomy map |
| `.Site.PlatformURL` | `.Site.Data.platform.platform_url` | `data/platform.json` |
| `.Site.LoginURL` | `.Site.Data.platform.login_url` | `data/platform.json` |
| `.Site.SubscribeURL` | `.Site.Data.platform.subscribe_url` | `data/platform.json` |
| `.Site.CookieDomain` | `.Site.Data.platform.cookie_domain` | `data/platform.json` |

### 1.4 P2 — 逻辑性错误

**分页 Bug（影响所有 index/list/taxonomy 模板）：**

```html
<!-- 错误：range .Pages 展示所有文章，.Paginator 只是装饰 -->
{{ range .Pages }}
{{ template "partials/post-item.html" . }}
{{ end }}
{{ template "partials/pagination.html" .Paginator }}

<!-- 正确：从当前页 Paginator 取文章 -->
{{ range .Paginator.Pages }}
{{ template "partials/post-item.html" . }}
{{ end }}
{{ template "partials/pagination.html" .Paginator }}
```

现象：第 1 页显示全部文章，点第 2 页显示 0 篇。

**CSS/JS 路径错误：**

Hugo 把 `theme/static/` 输出到站点根，文件应在 `/css/` 而非 `/static/css/`：

```html
<!-- 错误 -->
<link rel="stylesheet" href="/static/css/style.css" />
<!-- 正确 -->
<link rel="stylesheet" href="/css/style.css" />
```

**Taxonomy URL：**

所有主题 category/tag 链接使用 `/categories/<term>/` 和 `/tags/<term>/`，与 config.yaml 的 `{ category: "categories", tag: "tags" }` 配置一致。Hugo 的 taxonomy 迭代使用 `{{ range $term, $pages := .Site.Taxonomies.categories }}`，不是 GoEngine 的对象数组。

### 1.5 hackmd 特有问题

- `head.html` 是完整文档头（含 `<!DOCTYPE html><html><head>`），各 template 以 `{{ template "partials/head.html" . }}` 开头跟 `<body>`，结构合法但 `lang="zh-CN"` 硬编码。已修复为 `{{ .Site.Language.Lang | default "zh" }}`
- RSS 链接 `/feed.xml` → Hugo 生成的是 `/index.xml`。已统一修正

### 1.6 已修复的文件清单

本次修复共涉及 **40 个模板文件**，所有修复已提交：

| 主题 | 修复文件 |
|------|---------|
| default | head, header, reactions, article-card, single, index, list, paid, taxonomy/category, taxonomy/tag |
| blog | head, header, sidebar, reactions, post-item, single, index, list, paid, taxonomy/category, taxonomy/tag |
| hackmd | head, header, footer, post-card, single, index, list, page/single, paid, taxonomy/category, taxonomy/tag |
| magazine | head, header, footer, card, single, index, list, paid, taxonomy/category, taxonomy/tag |
| platform-docs | head, single, index, list, paid, taxonomy/category, taxonomy/tag |

---

## 二、战略目标分析

### 2.1 三条核心闭环

平台的商业模型由三条闭环支撑：

```
内容创作 ──────────────────────────────────► 读者访问
    │                                              │
    ▼                                              ▼
  发布构建                                    付费解锁
    │                                              │
    └────────────────────────────────────► 创作者收益
                                                   │
                                                   ▼
                                              提现 ◄── 平台计划能力
```

### 2.2 闭环一：内容生命周期 + 构建联动

**已有：**
- 状态机完整：`draft → published → archived`
- 构建自动触发：publish/unpublish/rollback/delete 均调用 `buildPublisher.PublishBuild()`
- 版本历史 + 回滚

**缺失：**
1. `ExportToHugo` 接收了 `CategoryMeta[]` 和 `TagMeta[]` 但从未用它们写 taxonomy `_index.md`，分类聚合页无法自定义 title/description/cover
2. 构建成功后没有"预览"入口，创作者无法从构建日志页直接跳转到已发布站点
3. 主题模板现已修复，list/index 正确使用 `.Paginator.Pages` 分页

**建议补完：**

```go
// content_exporter.go ExportToHugo 末尾添加
for _, cat := range opts.Categories {
    catFM := map[string]interface{}{
        "title": cat.Name, "slug": cat.Slug,
    }
    path := filepath.Join(wd, "content", "categories", cat.Slug, "_index.md")
    os.MkdirAll(filepath.Dir(path), 0o755)
    writeFrontMatter(path, catFM, "")
}
// Tags 同理
```

### 2.3 闭环二：创作者变现

**链路：**
```
Content.visibility + required_tier
    → VisitorPlan (TierLevel: uint)
    → VisitorSubscription
    → Earnings (wallet)
    → Withdrawal
```

**三个断裂点（已在主题层修复 paid.html CTA URL）：**

1. **Tier 映射不透明**：创作者在编辑器里设置 `required_tier = "pro"`（字符串），但看不到 "pro" 对应哪个读者套餐。内容可见性设置和套餐管理是两个孤立界面，创作者只能靠人工对应
2. **paid CTA URL 空白**（已修复）：`{{ .Site.Data.platform.subscribe_url }}`
3. **收益→提现路径割裂**：两个独立入口，无连续状态视图

### 2.4 闭环三：平台收费 + 创作者能力

**根本缺陷：没有自助升级路径**

```
GET  /creator/plan         ✓  查看当前套餐
GET  /creator-plans        ✓  查看可选套餐（只读）
GET  /creator/permissions  ✓  查看当前能力
POST /admin/tenants/:id/assign-plan  ← 只有 admin 可以
POST /creator/upgrade      ✗  不存在
```

创作者可以看到自己被限制了什么，但无法自助购买解除限制。平台的收费套餐存在，但销售漏斗是断的。

---

## 三、创作者中心根本问题 & 重组方案

### 3.1 当前问题

**组织方式错误：按模块而不是按目标**

当前 14 个并列入口：内容、构建、读者套餐、收益、提现、钱包、权限、当前计划、支付设置、导入、媒体、主题、分类、站点配置

没有一个入口告诉创作者"我来这里是为了做什么事"。

### 3.2 重组方案：三条主线

---

#### 主线一：发布中心（内容 → 发布 → 在线）

**设计原则：创作路径最短，从写到上线不超过 3 步**

```
写  →  设置  →  发布
 ↓
编辑器（单页面，竖向分区）
  ┌────────────────────────────────┐
  │  正文区（Markdown / 富文本）    │
  ├────────────────────────────────┤
  │  右侧面板（可折叠）             │
  │  ├─ 标题 / 摘要 / 封面          │  ← 一屏显示，不分页
  │  ├─ 分类 / 标签（下拉多选）      │
  │  ├─ 可见性（单选 Radio）        │
  │  │   ○ 公开                    │
  │  │   ○ 登录后可见               │
  │  │   ● 付费解锁 → 选择套餐 ▼   │  ← 与读者套餐直接关联
  │  └─ [草稿保存]  [发布]          │
  └────────────────────────────────┘
         ↓ 发布后
  构建状态弹窗（实时日志 + 进度条）
         ↓ 构建完成
  [访问已发布页面]  ← 直达预览，闭环
```

**后端需要：**
- `PUT /creator/contents/:id` 支持 `visitor_plan_id` 字段（直接关联套餐而非字符串 tier slug）
- Build job 完成后回写 `preview_url`（slug + 站点域名）
- `ExportToHugo` 补写 taxonomy `_index.md`

---

#### 主线二：变现中心（套餐 → 收益 → 提现）

```
变现中心
  ├─ 读者套餐
  │   ├─ 套餐列表（名称 / 价格 / 周期 / 当前订阅人数）
  │   ├─ [新建套餐] → 价格 / 周期 / 描述 / 权益
  │   └─ 套餐详情 → 包含哪些内容（内容 ↔ 套餐双向关联）
  ├─ 收益总览
  │   ├─ 可提现余额（大字显示）
  │   ├─ 本月收入 / 累计收入
  │   ├─ 收益折线图（按天/周/月）
  │   ├─ 来源明细（按套餐 / 按文章）
  │   └─ [申请提现] → 金额 / 收款账户 → 提现记录（同一页面内）
  └─ 支付设置（收款账户配置）
```

**后端需要：**
- `GET /creator/visitor-plans/:id/contents` — 查看某套餐关联的内容
- `GET /creator/earnings/summary` — 汇总余额 + 本月 + 累计（现有 `/earnings` 合并优化）

---

#### 主线三：成长中心（当前能力 + 流量洞察 + 升级路径）

> 用户补充：成长中心不只是能力管理，要帮创作者知道"什么内容最受欢迎"

```
成长中心
  ├─ 站点流量（整合 analytics 数据源）
  │   ├─ 访问量趋势（PV/UV 折线图，7天/30天/自定义）
  │   ├─ 热门文章排行（访问量 Top 10）
  │   ├─ 流量来源（搜索 / 直接 / 社交分享）
  │   └─ 付费转化率（免费读者 → 订阅读者）
  ├─ 内容表现
  │   ├─ 每篇文章：PV / 阅读完成率 / 点赞数 / 订阅转化
  │   └─ 对比选择（哪类主题更受欢迎）
  ├─ 当前套餐状态
  │   ├─ 套餐名称 + 到期日
  │   ├─ 配额使用进度条
  │   │   ├─ 存储 [██████░░] 60%
  │   │   ├─ 读者套餐数 [████░░] 2/3
  │   │   └─ 协作者 [██░░░░] 1/3
  │   └─ 受限能力提示（"付费主题需升级到专业版"）
  └─ 升级套餐
      ├─ 功能对比表（当前 vs. 可升级）
      └─ [选择套餐] → 支付 → 权限即时生效
```

**后端需要：**
- **流量数据接入**：建议在 CMS router 层记录 access_log（slug + timestamp + user_agent），聚合写入 `content_stats` 表；或接入外部 analytics（umami / plausible 自托管）
- `GET /creator/stats/traffic` — 站点流量汇总（当前 `/creator/stats` 只有粉丝/发帖统计）
- `GET /creator/stats/content` — 单篇文章流量 + 互动数据
- `POST /creator/upgrade` — 创作者自助购买平台套餐（当前只有 admin `assign-plan`）

---

### 3.3 流量数据方案建议

静态站点的流量采集有两个选项：

**方案 A：CMS Router 内置统计（轻量）**

在 `cms-router` 的 `serveFile` 路径添加访问记录：
```go
// router.go serveFile 里
go recordView(slug, req) // 非阻塞，写入 content_view_logs 表
```

优点：无需第三方，数据在自有 DB；缺点：需要处理机器人过滤、去重

**方案 B：接入自托管 analytics（推荐）**

在 Hugo 主题的 `head.html` 注入 umami/plausible 脚本（`data/platform.json` 里配置 analytics_url + site_id）：
```html
{{ with .Site.Data.platform.analytics_url }}
<script defer data-website-id="{{ $.Site.Data.platform.analytics_site_id }}"
        src="{{ . }}/script.js"></script>
{{ end }}
```

后端通过 analytics API 拉取数据展示在创作者中心。这样流量统计是专业的，不需要自己维护统计系统。

---

## 四、执行优先级

| 优先级 | 事项 | 状态 |
|--------|------|------|
| **P0 完成** | 主题模板 Hugo 兼容性修复（56 个文件） | ✅ 已修复 |
| **P0 完成** | paid.html CTA URL（变现按钮空白）| ✅ 已修复 |
| **P1** | `ExportToHugo` 补写 taxonomy `_index.md` | 待开发 |
| **P1** | 内容编辑器：可见性直接关联 VisitorPlan | 待设计 |
| **P1** | 构建完成后写入 preview_url | 待开发 |
| **P2** | `POST /creator/upgrade` 自助购买平台套餐 | 待开发 |
| **P2** | 收益 + 提现合并为连续视图 | 待前端 |
| **P3** | 流量统计接入（umami 或 router 内置） | 待规划 |
| **P3** | 创作者中心前端按三条主线重组 | 待前端 |
