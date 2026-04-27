# Hugo 兼容、统一访问策略与 CloudCannon 能力增强实施规格

> 版本: v1.2
> 日期: 2026-04-26
> 状态: 内部实施规格（持续修订）
> 目标读者: 产品负责人、后端、前端、平台工程

---

## 1. 摘要

本稿是可直接拆任务的实施规格，覆盖四条主线：

1. 补齐 Hugo 兼容关键缺口，不破坏现有内容商业化与访问控制链路
2. 将"付费区块"升级为统一 `AccessPolicyV3`，同时支持页面级与区块级访问策略
3. 将内容编辑、属性保存与内容管理列表整合为统一内容工作台
4. 增强 Git、编辑协作、预览流、企业治理和 Creator Plan 联动能力

**文档规则**：所有列出的任务都是待完成项，文档不设优先级门控，编码顺序由实施方决定。

---

## 2. 已锁定的决策

- Git 首版按"第三方 Provider 优先"定稿：先支持 GitHub、Gitea、GitLab 绑定、webhook、preview，自建 Git server 仅作为后续备选
- 访问控制首版按"页面级 + 区块级同时支持"定稿：整篇内容与内容片段共享同一套 `AccessPolicyV3`
- Hugo 兼容层只负责"生成什么"，访问控制层只负责"谁能看什么"，两层不得耦合
- `AccessPolicy`、`capability`、`quota` 三层分治，不允许散落成布尔字段和页面级硬编码

---

## 3. 当前代码基线

### 3.1 Hugo / 模板运行时

- 模板引擎与 Hugo 风格函数：`internal/template/go_engine.go`
- 模板上下文：`internal/template/context.go`
- SSG 构建：`internal/render/ssg.go`
- front matter：`internal/render/frontmatter.go`

已具备：Go `html/template` 骨架、`baseof.html`、partials、shortcodes、`.Site.Pages`/`.Site.RegularPages`、基础 taxonomy（category/tag）、`data/`、简化版 `i18n/T`、branch bundle 识别跳过、front matter 字段回填

仍缺：见第 6 节完整清单

### 3.2 访问控制与内容商业化

- 内容模型：`internal/content/model.go`
- 访问判定：`internal/content/service.go`
- Router access-check：`internal/router/access.go`
- 付费内容设计底稿：`docs/design-paid-content-v2.md`

已具备：`visibility`、`access_policy`、`pricing_rule`、`single_price`、`single_currency`、blur/full 双产物访问链路

仍缺：follow 进入统一访问判定、页面级与区块级统一策略结构、manifest 结构化权限描述、reader CTA 分策略渲染

### 3.3 关注、计划与权限基础

- follow 能力：`internal/creator/model.go`、`internal/creator/service.go`
- plan/quota 模型：`internal/plangate/model.go`
- capability 设计稿：`docs/rbac-capability-plan-implementation-spec.md`
- build + git 设计稿：`docs/build-system-db-integration.md`
- Creator 菜单权限过滤：`frontend/src/app/creator/layout.tsx`

---

## 4. 架构不变量

以下约束对所有工作流生效：

- `internal/template/*`、`internal/render/*` 负责模板、资源、内容模型、构建产物；不得直接决定用户最终是否能看到 full 内容
- SSG 构建阶段负责产出 full / blur 和结构化 access manifest；Router 负责根据 manifest 调用 access-check；任何 Hugo 兼容增强不得绕过这条链路
- `AccessPolicy` 决定"谁能看内容"，`capability` 决定"用户/租户是否可使用某项产品能力"，`quota` 决定"该能力能创建或持有多少"
- Git 首版只做"外部仓库 → 平台构建"，不要求后台改动双向回写 Git
- Visual Editor 首版只承诺平台标准组件；第三方 Hugo 主题仅支持"检测到可映射组件时的部分可视化"

---

## 5. 统一接口与数据形状

### 5.1 `AccessPolicyV3`

页面级与区块级共用同一结构：

```json
{
  "mode": "follow_or_subscribe",
  "required_tier": 2,
  "allow_creator": true,
  "allow_admin": true,
  "cta_variant": "follow_or_subscribe"
}
```

`mode` 枚举（首版固定 9 项，不引入任意布尔表达式 DSL）：
- `public`
- `login_required`
- `follow_required`
- `subscription_required`
- `tier_required`
- `purchase_required`
- `login_or_follow`
- `follow_or_subscribe`
- `subscribe_or_purchase`

策略继承规则：
- 页面级策略存于 `content.access_policy`
- 区块级策略存于 `block.access_policy`
- 区块未定义策略时继承页面策略；区块定义策略时覆盖页面策略

### 5.2 `AccessManifestV2`

```json
{
  "content_id": 123,
  "page_access": { "mode": "public" },
  "blocks": [
    { "id": "b1", "access": { "mode": "follow_required" } },
    { "id": "b2", "access": { "mode": "tier_required", "required_tier": 2 } },
    { "id": "b3", "access": { "mode": "purchase_required" } }
  ]
}
```

要求：manifest 同时覆盖页面级与区块级权限；Router 只消费 manifest，不自行推导业务规则；build 阶段保证 blur/full 与 manifest 严格一致

### 5.3 `GitProviderConfig`

```json
{
  "provider": "github",
  "repo": "org/site-repo",
  "branch": "main",
  "auth": { "mode": "deploy_key" },
  "webhook": { "enabled": true },
  "sync_enabled": true
}
```

`provider`：`github` / `gitea` / `gitlab`

### 5.4 `PreviewSite`

```json
{
  "branch": "feature/new-home",
  "commit": "abc123",
  "url": "https://preview.example.com/tenant/feature-new-home",
  "status": "ready",
  "expires_at": "2026-05-03T00:00:00Z"
}
```

`status`：`queued` / `building` / `ready` / `failed` / `expired`

### 5.5 `ContentWorkspace`

编辑页统一读取模型：

```json
{
  "id": "content-uuid",
  "title": "文章标题",
  "body": "markdown body",
  "cover_image_url": "https://example.com/cover.jpg",
  "meta": { "excerpt": "摘要", "language": "zh-CN", "slug": "my-post" },
  "access_policy": { "mode": "follow_or_subscribe" },
  "pricing": { "single_price": 12.5, "single_currency": "CNY" },
  "organization": { "categories": [], "tags": [] },
  "status": { "content_status": "draft", "published_at": null },
  "versions": [],
  "build": { "last_status": "success" },
  "preview": { "status": "ready" }
}
```

### 5.6 `ContentListItem`

```json
{
  "id": "content-uuid",
  "title": "文章标题",
  "cover_thumbnail_url": "https://example.com/thumb.jpg",
  "type": "post",
  "status": "published",
  "visibility": "subscription_required",
  "monetization": "subscription",
  "updated_at": "2026-04-26T10:00:00Z"
}
```

### 5.7 `ContentMetaSaveResult`

```json
{ "workspace": { "id": "content-uuid", "cover_image_url": "..." } }
```

要求：返回持久化后的最新内容快照；UI 保存成功后只允许用这个结果回填；不允许保存成功后再通过另一套较薄 read model 覆盖新值

### 5.8 `MonetizationBadge`

列表和详情共用的变现状态表达，由 `AccessPolicyV3.mode` 推导，至少区分 6 种状态（`public`/`login_required`/`follow_required`/`subscription_required`/`tier_required`/`purchase_required`）；编辑页、列表页、preview 摘要中表达一致

### 5.9 编辑器回源矩阵（固定，不允许漂移）

| 编辑器 | 读取来源 | 保存回源 |
|--------|----------|----------|
| Source Editor | 模板、样式、脚本、原始 markdown | repo 文件或 tenant custom template 文件 |
| Content Editor | `contents`、front matter、SEO/定价/策略元数据 | `contents` + front matter 同步 |
| Data Editor | `data/` 目录、JSON/YAML/TOML | theme/tenant data files |
| Visual Editor | 平台标准组件 schema、页面结构、组件 props | component props / front matter / data files |

---

## 6. Hugo 兼容实施规格

### 6.1 目标

把 Hugo 兼容从"简单主题可跑"提升为"中等复杂主题可迁移"，重点补齐模板函数、section/content 模型、taxonomy、resources 四件套。

### 6.2 配置优先级（必须实现，当前完全未实现）

内容模型合并顺序（高优先级覆盖低优先级）：

```
content front matter > section/_index metadata > tenant settings > theme defaults
```

taxonomy 配置合并顺序：

```
tenant override > theme config.yaml > system defaults (category, tag)
```

menus 配置合并顺序：

```
content/menu front matter > tenant navigation settings > theme config.yaml menus
```

当前状态：只有 tenant 层和 front matter 层，section metadata 层完全不存在，theme defaults 层不合并。

### 6.3 模板函数补全

#### 必须修复的 bug（当前实现错误）

| 函数 | bug | 修复方案 |
|------|-----|----------|
| `title` | 注册为 `strings.ToTitle`，把所有字母转全大写 | 改为 title-case：每词首字母大写，其余小写；注意不处理停用词（保持简单实现） |
| `trim` | 注册为 `strings.TrimSpace`，无 cutset 参数 | 改为 `trim s cutset`，调用 `strings.Trim(s, cutset)` |
| `where` | 只支持隐式 `==`，无 operator 参数 | 支持 4 参数形式：`where collection key op value`；op 支持 `"=="` `"!="` `"<"` `">"` `"<="` `">="` `"in"` `"not in"` `"intersect"` |

#### 必须新增——字符串类

| 函数 | 签名 | 实现来源 |
|------|------|----------|
| `trimPrefix` | `trimPrefix prefix s` | `strings.TrimPrefix(s, prefix)` |
| `trimSuffix` | `trimSuffix suffix s` | `strings.TrimSuffix(s, suffix)` |
| `trimLeft` | `trimLeft cutset s` | `strings.TrimLeft(s, cutset)` |
| `trimRight` | `trimRight cutset s` | `strings.TrimRight(s, cutset)` |
| `chomp` | `chomp s` | 去除尾部所有换行符和回车 |
| `substr` | `substr s start [length]` | Unicode-safe 字符串截取 |
| `findRE` | `findRE pattern s [n]` | `regexp.FindAllString`，n 为最大匹配数 |
| `findRESubmatch` | `findRESubmatch pattern s [n]` | `regexp.FindAllStringSubmatch` |
| `anchorize` | `anchorize s` | 小写 + 非字母数字替换为 `-` + 去重折叠，匹配 Hugo 行为 |
| `strings.Count` | `strings.Count s substr` | `strings.Count` |
| `strings.Repeat` | `strings.Repeat s n` | `strings.Repeat` |
| `strings.RuneCount` | `strings.RuneCount s` | `utf8.RuneCountInString` |

#### 必须新增——集合类

| 函数 | 签名 | 实现说明 |
|------|------|----------|
| `in` | `in set item` | set 为 slice 时逐元素对比；set 为 string 时用 `strings.Contains`；支持多种 comparable 类型 |
| `append` | `append slice item...` | reflect 泛型 append，支持任意元素类型 |
| `uniq` | `uniq slice` | 基于 `fmt.Sprint` 去重（保持 Hugo 语义） |
| `union` | `union slice1 slice2` | 合并两个 slice 并去重 |
| `intersect` | `intersect slice1 slice2` | 两个 slice 的交集 |
| `complement` | `complement main exclude...` | 差集：main 中排除出现在 exclude 中的元素 |
| `symdiff` | `symdiff set1 set2` | 对称差集 |
| `shuffle` | `shuffle slice` | 随机打乱顺序，使用 `math/rand` |
| `merge` | `merge base override` | 合并两个 map，override 覆盖 base |
| `group` | `group collection key` | 按字段值分组，返回 `[]KeyValues` |

#### 必须新增——数学类

| 函数 | 签名 | 实现来源 |
|------|------|----------|
| `math.Abs` / `abs` | `math.Abs n` | `math.Abs` |
| `math.Ceil` / `ceil` | `math.Ceil n` | `math.Ceil` |
| `math.Floor` / `floor` | `math.Floor n` | `math.Floor` |
| `math.Round` / `round` | `math.Round n` | `math.Round` |
| `math.Sqrt` / `sqrt` | `math.Sqrt n` | `math.Sqrt` |
| `math.Pow` / `pow` | `math.Pow base exp` | `math.Pow` |
| `math.Log` / `log` | `math.Log n` | `math.Log` |
| `math.Max` / `max` | `math.Max a b` | 数值类型统一转 float64 后比较 |
| `math.Min` / `min` | `math.Min a b` | 同上 |

注：每个函数同时注册两个别名（`math.Ceil` 和 `ceil`），匹配不同主题的调用风格。

#### 必须新增——类型转换类

| 函数 | Hugo 签名 | 实现说明 |
|------|-----------|----------|
| `int` | `int v` | 支持 string/float/bool → int；string 解析失败返回 0 |
| `float` | `float v` | 支持 string/int/bool → float64 |
| `string` | `string v` | `fmt.Sprint(v)` |
| `bool` | `bool v` | 空字符串/0/false → false，其余 → true |

#### 必须新增——日期类

| 函数 | 签名 | 实现说明 |
|------|------|----------|
| `time` | `time str` 或 `time layout str` | 单参数时按常见格式逐一尝试解析（RFC3339/2006-01-02 等）；双参数时用指定 layout |
| `duration` | `duration unit n` | `unit` 为 `"s"/"m"/"h"` 等，返回 `time.Duration` |

#### 必须新增——HTML/安全类

| 函数 | 签名 | 实现来源 |
|------|------|----------|
| `htmlEscape` | `htmlEscape s` | `html.EscapeString` |
| `htmlUnescape` | `htmlUnescape s` | `html.UnescapeString` |
| `safeHTMLAttr` | `safeHTMLAttr s` | `template.HTMLAttr(s)` |
| `safeURL` | `safeURL s` | `template.URL(s)` |
| `emojify` | `emojify s` | 调用 emoji 库或 no-op（返回原字符串） |

#### 必须新增——编码类

| 函数 | 签名 | 实现来源 |
|------|------|----------|
| `base64Encode` | `base64Encode s` | `base64.StdEncoding.EncodeToString` |
| `base64Decode` | `base64Decode s` | `base64.StdEncoding.DecodeString` |
| `jsonify` | `jsonify v` 或 `jsonify opts v` | `json.Marshal`；opts 支持 `indent` |
| `md5` | `md5 s` | `crypto/md5`，返回 hex string |
| `sha256` | `sha256 s` | `crypto/sha256`，返回 hex string |

#### 必须新增——路径类

| 函数 | 签名 | 实现来源 |
|------|------|----------|
| `path.Base` | `path.Base p` | `path.Base` |
| `path.Dir` | `path.Dir p` | `path.Dir` |
| `path.Ext` | `path.Ext p` | `path.Ext` |
| `path.Join` | `path.Join parts...` | `path.Join` |
| `path.Split` | `path.Split p` | `path.Split`，返回 dir + file |

#### 必须新增——反射类

| 函数 | 签名 | 实现说明 |
|------|------|----------|
| `reflect.IsMap` | `reflect.IsMap v` | `reflect.ValueOf(v).Kind() == reflect.Map` |
| `reflect.IsSlice` | `reflect.IsSlice v` | `reflect.ValueOf(v).Kind() == reflect.Slice` |

#### 待实现——独立功能（有明确实现路径）

| 函数 | 实现路径 | 说明 |
|------|----------|------|
| `highlight` | `github.com/alecthomas/chroma`（纯 Go，无 CGO） | Hugo 语法高亮后端与 Hugo 自身一致，无可行性障碍；技术/文档类主题高频使用 |
| `partials.IncludeCached` | 模板渲染层维护 `map[partialName+argsHash]template.HTML` | 性能缓存函数，与 per-render clone 的模板隔离完全无关；未实现时 fallback 到 `partial`（功能正确，仅损失性能） |

#### 明确不实现（安全/范围边界）

| 函数集 | 原因 |
|--------|------|
| `images.*` | 需要图像处理库（缩放/裁剪/滤镜），运行时资源消耗不可控，不在模板引擎范围内 |
| `resources.*`（管线函数） | 见 6.6 节资源管线能力边界，按能力逐项边界划定，不整体排除 |
| `os.ReadFile`/`os.Getenv`/`os.Stat` | 安全风险：租户主题可读取宿主文件系统或环境变量；沙箱模式下必须屏蔽，无例外 |

### 6.4 section / list / `_index.md` 语义

当前只有"识别并跳过" branch bundle 的逻辑，需要补完整的 section 语义：

- 引入 section tree 构建：遍历内容时按 slug 层次建立父子关系
- branch bundle 的 `title`/`description`/`cover`/`params` 向下传递给对应 section list 页
- 模板上下文补充字段：
  - `.Section`：当前内容所属的 section slug
  - `.CurrentSection`：当前 section 对象（含 `Title`/`Description`/`Pages`）
  - `.IsHome`/`.IsSection`/`.IsPage`：已有，确认正确传递
  - `.Pages`：section 下的所有页面（non-bundle）
  - `.Sections`：子 section 列表
- 实现配置优先级层次（见 6.2 节）：section `_index.md` 的元数据填充其 section list context，不被 tenant settings 覆盖

### 6.5 自定义 taxonomy

- 允许 theme `config.yaml` 和 tenant settings 声明自定义 taxonomy（如 `series`/`author`/`event`）
- 当前硬编码的 `category`/`tag` 改为从声明中读取
- 构建对应 terms/list 页面（URL: `/{taxonomy}/{term}/`）
- 模板上下文补充 `.Site.Taxonomies`：`map[taxonomyName]map[term][]PageSummary`
- 每个 taxonomy 支持独立的模板 lookup：`layouts/taxonomy/{name}.html` → `layouts/_default/list.html`

### 6.6 resources 兼容层

**能力边界（固定，不得随意扩大承诺）**：

| 资源能力 | 实现方案 | 验收标准 |
|----------|----------|----------|
| `static/` 复制 | 已有 | 输出到 `public/static/`，路径正确 |
| CSS 文件直通（预编译好的 CSS） | 已有 | 直接可用 |
| `fingerprint` 实现 | SHA-256 文件内容哈希 + 重命名，返回带哈希的路径 | 主题可通过 `$res | fingerprint` 获取稳定指纹路径 |
| `resources.Get` stub | 按路径从 `assets/` 目录读取文件，返回资源对象（含 `.Content`/`.RelPermalink`/`.Permalink`） | `resources.Get "css/main.css"` 能返回文件内容，不编译 |
| `minify` stub | 对 CSS/JS 执行简单去注释和空白压缩（不依赖外部工具） | 返回压缩后字符串；结果可能不如完整 minifier |
| `toCSS` stub | 如果文件是 `.css` 直接返回；如果是 `.scss`，需要 `bep/golibsass` 实现编译 | 无 golibsass 时构建不崩溃但 SCSS 输出原始文本（fixture 中显式标注降级） |
| `js.Build` | 不实现；模板调用不崩溃，返回原始文件内容 | 使用 `js.Build` 的主题 JS 功能降级为静态引用 |
| `resources.Concat` | 支持多文件合并为单文件（读取 + 字符串拼接） | 返回合并后的资源对象 |
| `resources.ExecuteAsTemplate` | 将资源文件作为 Go template 执行，传入 site context | 常用于 CSS 变量注入 |

**注**：`assets/` 目录下的文件通过 `resources.Get` 读取，不会被直接复制到输出目录，需要模板显式引用后才输出。

### 6.7 `GetPage` / `ref` / `relref`

- `GetPage "path/to/page"` 或 `GetPage "section" "slug"`：按路径或 section+slug 查找页面，返回 PageSummary 对象
- `ref .Page "slug"` / `relref .Page "slug"`：解析相对或绝对页面引用为 URL
- 所有三个函数在查找失败时返回空字符串而非报错，避免阻断构建

### 6.8 TOML front matter 完整支持

- 补充 `parseTOMLFlat` 为完整 TOML 解析（支持 `[params]` 嵌套 table、`[[menu.main]]` 数组 table）
- 使用 `github.com/BurntSushi/toml` 或 `github.com/pelletier/go-toml` 替换手写 TOML 解析

### 6.9 多菜单体系

- `Site.Menus` 改为 `map[string][]MenuItem`（当前只有 `main`）
- 合并来源：theme `config.yaml` menus 声明 + tenant navigation settings + content front matter `[menu.main]` 块
- 模板上下文 `.Site.Menus.main`/`.Site.Menus.footer`/`.Site.Menus.social` 等按声明动态提供

### 6.10 Hugo fixture 主题测试集（质量门控）

以下 fixture 是 Hugo 兼容实施的验收基准，必须建立：

| Fixture | 覆盖能力 | 验收要求 |
|---------|----------|----------|
| `simple-blog` | single/list/partials/front matter/基础 taxonomy/baseof 继承 | 必须完整通过，输出完整有效 HTML |
| `sectioned-docs` | `_index.md`/section tree/list/.Section/.CurrentSection/多层嵌套 | 必须通过；section 元数据正确传递到 list 页 |
| `custom-taxonomy-theme` | 自定义 taxonomy/terms/list/.Site.Taxonomies | 必须通过；taxonomy 页面可生成，URL 正确 |
| `asset-heavy-theme` | `resources.Get`/CSS 直通/fingerprint/toCSS(降级) | 构建必须成功；SCSS 编译降级项显式标注 |

每个 fixture 必须有对应的 Go 集成测试，可在 CI 中自动运行，不依赖真实 Hugo 二进制。

---

## 7. 统一访问策略与内容变现实规格

### 7.1 目标

将"简单 paid block + 订阅判定"升级为统一访问策略系统，支持页面级与区块级策略共存，复用现有订阅、关注、单篇购买和 blur/full 输出链路。

### 7.2 首版支持的策略枚举

固定为 9 项（见第 5.1 节），不引入任意布尔表达式 DSL。

### 7.3 页面级与区块级统一

- 页面级策略写入 `content.access_policy`
- 区块级策略写入 `block.access_policy`
- 区块默认继承页面策略；区块显式策略覆盖页面策略
- 示例组合：整篇 `public` + 部分区块 `follow_required`；整篇 `subscription_required` + 个别区块 `tier_required`

### 7.4 访问判定顺序（固定）

1. creator（本人）
2. admin
3. purchased（单篇购买）
4. tier / subscription
5. follow
6. login
7. deny

设计原因：单篇购买应覆盖订阅限制；高 tier 自然覆盖低 tier；follow 与 login 在更低优先级兜底

### 7.5 Reader CTA 规则

Reader 端 CTA 必须按策略类型渲染，不得统一写成"订阅解锁"：

| 策略 | CTA |
|------|-----|
| `login_required` | 登录按钮 |
| `follow_required` | 登录 + 关注按钮 |
| `subscription_required` | 订阅按钮 |
| `tier_required` | 展示订阅等级要求 + 订阅按钮 |
| `purchase_required` | 展示价格 + 购买按钮 |
| `login_or_follow` | 登录为主，关注为次 |
| `follow_or_subscribe` | 关注为主，订阅为次 |
| `subscribe_or_purchase` | 订阅为主，购买为次 |

主次按钮由 `cta_variant` 决定，页面级与区块级均适用。

### 7.6 实施任务

- 定义统一 `AccessPolicyV3` JSON 结构，接管现有 `visibility`/`access_policy` 解释逻辑
- 补 follow、purchase、组合策略判定
- 构建页面级与区块级 `AccessManifestV2`
- Router 使用 manifest 调用 access-check，blur/full 输出与 manifest 严格一致
- 编辑器支持选择页面与区块策略
- 读者端 CTA 按策略渲染，follow/subscription/tier/purchase 走统一文案与按钮体系

---

## 8. 内容工作台一致性与编辑体验整合

### 8.1 目标

将内容编辑、内容属性和内容管理列表统一为同一条产品能力线，解决"正文编辑器 + 独立属性保存 + 轻量列表"三块割裂结构。

### 8.2 元数据写后读一致性

当前最明显的问题：封面图 URL 保存后会回跳旧值，本质是内容工作台读写模型不一致的外显症状。

规则：
- `contents.cover_image_url` 是封面图唯一权威来源
- 封面图、摘要、可见性、分类、标签、单篇价格、访问策略均属同一类内容元数据
- 属性保存成功后的返回值必须以持久化后的内容详情为唯一 UI 回填来源
- 不允许保存成功后再通过另一套较薄 read model 把旧值覆盖回来

### 8.3 `ContentWorkspace` 与 `ContentListItem` 角色固定

- 编辑页只读取 `ContentWorkspace`
- 列表页只读取 `ContentListItem[]`
- 不再直接依赖裸 `Content` 基础模型承担所有后台视图

`ContentWorkspace` 覆盖：正文、元数据、访问策略、定价、版本、build/preview 统一展示与编辑  
`ContentListItem` 覆盖：封面、状态、可见性、变现状态、更新时间、指标、快捷操作

### 8.4 工作台一体化

工作台区块：
- 基础信息：标题、摘要、封面、类型、语言
- 发布与可见性：状态、访问策略、发布日期
- 变现：订阅、等级、单篇购买
- 组织结构：分类、标签、slug、SEO
- 预览与构建：preview、build、版本记录

交互约束：
- "保存正文"和"保存元数据"可以保留不同按钮，但必须属于同一工作台
- 保存反馈、脏状态、回读刷新、错误提示统一
- 不再形成割裂心智

### 8.5 内容管理视图

列表页定位改为"内容运营后台"，默认列至少包含：封面、标题、类型、状态、可见性、变现状态、更新时间、快捷操作

支持保存筛选视图：草稿 / 已发布 / 需订阅 / 可购买 / 最近修改

二期扩展列：分类/标签、build 状态、preview 状态、评论/互动、访问量或反应数

---

## 9. Git Provider Integration 与 Preview 规格

### 9.1 正式路线

Git 能力按"第三方 Provider Integration"：
- Provider 首批支持：GitHub、Gitea、GitLab
- 统一抽象：`provider/repo/branch/auth/webhook`
- 首版只支持"外部仓库 → 平台构建"，不要求后台改动双向回写 Git

自建 Git server 不作为首发范围，原因：Git server 还包含鉴权、组织、SSH/HTTP 协议、hooks、Web UI 和长期运维成本。

### 9.2 Preview 流

Preview 是正式产品能力，不是分支名约定：
- 触发来源：branch push / PR push / manual request
- 产物：独立 preview URL
- 生命周期：生成 → 更新 → 过期清理
- 权限：内部成员可见、可选分享链接、客户只读

### 9.3 实施任务

- `GitProviderConfig` 作为 tenant 级 Git 配置
- `PreviewSite` 作为 build / preview 生命周期记录
- Git 绑定设置页
- webhook 验签
- push → build job → preview URL 完整打通（至少一种 provider）
- build log 与 commit 对齐
- preview 生命周期管理与手动刷新
- preview URL 与 branch/commit 可追溯

---

## 10. 编辑器、协作与客户交付规格

### 10.1 四界面矩阵（见第 5.9 节）

### 10.2 Visual Editor 边界

- 首版只对平台标准组件承诺完整可视化编辑
- 第三方 Hugo 主题只支持"检测到可映射组件时的部分可视化"
- 无法映射的部分回退到 Source Editor 或 Data Editor

### 10.3 协作角色

首批角色：`creator` / `editor` / `reviewer` / `client`

| 角色 | 编辑 | 评论/审阅 | 发布 | 分享 preview |
|------|------|-----------|------|--------------|
| creator | 是 | 是 | 是 | 是 |
| editor | 是 | 是 | 否 | 否 |
| reviewer | 否 | 是 | 否 | 否 |
| client | 否 | 只读 | 否 | 否 |

### 10.4 审核流

`draft → review → approved → publish`

- preview 默认绑定草稿或 review 态构建
- client 仅可通过分享的 preview 查看结果
- publish 权限与 capability 联动

### 10.5 实施任务

- Content Editor
- Data Editor
- preview 分享
- reviewer / client 只读预览
- Visual Editor（平台标准组件）
- Source Editor 增强
- 分支审核流
- 评论/审阅体验细化

---

## 11. 企业治理与 Creator Plan 联动规格

### 11.1 首批 capability matrix

| capability | 说明 |
|------------|------|
| `action.git.connect` | 绑定 Git provider |
| `action.preview.create` | 创建 preview 站点 |
| `action.preview.share` | 分享 preview 给外部 |
| `action.visual_editor.use` | 使用 Visual Editor |
| `action.client_share.use` | 客户共享功能 |
| `action.sso.configure` | 配置 SSO/SAML |
| `action.branding.configure` | 自定义品牌 |
| `action.edge_rules.manage` | 边缘规则管理 |

### 11.2 quota 示例

| quota | 说明 |
|-------|------|
| `git_repos` | 可绑定的 Git 仓库数 |
| `preview_sites` | 可创建的 preview 站点数 |
| `collaborators` | 协作成员数 |
| `client_reviewers` | 客户审阅者数 |

### 11.3 Plan 联动规则

- capability 决定开关；quota 决定数量
- 降级时保留已有数据，但禁用新增和高阶操作
- 例：已绑定 3 个 preview，降级后只允许 1 个时：已有 preview 可保留，不允许再新增，可要求用户清理后恢复完整能力

### 11.4 治理能力清单

- SSO / SAML
- 审计日志
- 品牌化后台
- 自定义测试域名
- Redirect / Rewrite 规则
- Header 规则
- 缓存策略
- 自定义边缘规则

---

## 12. 测试计划

### 12.1 Hugo 兼容样本测试

4 个 fixture 主题（见 6.10 节）必须作为 CI 集成测试，不依赖真实 Hugo 二进制。

验收标准：
- fixture 构建成功，输出目录结构正确
- section / taxonomy / resources 行为与预期一致
- 降级项在 fixture 说明和测试中显式标注

### 12.2 模板函数覆盖测试

- 每个新增/修复函数必须有单元测试，覆盖正常路径、边界值和错误路径
- 重点测试 `where` operator 各种组合
- 重点测试 `title`/`trim` 修复后的输出

### 12.3 访问控制测试

- 页面级覆盖所有 9 种策略
- 区块级覆盖所有 9 种策略
- 页面级 + 区块级组合（区块覆盖页面的各种场景）
- manifest 与 router access-check 一致
- blur/full 输出不串漏

### 12.4 内容工作台一致性测试

- 修改封面图 URL 后保存，再次读取必须返回新值
- 清空封面图、修改摘要、修改可见性、修改分类标签后，数据库与接口读取一致
- 保存属性后，页面所有相关区域显示最新值，不回跳旧值
- 列表页正确展示封面、状态、可见性、变现状态、更新时间
- 编辑后返回列表，列表展示与详情一致

### 12.5 Git / Preview 测试

- 至少一类 provider 完整打通
- branch push 触发 preview
- preview URL 权限和过期策略正确
- branch / commit / preview URL 可追溯

### 12.6 编辑协作测试

- 四类编辑界面至少各有一条保存回源链路
- client reviewer 无编辑权但可查看 preview
- creator / editor / reviewer 权限差异可验证

---

## 13. 非目标

本稿仅有一项明确首发非目标：

- **自建 Git server 首发**：Git server 还包含鉴权、组织、SSH/HTTP 协议、hooks、Web UI 和长期运维成本；首版按"第三方 Provider 优先"定稿（GitHub / Gitea / GitLab 绑定 + webhook + preview），自建 Git server 作为后续备选。

以下各项均为**正式目标**，不是非目标，编码顺序由实施方决定：

- Hugo 高兼容性（以主流 Hugo 主题可运行为验收基线，逐步消除差距）
- 任意第三方 Hugo 主题的可视化编辑适配
- 完整访问策略 DSL（含任意布尔组合模式，当前首版固定 9 项 mode 枚举是起点，不是终态）
- 资源管线全量支持（ESBuild/Sass；资源管线各项能力均有实施路径，当前降级是过渡状态，不是最终边界）

---

## 14. 主要风险与规避

| 风险 | 规避 |
|------|------|
| Hugo 兼容增强侵入访问控制 | 坚持 blur/full 双产物 + manifest + router 判定 |
| Git 范围失控 | 首版只做 provider integration，不做 embedded Git server |
| Visual Editor 主题适配工作量低估 | 以 fixture 测试矩阵（4 类主题）建立可量化的兼容验收基线；按主题类型分阶段交付，不承诺一次性全覆盖 |
| 能力判断继续散落 | 坚持 capability + quota + access policy 三层分治 |
| 模板函数"缺一个补一个"的被动模式 | 按本规格完整清单一次性补齐，建立 fixture 测试作为持续回归 |
| resources stub 低估实际需求 | 在文档和测试中明确标注每项资源能力的边界和降级行为 |
