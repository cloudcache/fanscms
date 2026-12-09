# 主题兜底架构设计 v1（Theme Fallback Architecture）

**状态**：P0 待实现
**关联**：`internal/build/content_exporter.go`、`internal/build/`、`themes/`、`creator/contents/edit`

---

## 0. 摘要

CMS 当前的导出器只把数据库内容写成 Hugo 兼容的 markdown，**完全依赖主题自身有完备的 layout / partial / i18n 字典**。一旦主题缺失常用结构（无 `index.html`、无 `_default/list.html`、无 footer partial、无英文 i18n 字典），构建出的站点就会出现首页空白、列表 404、页脚缺失、菜单无效等问题。

本设计提出 **「CMS 主控外壳 + 运行期降级 + HTML 后处理兜底」** 的三层防御：
1. CMS 自带完整外壳（baseof / list / single / home / partials / CSS）
2. 运行期通过 `templates.Exists` 4 级降级链优先调用主题，主题缺失时落到 CMS 自带
3. Hugo build 完成后用 HTML 后处理器扫描产物，注入信用条 / 多语言提示等强制项

**核心口诀**：CMS 拥有外壳的所有权，主题有就借主题的，主题没有就 CMS 自己出。永远兜底，永不依赖。

---

## 1. 背景与问题

### 1.1 现实约束

- 平台支持创作者从主题市场导入第三方 Hugo 主题，**主题形态完全不可控**：
  - 有的把 `<head>` 写在 `_default/baseof.html` 里，没有 `partials/head.html`
  - 有的用 `partials/site-header.html` 而不是 `header.html`
  - 有的根本不分 partial，整个页面写在一个文件里
  - 有的没有 footer partial，或 footer 嵌在 baseof 末尾
- 任何「主题必须提供 partial X」的硬契约都会被现实击破
- 创作者只关心写 post / page，**不感知** Hugo 的 section `_index.md`、taxonomy term `_index.md`、`Site.Menus.main`、`i18n/*.toml` 这些结构性要求

### 1.2 当前失败模式（构建产物级别）

| 现象 | 根因 |
|---|---|
| 切主题就空白 / 404 | 主题不写 `_default/list.html`，CMS 也没注入兜底 |
| 首页空白 | 主题没 `index.html`，Hugo 用内置最丑模板 |
| 顶部菜单空 | `tc.Navigation` 未设置时 CMS 不写 `config.yaml.menus.main`，主题 range 空 |
| 分类页 404 | 缺 `content/categories/<slug>/_index.md` term 索引 |
| 多语言路径 404 | 主题不支持某语言、内容也无该语言翻译 |
| chrome 半中半英 | 主题只有 zh i18n 字典，访客访问 en 时 `{{ i18n }}` 返回空 |
| 页脚没 Powered-by | 主题没 footer，平台底线丢失 |

---

## 2. 设计原则

1. **零配置默认**：创作者不感知 Hugo 内部结构，纯写作
2. **主题可换不破坏**：切换主题不需重新生产内容，最差降级到 CMS 兜底外壳
3. **不依赖主题命名约定**：通过 `templates.Exists` 运行期探测，而不是规定主题必须叫 `header.html`
4. **失败前置可见**：构建前/后能看到「主题不支持但站点声明了」的差集
5. **逐级演进**：每层独立可用，删掉上层降级到下层，不死页

---

## 3. 架构总览（4 层）

```
┌──────────────────────────────────────────────────────┐
│ Layer 4  HTML 后处理器（rescue layer）                │
│   - 扫描 public/*.html                               │
│   - 注入信用条 / 多语言降级提示 / 极端兜底             │
├──────────────────────────────────────────────────────┤
│ Layer 3  多语言降级                                   │
│   - i18n 字典合并（CMS 兜底 ∪ 主题）                  │
│   - 缺翻译 → 自动 stub 落地页                         │
│   - 主题不支持当前语言 → chrome notice 提示条          │
├──────────────────────────────────────────────────────┤
│ Layer 2  CMS 主控外壳（运行期 4 级降级）              │
│   - 自带 baseof / list / single / home / partials    │
│   - templates.Exists 优先用主题，缺失退到 cms-*       │
│   - 内置 cms-shell.css 极简样式表                    │
├──────────────────────────────────────────────────────┤
│ Layer 1  内容/配置 通用补全（exporter 侧）            │
│   - section _index.md / taxonomy term _index.md      │
│   - menus.main 自动构造                               │
│   - front matter alias / layout 字段写入             │
└──────────────────────────────────────────────────────┘
```

任意上层不存在 → 自动降级到下层。**任何主题都能跑通**，越完整的主题视觉越融合。

---

## 4. Layer 1：内容/配置通用补全

实现位置：`internal/build/content_exporter.go`

### 4.1 Section `_index.md` 自动生成

扫描所有内容按 `type` / 路径分组，为每个 section 自动写一个 `_index.md`：

```yaml
# content/posts/_index.md（自动生成）
---
title: "全部文章"
type: section
---
```

策略：
- 默认 section：`posts`、`articles`、`pages`（来自 `Content.Type`）
- 主题已存在同路径 `_index.md` → 跳过（避免覆盖主题手写）
- title 取 i18n key（多语言站点为每语言写一份）

### 4.2 Taxonomy term `_index.md`

每个 category / tag 写：

```yaml
# content/categories/<slug>/_index.md
---
title: "{{ category.name }}"
type: category
---
```

→ 解决「分类页 404」。

### 4.3 多语言菜单兜底（P0 必含）

#### 4.3.1 数据结构

`tc.Navigation` 升级为「menu 名 × 语言」二维 map（仍是 JSON 字符串存储）：

```json
{
  "main": {
    "zh": [
      { "name": "首页",   "url": "/",        "weight": 10, "params": { "i18n_key": "home" } },
      { "name": "博客",   "url": "/posts/",  "weight": 20, "params": { "i18n_key": "posts" } },
      { "name": "关于我", "url": "/about/", "weight": 30 }
    ],
    "en": [
      { "name": "Home",     "url": "/en/",         "weight": 10 },
      { "name": "Blog",     "url": "/en/posts/",   "weight": 20 },
      { "name": "About me", "url": "/en/about/",   "weight": 30 }
    ]
  },
  "footer": {
    "zh": [...],
    "en": [...]
  }
}
```

性质：
- 一级 key = menu 组名（main / footer / sidebar），主题用 `.Site.Menus.<name>` 取
- 二级 key = 语言代码（必须在 `tenants.languages` 声明范围内）
- 三级 = 菜单项数组
- 每语言菜单**完全独立**：可以不同条目数 / URL / 顺序
- `params.i18n_key` 作为 label 兜底翻译（单语言菜单跨语言渲染时用）

#### 4.3.2 三态语义（多层）

```
tc.Navigation = NULL / ""              → 全部 menu 自动构造（所有语言）
tc.Navigation = "{}"                    → 同上
tc.Navigation.main 不存在               → main 自动构造（所有语言）
tc.Navigation.main = {}                 → main 显式空（所有语言无 main 菜单）
tc.Navigation.main.<lang> 不存在        → 走 §4.3.3 fallback chain
tc.Navigation.main.<lang> = []          → 该语言显式无 main 菜单
tc.Navigation.main.<lang> = [...]       → 用之
```

#### 4.3.3 单语言降级链（fallback chain）

某语言 `<lang>` 的 main 配置不存在时：

```
1. 若 main.<default_lang> 存在 → 使用之（labels 用默认语言文字 + i18n_key 翻译兜底）
2. 否则若 main 中任意语言存在  → 使用 weight 最小（或字典序首个）
3. 否则                         → 调用 autoConstructMenu(<lang>)
```

#### 4.3.4 自动构造（按语言）

```go
func autoConstructMenu(lang string, langPrefix string, cats []CategoryMeta) []map[string]any {
    main := []map[string]any{
        {"name": tr("home", lang),  "url": langPrefix + "/",
         "weight": 10, "params": map[string]any{"i18n_key": "home"}},
        {"name": tr("posts", lang), "url": langPrefix + "/posts/",
         "weight": 20, "params": map[string]any{"i18n_key": "posts"}},
    }
    if len(cats) > 0 {
        main = append(main, map[string]any{
            "name": tr("categories", lang), "url": langPrefix + "/categories/",
            "weight": 30, "params": map[string]any{"i18n_key": "categories"},
        })
    }
    return main
}

// langPrefix 由 tenant 的多语言策略决定：
//   subpath:                     "/zh"  "/en"
//   subdomain:                   ""     ""    （主域名分流）
//   default-no-prefix + others:  ""(默认) "/en"
```

`tr(key, lang)` 从 CMS 兜底 i18n 字典取译文（home/posts/categories 等基础 key 全语言齐备）。

#### 4.3.5 输出到 Hugo config

按 Hugo 多语言原生格式写：

```yaml
languages:
  zh:
    languageName: 中文
    weight: 1
    menus:
      main:
        - name: 首页
          url: /
          weight: 10
          params:
            i18n_key: home
        - name: 博客
          url: /posts/
          weight: 20
  en:
    languageName: English
    weight: 2
    menus:
      main:
        - name: Home
          url: /en/
          weight: 10
        - name: Blog
          url: /en/posts/
          weight: 20
```

主题模板 `{{ range .Site.Menus.main }}` 自动按当前语言取菜单。

#### 4.3.6 buildMenus 实现（多语言版）

```go
type NavConfig map[string]map[string][]NavItem  // menuName → lang → items

func buildAllMenus(tc *render.TenantBuildConfig, cats []CategoryMeta,
                  siteLangs []string, defaultLang string,
                  langPrefix func(string) string) map[string]map[string][]map[string]any {

    // langCode → menuName → []items
    out := make(map[string]map[string][]map[string]any)
    for _, lang := range siteLangs {
        out[lang] = map[string][]map[string]any{}
    }

    cfg := parseNavigation(tc.Navigation)  // 解析失败时 cfg = nil

    // 标准 menu 名集合（main 必出，其他按需）
    knownMenus := []string{"main"}
    if cfg != nil {
        for name := range cfg {
            if !contains(knownMenus, name) { knownMenus = append(knownMenus, name) }
        }
    }

    for _, menuName := range knownMenus {
        perLang, hasMenu := getMenuConfig(cfg, menuName)

        for _, lang := range siteLangs {
            // 三态判断
            switch state := menuStateFor(hasMenu, perLang, lang); state {
            case stateExplicitItems:
                out[lang][menuName] = perLang[lang]
            case stateExplicitEmpty:
                // 显式空，不写入 out[lang][menuName]
            case stateMissing:
                // fallback chain
                if items := fallbackFromOtherLang(perLang, lang, defaultLang); items != nil {
                    out[lang][menuName] = items
                } else if menuName == "main" {
                    out[lang][menuName] = autoConstructMenu(lang, langPrefix(lang), cats)
                }
                // 其他 menu 缺失则不自动构造
            }
        }
    }
    return out
}
```

#### 4.3.7 互校验（per-language）

```go
for lang, menus := range perLangMenus {
    for menuName, items := range menus {
        for _, item := range items {
            if isExternal(item.URL) { continue }
            kind := guessKind(item.URL)
            if !canRender(layouts, kind) {
                severity := "warning"  // 创作者菜单一律 warning
                if isAutoGenerated(menuName, lang) { severity = "error" }
                diags = append(diags, Diagnostic{
                    Severity: severity,
                    Code:     "menu_unreachable",
                    Message:  fmt.Sprintf("[%s/%s] 菜单项 %q (%s) 无 layout 渲染",
                        menuName, lang, item.Name, item.URL),
                })
            }
        }
    }
}
```

#### 4.3.8 旧结构迁移

老租户 `tc.Navigation` 是单数组：

```json
[{"name":"首页","url":"/"}, {"name":"博客","url":"/posts/"}]
```

迁移为：

```json
{"main": {"zh": [{"name":"首页","url":"/"}, {"name":"博客","url":"/posts/"}]}}
```

迁移点：
- DB migration 一次性脚本：扫所有 `tc.Navigation`，检测格式（首字符 `[` → legacy）
- 运行时兜底：parseNavigation 时检测到 legacy 格式自动 upgrade（优先级低于 DB 显式 migration）

```go
func migrateLegacyNavigation(raw, primaryLang string) string {
    s := strings.TrimSpace(raw)
    if !strings.HasPrefix(s, "[") { return raw }
    var legacy []any
    if json.Unmarshal([]byte(s), &legacy) != nil { return raw }
    upgraded := map[string]any{
        "main": map[string]any{primaryLang: legacy},
    }
    out, _ := json.Marshal(upgraded)
    return string(out)
}
```

#### 4.3.9 编辑器 UI（settings/navigation）

```
┌─ 导航菜单 ────────────────────────────────────────┐
│ 站点语言: zh / en                                  │
│ ┌─[ zh ]─[ en ]──────────────────────────────────┐│
│ │            [复制 zh → en]                       ││
│ │                                                  ││
│ │ ▼ 主菜单 (main)                                 ││
│ │   模式: ◉ 自定义  ○ 自动  ○ 不显示             ││
│ │   ┌───────────────────────────────────────┐   ││
│ │   │ 名称: [首页]  URL: [/]                  │   ││
│ │   │ i18n key: [home ▾]              [↑↓ ✕] │   ││
│ │   └───────────────────────────────────────┘   ││
│ │   [+ 添加菜单项]                                ││
│ │                                                  ││
│ │ ▷ 页脚菜单 (footer) [+ 启用]                    ││
│ └─────────────────────────────────────────────────┘│
│ [保存]                                             │
└────────────────────────────────────────────────────┘
```

「复制 zh → en」一键克隆，URL 按 langPrefix 自动改写。i18n key 下拉来自 CMS 兜底字典 ∪ 主题契约 declared_keys。

### 4.4 Front matter alias

每篇 page 的 front matter 同时写多个 alias（让主题用哪个字段都拿得到）：

| 字段 | alias |
|---|---|
| `image` | `cover.image`、`featured_image` |
| `description` | `summary`、`excerpt` |
| `author`（object） | `author.name`（string 兼容） |

### 4.5 Layout 字段贯通（编辑器 → DB → front matter）

**新增 `Content.Layout` 与 `Content.MetaJSON` 字段**（数据库变更见 §8）。

写入逻辑：

```go
fm := map[string]any{
    "title": c.Title, "slug": slug, "type": c.Type,
    "draft": c.Status != "published",
}
if c.Layout != "" {
    fm["layout"] = c.Layout    // 让 Hugo 找 layouts/<type>/<layout>.html
}
if c.MetaJSON != "" {
    var meta map[string]any
    if json.Unmarshal([]byte(c.MetaJSON), &meta) == nil {
        for k, v := range meta {
            if !isReservedFrontMatterKey(k) {
                fm[k] = v
            }
        }
    }
}
```

`isReservedFrontMatterKey` 黑名单：`title / slug / type / draft / date / layout / categories / tags / aliases / url`，避免主题字段污染系统字段。

---

## 5. Layer 2：CMS 主控外壳

### 5.1 CMS 自带的 fallback bundle

新建：

```
pkg/build/fallback_layouts/
  _default/
    baseof.html         # 通用外壳（4 级降级链）
    list.html           # define main only
    single.html
    taxonomy.html
    term.html
    lang-fallback.html  # 缺翻译落地页（Layer 3 用）
  index.html            # 兜底首页
  404.html

pkg/build/fallback_partials/
  cms-head.html
  cms-header.html
  cms-footer.html
  cms-footer-credit.html
  cms-social-links.html
  cms-social-icon.html      # 内联 SVG，按 platform 分发
  cms-menu-name.html        # i18n_key 处理
  cms-chrome-notice.html    # 多语言降级提示条
  cms-pagination.html

pkg/build/fallback_static/
  cms-shell.css             # < 4KB minified
```

全部用 `embed.FS` 编译进 Go 二进制，构建期解压到 `<workDir>/layouts/`、`<workDir>/static/`。

### 5.2 注入策略：仅缺失时注入

```go
func InjectFallbackBundle(workDir, themeDir string) error {
    themeLayouts := scanThemeLayouts(themeDir)

    // layouts：仅当主题没有等价 layout 时注入
    for _, fb := range fallbackLayouts {
        if themeProvidesLayoutFor(themeLayouts, fb.Kind) {
            continue
        }
        copyEmbedded(fb.Path, filepath.Join(workDir, "layouts", fb.Path))
    }

    // partials：cms-* 前缀，始终注入（不会与主题冲突）
    for _, p := range fallbackPartials {
        copyEmbedded(p.Path, filepath.Join(workDir, "layouts", "partials", p.Path))
    }

    // CSS：始终注入到 static/css/
    copyEmbedded("cms-shell.css", filepath.Join(workDir, "static", "css", "cms-shell.css"))
    return nil
}

func themeProvidesLayoutFor(themeLayouts map[string]bool, kind string) bool {
    switch kind {
    case "list":
        return themeLayouts["_default/list.html"] || themeLayouts["_default/section.html"]
    case "single":
        return themeLayouts["_default/single.html"] ||
               themeLayouts["page/single.html"] || themeLayouts["post/single.html"]
    case "taxonomy":
        return themeLayouts["_default/taxonomy.html"] || themeLayouts["_default/list.html"]
    case "term":
        return themeLayouts["_default/term.html"] || themeLayouts["_default/list.html"]
    case "home":
        return themeLayouts["index.html"] || themeLayouts["_default/home.html"]
    case "baseof":
        return themeLayouts["_default/baseof.html"]
    }
    return false
}
```

### 5.3 4 级降级链（baseof 内部）

CMS 自带的 `_default/baseof.html` 关键片段：

```go
<!DOCTYPE html>
<html lang="{{ with .Site.Language }}{{ .Lang }}{{ else }}zh{{ end }}">
<head>
{{- /* HEAD：主题 head.html → site-head.html → cms-head.html */ -}}
{{- if templates.Exists "partials/head.html" -}}
  {{- partial "head.html" . -}}
{{- else if templates.Exists "partials/site-head.html" -}}
  {{- partial "site-head.html" . -}}
{{- else -}}
  {{- partial "cms-head.html" . -}}
{{- end -}}
</head>

<body class="cms-shell">

{{- /* HEADER：4 级降级 */ -}}
{{- if templates.Exists "partials/header.html" -}}
  {{- partial "header.html" . -}}
{{- else if templates.Exists "partials/site-header.html" -}}
  {{- partial "site-header.html" . -}}
{{- else if templates.Exists "partials/nav.html" -}}
  {{- partial "nav.html" . -}}
{{- else -}}
  {{- partial "cms-header.html" . -}}
{{- end -}}

{{/* 多语言提示条 — Layer 3，主题无感知 */}}
{{- partial "cms-chrome-notice.html" . -}}

<main class="cms-main">
  {{ block "main" . }}{{ end }}
</main>

{{- /* FOOTER */ -}}
{{- if templates.Exists "partials/footer.html" -}}
  {{- partial "footer.html" . -}}
{{- else if templates.Exists "partials/site-footer.html" -}}
  {{- partial "site-footer.html" . -}}
{{- else -}}
  {{- partial "cms-footer.html" . -}}
{{- end -}}

{{/* 信用条永远渲染（如未被关闭） */}}
{{- partial "cms-footer-credit.html" . -}}

</body>
</html>
```

**关键点**：
- `templates.Exists` 是 Hugo 原生函数，运行期 boolean 检查，零额外构建步骤
- 多种命名都能命中（`header.html` / `site-header.html` / `nav.html`）
- CMS 兜底 `cms-*` partial **始终存在**，作为最终兜底
- 主题如果有自己的 `_default/baseof.html` → Hugo 优先用主题的 → CMS baseof 不被采用 → 多语言提示条/信用条只能靠 Layer 4 注入

### 5.4 三件兜底必须一起做（互校验）

home / list / menu 三者构成访客的「内容发现闭环」：

```
访客进入 → home → menu → list → single
            ↑       │       │
            └───────┴───────┘  互相必须可达
```

任何一环缺：

- **缺 menu**：list 兜底了也找不到入口（== 死页）
- **缺 home**：根 URL 直接 404（== 站点死）
- **缺 list**：menu 指向 `/posts/` → Hugo 退到内置 → 给个空 section 没意义

互校验逻辑（构建期）：

```go
func validateFallbackTriad(workDir, themeDir string, menus map[string][]MenuEntry) error {
    layouts := allLayouts(workDir, themeDir)
    for _, e := range menus["main"] {
        kind := guessKind(e.URL)  // home/section/taxonomy/single
        if !canRender(layouts, kind) {
            return fmt.Errorf("menu %q (%s) → %s 无 layout 可渲染", e.Name, e.URL, kind)
        }
    }
    return nil
}
```

任一环缺，构建中止，避免「补了你看不到」。

### 5.5 关键 partial 实现

**`cms-head.html`**：完整 `<head>`（meta / OG / favicon / cms-shell.css / 主题 CSS / customCSS / RSS / hreflang）

**`cms-header.html`**：

```go
<header class="cms-header">
  <div class="cms-header-inner">
    <a href="/" class="cms-logo">
      {{- with .Site.Params.logo -}}
        <img src="{{ . }}" alt="{{ $.Site.Title }}" />
      {{- else -}}
        {{ .Site.Title }}
      {{- end -}}
    </a>
    <nav class="cms-nav" aria-label="primary">
      {{- range .Site.Menus.main -}}
        <a href="{{ .URL }}">{{ partial "cms-menu-name.html" . }}</a>
      {{- end -}}
    </nav>
  </div>
</header>
```

**`cms-footer.html`**：站点描述 + 社交链接 + 二级菜单（footer menu）

**`cms-footer-credit.html`**（信用条 — 永远渲染）：

```go
{{- if not .Site.Params.cms_hide_credit -}}
<div class="cms-credit">
  <span>{{ .Site.Title }} · Powered by
    <a href="{{ .Site.Data.platform.platform_url | default "/" }}" rel="noopener">
      {{ .Site.Data.platform.platform_name | default "CMS" }}
    </a>
  </span>
</div>
{{- end -}}
```

P0 阶段 `cms_hide_credit` 始终为 false（信用条始终显示），套餐门控放到 P1。

**`cms-social-links.html`**：

```go
{{- $s := .Site.Params.social -}}
{{- if $s -}}
<ul class="cms-social" aria-label="social links">
  {{- range $platform, $url := $s -}}
    {{- if $url -}}
    <li>
      <a href="{{ $url }}" rel="noopener" aria-label="{{ $platform }}">
        {{- partial "cms-social-icon.html" $platform -}}
      </a>
    </li>
    {{- end -}}
  {{- end -}}
</ul>
{{- end -}}
```

社交图标用纯 SVG 内联（无字体下载），覆盖 ~12 个主流平台：twitter / x / github / linkedin / mastodon / youtube / instagram / facebook / weibo / bilibili / zhihu / rss。

### 5.6 cms-shell.css（极简样式）

目标 < 4KB minified，参考 §10.1 完整代码。要点：

- 0 字体下载（system stack）
- 0 第三方依赖
- 自动 dark mode（`prefers-color-scheme`）
- 所有类名 `cms-*` / `cms-fb-*` 命名空间，避免与主题冲突
- 颜色直接写值（P0 不引入 CSS 变量 token，留给 P1+）

---

## 6. Layer 3：多语言降级

### 6.1 三件事一起做

```
A. 主题 i18n 字典缺失 → CMS 兜底字典补缺
B. 文章某语言缺翻译 → 自动生成兜底 stub 落地页
C. 主题不支持某语言 → 顶部 chrome-notice 提示条
```

### 6.2 i18n 字典合并

```
pkg/build/fallback_i18n/
  zh.toml    # CMS 兜底中文字典 ~50 个 UI key
  en.toml    # 英文
  ja.toml / ko.toml / es.toml / fr.toml / de.toml / ru.toml
```

每个文件覆盖统一 key 集（home / posts / categories / tags / read_more / search / loading / error / lang_fallback_title / chrome_partial_translation_notice / …）。

合并策略：

```go
func mergeI18n(workDir, themeDir string, siteLangs []string) error {
    for _, lang := range siteLangs {
        merged := map[string]any{}
        applyTOML(merged, embeddedI18n[lang])             // CMS 兜底（最低优先级）
        if themeFile := filepath.Join(themeDir, "i18n", lang+".toml"); existsFile(themeFile) {
            applyTOMLFile(merged, themeFile)              // 主题覆盖（最高优先级）
        }
        writeTOML(filepath.Join(workDir, "i18n", lang+".toml"), merged)
    }
    return nil
}
```

P0 仅覆盖 zh / en，其余语言 P1 增加。

### 6.3 缺翻译 stub 生成

对每篇内容 × 站点声明的每种语言：

```go
for _, c := range opts.Contents {
    for _, lang := range siteLangs {
        if _, ok := c.Translations[lang]; ok {
            writeContentForLang(c, lang)        // 正常导出
            continue
        }
        if _, ok := c.Translations[c.PrimaryLang]; ok {
            writeLangFallbackStub(c, lang, c.PrimaryLang)  // 写兜底 stub
        }
    }
}
```

兜底 stub front matter：

```yaml
---
title: "About"
type: lang-fallback
layout: lang-fallback
sitemap: { disable: true }
robots: "noindex,follow"
cms_fallback:
  reason: "translation_missing"
  available_in: ["zh"]
  canonical_url: "/posts/about/"
  canonical_lang: "zh"
---
```

### 6.4 lang-fallback layout（CMS 自带）

```go
{{ define "main" }}
<section class="cms-lang-fb">
  <div class="cms-lang-fb-icon">🌐</div>
  <h1>{{ i18n "lang_fallback_title" }}</h1>
  <p>{{ i18n "lang_fallback_body" }}</p>
  <div class="cms-lang-fb-options">
    {{ range .Params.cms_fallback.available_in }}
    <a class="cms-lang-fb-btn" href="{{ $.Params.cms_fallback.canonical_url }}">
      {{ i18n (printf "lang_%s" .) | default . }} →
    </a>
    {{ end }}
  </div>
</section>
{{ end }}
```

### 6.5 chrome-notice 顶部提示条

构建期算「站点声明语言 ∖ 主题原生支持语言」差集，写入 `data/cms_runtime.json`：

```json
{
  "partial_chrome_langs": ["en", "ja"],
  "fallback_layouts_used": ["index", "list"],
  "version": "1.0"
}
```

`cms-chrome-notice.html` 仅在当前语言命中差集时渲染：

```go
{{- $rt := .Site.Data.cms_runtime -}}
{{- $cur := .Site.Language.Lang -}}
{{- if and $rt (in $rt.partial_chrome_langs $cur) -}}
<div class="cms-chrome-notice" role="status">
  <span>ℹ {{ i18n "chrome_partial_translation_notice" }}</span>
  <button onclick="this.parentElement.remove()" aria-label="dismiss">×</button>
</div>
{{- end -}}
```

主题完整支持当前语言时不渲染。

---

## 7. Layer 4：HTML 后处理器

### 7.1 为什么需要

主题如果用了**自己的 baseof.html**，Hugo 不会用 CMS 的 baseof，那么 CMS 的 chrome-notice / footer-credit 就没机会渲染。Layer 4 是最后的兜底。

### 7.2 实现位置

`internal/build/postprocess.go`，Hugo build 完成后、上传 CDN/部署之前。

### 7.3 处理流程

```go
type PostProcessor struct {
    insertCredit  bool   // 永远 true（P0）
    insertNotice  bool   // 多语言降级时 true
    creditHTML    []byte
    noticeHTML    []byte
    chromeLangs   map[string]bool
}

func (p *PostProcessor) Process(htmlPath string) error {
    raw, err := os.ReadFile(htmlPath)
    if err != nil { return err }

    changed := false

    // 信用条：每个 HTML 都有，已存在不重复注入
    if p.insertCredit && !bytes.Contains(raw, []byte("cms-credit")) {
        raw = injectBefore(raw, []byte("</body>"), p.creditHTML)
        changed = true
    }

    // chrome-notice：仅当当前页面语言在 chromeLangs 中
    if p.insertNotice && !bytes.Contains(raw, []byte("cms-chrome-notice")) {
        if lang := detectPageLang(raw); p.chromeLangs[lang] {
            raw = injectAfterBodyTag(raw, p.noticeHTML)
            changed = true
        }
    }

    if changed {
        return os.WriteFile(htmlPath, raw, 0644)
    }
    return nil
}
```

### 7.4 性能

- 1000 篇文章 × 单文件 ~50KB → 总扫描 ~50MB → 内存正则处理 < 2 秒
- 大型站点用 `runtime.NumCPU()` worker pool 并发处理
- 已经在 build pipeline 内，无额外部署成本

### 7.5 注入工具函数

```go
// 在 </body> 之前插入
func injectBefore(raw, marker, payload []byte) []byte {
    idx := bytes.LastIndex(raw, marker)
    if idx < 0 { return raw }
    out := make([]byte, 0, len(raw)+len(payload))
    out = append(out, raw[:idx]...)
    out = append(out, payload...)
    out = append(out, raw[idx:]...)
    return out
}

// 在 <body...> 之后插入
func injectAfterBodyTag(raw, payload []byte) []byte {
    bodyStart := bytes.Index(raw, []byte("<body"))
    if bodyStart < 0 { return raw }
    closeIdx := bytes.IndexByte(raw[bodyStart:], '>')
    if closeIdx < 0 { return raw }
    insertAt := bodyStart + closeIdx + 1
    out := make([]byte, 0, len(raw)+len(payload))
    out = append(out, raw[:insertAt]...)
    out = append(out, payload...)
    out = append(out, raw[insertAt:]...)
    return out
}

func detectPageLang(raw []byte) string {
    // 简单正则匹配 <html lang="..">
    re := regexp.MustCompile(`<html[^>]*\blang=["']([^"']+)["']`)
    if m := re.FindSubmatch(raw); len(m) > 1 {
        return string(m[1])
    }
    return ""
}
```

---

## 8. 数据库变更

### 8.1 新增字段

```sql
-- contents 表
ALTER TABLE contents
  ADD COLUMN layout VARCHAR(64) NULL DEFAULT NULL COMMENT 'Hugo front matter layout',
  ADD COLUMN meta_json TEXT NULL DEFAULT NULL COMMENT '主题特定 front matter (JSON)';

-- tenants 表（多语言数组）
ALTER TABLE tenants
  ADD COLUMN languages JSON NULL DEFAULT NULL COMMENT '站点声明的语言列表 ["zh","en"]';

-- build_jobs 表（诊断报告）
ALTER TABLE build_jobs
  ADD COLUMN diagnostics_json TEXT NULL DEFAULT NULL COMMENT '构建诊断（兜底、空白页、缺翻译统计）';

-- themes 表（契约缓存）— 可选，先不加
-- ALTER TABLE themes ADD COLUMN contract_json TEXT NULL DEFAULT NULL;
```

### 8.2 新建表

```sql
-- 跟踪自动生成的兜底 stub（多语言）
CREATE TABLE auto_generated_pages (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  tenant_id BIGINT NOT NULL,
  reason ENUM('lang_fallback') NOT NULL,
  slug VARCHAR(255) NOT NULL,
  language VARCHAR(16) NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_tenant_reason (tenant_id, reason),
  INDEX idx_slug_lang (slug, language)
);
```

→ 后续创作者真实化（手写翻译）时检测此表并标记成正式内容。

### 8.3 兼容性

- 所有新增字段 NULL 默认；老数据零迁移成本
- 老租户 `tenants.language` 单值字段保留，新 `languages` 数组为空时回退到单值
- `Content.Layout` / `Content.MetaJSON` 为空时退化为当前导出行为

---

## 9. API 增量

```
PUT  /creator/contents/:id              → 接收 layout / meta_json 字段
GET  /creator/themes/active/contract    → P1 — 当前主题契约（编辑器侧栏字段渲染用）
POST /creator/themes/preview-switch     → P1 — 切主题前预检
```

P0 仅必须 `PUT /creator/contents/:id` 增加两个字段。

---

## 10. CSS 与社交图标

### 10.1 cms-shell.css 完整代码

```css
:root {
  --cms-primary: #2563eb;
  --cms-bg: #ffffff;
  --cms-text: #111827;
  --cms-text-muted: #6b7280;
  --cms-border: #e5e7eb;
  --cms-radius: 8px;
  --cms-max-w: 1200px;
  --cms-font: system-ui, -apple-system, "Segoe UI", Roboto, sans-serif;
}
@media (prefers-color-scheme: dark) {
  :root {
    --cms-bg: #0f172a;
    --cms-text: #e5e7eb;
    --cms-text-muted: #94a3b8;
    --cms-border: #1e293b;
  }
}
body.cms-shell { margin: 0; font-family: var(--cms-font); color: var(--cms-text);
  background: var(--cms-bg); line-height: 1.6; }

/* Header */
.cms-header { border-bottom: 1px solid var(--cms-border); padding: 1rem; }
.cms-header-inner { max-width: var(--cms-max-w); margin: 0 auto; display: flex;
  align-items: center; gap: 1.5rem; }
.cms-logo { font-weight: 600; color: inherit; text-decoration: none; }
.cms-logo img { height: 32px; vertical-align: middle; }
.cms-nav { margin-left: auto; display: flex; gap: 1.25rem; flex-wrap: wrap; }
.cms-nav a { color: var(--cms-text-muted); text-decoration: none; font-size: .9375rem; }
.cms-nav a:hover { color: var(--cms-primary); }

.cms-main { min-height: 60vh; }

/* List grid */
.cms-fb-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
  gap: 1.5rem; max-width: var(--cms-max-w); margin: 2rem auto; padding: 0 1rem; }
.cms-fb-card { padding: 1.25rem; border: 1px solid var(--cms-border);
  border-radius: var(--cms-radius); transition: box-shadow .15s; }
.cms-fb-card:hover { box-shadow: 0 4px 16px rgba(0,0,0,.06); }
.cms-fb-card a { color: inherit; text-decoration: none; display: block; }
.cms-fb-card img { width: 100%; aspect-ratio: 16/9; object-fit: cover;
  border-radius: calc(var(--cms-radius) - 2px); margin-bottom: .75rem; }
.cms-fb-card h3 { margin: 0 0 .5rem; font-size: 1.0625rem; }
.cms-fb-card p { color: var(--cms-text-muted); font-size: .9375rem; margin: 0 0 .5rem; }
.cms-fb-meta { color: var(--cms-text-muted); font-size: .8125rem; }

/* Single */
.cms-fb-single { max-width: 720px; margin: 2rem auto; padding: 0 1rem; }
.cms-fb-single h1 { font-size: 2rem; line-height: 1.2; margin: 0 0 .5rem; }

/* Home hero */
.cms-fb-hero { max-width: var(--cms-max-w); margin: 3rem auto 2rem; padding: 0 1rem;
  text-align: center; }
.cms-fb-hero h1 { font-size: 2.25rem; margin: 0 0 .5rem; }
.cms-fb-tagline { color: var(--cms-text-muted); font-size: 1.125rem; }
.cms-fb-section { max-width: var(--cms-max-w); margin: 2rem auto; padding: 0 1rem; }
.cms-fb-section-title { font-size: 1.25rem; margin-bottom: 1rem; }
.cms-fb-tag-cloud { list-style: none; padding: 0; display: flex; flex-wrap: wrap; gap: .5rem; }
.cms-fb-tag-cloud a { padding: .375rem .75rem; border: 1px solid var(--cms-border);
  border-radius: 999px; color: inherit; text-decoration: none; font-size: .875rem; }
.cms-fb-tag-cloud a:hover { border-color: var(--cms-primary); color: var(--cms-primary); }

/* Footer */
.cms-footer { border-top: 1px solid var(--cms-border); padding: 2rem 1rem 1rem; margin-top: 3rem; }
.cms-footer-inner { max-width: var(--cms-max-w); margin: 0 auto; }
.cms-footer-desc { color: var(--cms-text-muted); margin: 0 0 1rem; }
.cms-footer-nav { margin-top: 1rem; display: flex; gap: 1.25rem; flex-wrap: wrap; }
.cms-footer-nav a { color: var(--cms-text-muted); text-decoration: none; font-size: .875rem; }

/* Social */
.cms-social { list-style: none; padding: 0; margin: .5rem 0; display: flex; gap: .75rem; flex-wrap: wrap; }
.cms-social a { display: inline-flex; width: 32px; height: 32px; align-items: center;
  justify-content: center; color: var(--cms-text-muted); border: 1px solid var(--cms-border);
  border-radius: 50%; }
.cms-social a:hover { color: var(--cms-primary); border-color: var(--cms-primary); }
.cms-social svg { width: 16px; height: 16px; fill: currentColor; }

/* Credit */
.cms-credit { max-width: var(--cms-max-w); margin: 1.5rem auto 0; padding: 1rem 0 0;
  border-top: 1px solid var(--cms-border); color: var(--cms-text-muted);
  font-size: .8125rem; text-align: center; }
.cms-credit a { color: inherit; text-decoration: underline; }

/* Chrome notice */
.cms-chrome-notice { background: #fef3c7; color: #78350f; padding: .5rem 1rem;
  font-size: .875rem; display: flex; align-items: center; gap: .5rem; }
.cms-chrome-notice button { margin-left: auto; background: none; border: 0;
  cursor: pointer; font-size: 1.25rem; line-height: 1; opacity: .6; }

/* Lang fallback */
.cms-lang-fb { max-width: 480px; margin: 4rem auto; padding: 2rem 1rem; text-align: center; }
.cms-lang-fb-icon { font-size: 3rem; margin-bottom: 1rem; }
.cms-lang-fb h1 { font-size: 1.5rem; margin: 0 0 .75rem; }
.cms-lang-fb-btn { display: inline-block; padding: .625rem 1.25rem;
  border: 1px solid var(--cms-border); border-radius: var(--cms-radius);
  color: inherit; text-decoration: none; margin: .25rem; }
.cms-lang-fb-btn:hover { border-color: var(--cms-primary); color: var(--cms-primary); }
```

### 10.2 社交图标白名单

```
twitter, x, github, linkedin, mastodon, youtube, instagram, facebook,
weibo, bilibili, zhihu, rss
```

每个 ~250 byte 内联 SVG，总 < 3KB。

---

## 11. P0 实现路线（拆 PR）

P0 范围：让任何主题都能跑通，菜单/首页/列表三件兜底，多语言不崩，信用条始终在。

| PR | 范围 | 依赖 | 工期 |
|---|---|---|---|
| **PR-1** | DB migration（layout / meta_json / languages / diagnostics_json / auto_generated_pages） | — | 0.5d |
| **PR-2** | `pkg/build/fallback_*` embed.FS bundle（layouts / partials / css / i18n） | PR-1 | 1d |
| **PR-3** | `internal/build/inject.go` — fallback bundle 注入逻辑 + 主题能力探测 | PR-2 | 1d |
| **PR-4** | `content_exporter.go` — section _index、term _index、**多语言 menus**、front matter alias、layout 字段写入 + legacy navigation 迁移 | PR-3 | 1.5d |
| **PR-5** | 三件互校验（home/list/menu 闭环检查，per-language） | PR-4 | 0.5d |
| **PR-6** | `i18n_merge.go` — i18n 字典合并 + 缺翻译 stub | PR-3 | 1d |
| **PR-7** | `postprocess.go` — HTML 后处理器（信用条 + chrome notice） | PR-3 | 1d |
| **PR-8** | 编辑器 Layout 选择器 + **多语言导航编辑器**（前端 + API） | PR-1 | 2.5d |
| **PR-9** | 端到端集成测试 | 全部 | 1d |

合计 ~10 工作日。**前 7 个 PR 不依赖前端**，可并行推进。

---

## 12. 测试计划

### 12.1 单元测试

| 测试 | 覆盖点 |
|---|---|
| `TestExporter_AutoSectionIndex` | 5 篇 post → 生成 `content/posts/_index.md` |
| `TestExporter_AutoTermIndex` | 3 个 category → 生成 3 个 term `_index.md` |
| `TestExporter_FrontMatterAlias` | image → 同时有 image / cover.image / featured_image |
| `TestExporter_LayoutWritten` | content.layout="landing" → front matter 含 `layout: landing` |
| `TestExporter_MetaJsonReservedFiltered` | meta 含 `title:"x"` → 不写入 |
| `TestMenu_AutoFromCategories_PerLang` | tc.Navigation 空 + 5 个 category + zh/en 站点 → 两语言各自构造，URL 含正确前缀 |
| `TestMenu_RespectExplicit_PerLang` | tc.Navigation.main.zh 配置 → 不被覆盖 |
| `TestMenu_FallbackFromDefaultLang` | main.zh 有、main.en 缺 → en 走 fallback 用 zh 配置 |
| `TestMenu_ExplicitEmpty` | main.zh = [] → 输出 zh menus 不含 main |
| `TestMenu_LegacyMigration` | 旧 `[...]` 格式 → 自动升级到 `{main: {zh: [...]}}` |
| `TestMenu_FooterMenuOptional` | footer 缺失不自动构造，main 缺失才自动构造 |
| `TestMenu_ValidateLangScope` | navigation 含 main.fr 但站点声明只有 zh/en → 校验抛错 |
| `TestInject_SkipExistingLayout` | 主题已有 `_default/list.html` → 不被 CMS 覆盖 |
| `TestInject_AlwaysCmsPartial` | cms-* partial 始终注入 |
| `TestI18n_FallbackMerge` | 主题只有 zh.toml → 输出 en.toml 含 CMS 兜底 ~50 key |
| `TestI18n_ThemeWins` | 主题 en.toml 有 home="Index" → 合并后是 Index 而非 CMS 兜底 |
| `TestLangFallback_StubGeneration` | 内容仅 zh、声明 zh+en → 生成 en stub 含 canonical_url |
| `TestPostprocess_InjectCredit` | HTML 不含 cms-credit → 注入到 `</body>` 前 |
| `TestPostprocess_SkipCredit` | HTML 已含 cms-credit → 不重复注入 |
| `TestPostprocess_ChromeNoticeOnUnsupportedLang` | 主题 supports=[zh] + 页面 lang=en → 注入 notice |
| `TestPostprocess_ChromeNoticeSkipOnSupported` | 主题 supports=[zh,en] + 页面 lang=en → 不注入 |

### 12.2 集成测试（端到端）

| 测试 | 场景 |
|---|---|
| `TestE2E_EmptyTheme` | 主题完全没 layouts → CMS 兜底接管，首页/列表/单篇全部可达 |
| `TestE2E_AllInBaseof` | 主题只有 baseof.html，没有任何 partial → 4 级降级链命中 cms-* |
| `TestE2E_NonStandardPartialNames` | 主题只有 `partials/site-header.html` → 降级链第二级命中 |
| `TestE2E_ThirdPartyTheme` | 导入一个第三方主题（不带 contract）→ 站点完整可访问 |
| `TestE2E_SingleLangThemeMultiLangSite` | hackmd（仅 zh）+ zh+en 内容 → en 路径全部可达，chrome 中文+notice，正文英文 |
| `TestE2E_MissingTranslation` | 文章仅 zh，访问 `/en/posts/foo/` → 渲染 lang-fallback 落地页（noindex） |
| `TestE2E_TriadConsistency` | 删主题 home + list + 不配 navigation → 三件兜底全部生效，端到端可达 |
| `TestE2E_FreePlanShowsCredit` | 任意主题构建 → 每个 HTML 都有 `cms-credit` |

### 12.3 主题矩阵回归

P0 上线后，对平台现有 5 主题（default / blog / hackmd / magazine / platform-docs）+ 一个故意「破损」的 fixture 主题（`themes/fixtures/empty-shell`）跑全套，确保都能渲染：

```
- 首页非 404 + 含「最近文章」
- /posts/ 列表非空
- /categories/<term>/ 可达
- /tags/<term>/ 可达
- 单篇页可达
- 页脚有信用条
- 顶部菜单非空
```

---

## 13. 不在 P0 范围（待 P1+）

明确推迟到下一阶段：

1. **设计 token（CSS 变量化）**：让兜底样式通过 `--cms-*` 变量自动跟随主题色板。P0 用写死的颜色
2. **信用条与套餐能力联动**：付费用户可隐藏 `cms_hide_credit`。P0 始终显示
3. **社交图标格式选择**：内联 SVG vs webfont 的最终决定。P0 直接用 SVG
4. **dark mode 切换器**：用户手动切。P0 仅 `prefers-color-scheme` 自动跟系统
5. **HTML 后处理器 vs partial 的最终边界**：P0 同时使用，后续可能合并到一处
6. **主题契约 schema 完整版**：P0 仅做能力探测，不读 `cms.theme.yaml`。P1 加契约
7. **切主题预检 API**：P0 直接切，layout 不兼容 Hugo 自然退到 default
8. **编辑器主题字段动态表单**：P0 仅暴露 layout 选择器（contract 可选）+ 自定义 JSON 高级模式
9. **菜单项的 i18n_key 下拉选项动态化**：P0 用固定的 ~15 个常用 key 列表；P1 从主题契约的 declared_keys 取
10. **跨语言菜单一致性校验**：P0 不强制 zh/en 菜单项数量相同；P1 可选告警「en 菜单缺 X 项」

---

## 14. 风险与回滚

| 风险 | 缓解 |
|---|---|
| Fallback 注入与主题手写冲突 | 先扫主题已有 layout，存在则不注入；cms-* partial 命名空间不冲突 |
| `templates.Exists` 在某些 Hugo 版本行为差异 | 项目固定 Hugo 0.92+ 已验证；CI 锁定版本 |
| 后处理器误注入到非 HTML 文件 | 仅扫 `*.html`，跳过 sitemap.xml / robots.txt |
| 多语言 stub 污染 sitemap | front matter `sitemap.disable: true` + `robots: noindex` |
| 老租户存量 build 突变 | 上线后分批触发重建（按 tenant 100 个/批），观察构建产物大小 |
| CMS 兜底 CSS 与主题 CSS 冲突 | 严格 `cms-*` 前缀；`!important` 零使用；主题可整体覆盖 |

回滚预案：
- PR-3（注入逻辑）加全局开关 `CMS_FALLBACK_INJECT=true`，默认开
- 出问题可瞬间关闭，回到当前行为
- DB 字段全 NULL，关闭注入后老数据零影响

---

## 15. 决策记录

| 日期 | 决策 | 备注 |
|---|---|---|
| 2026-05-04 | 采用 4 层架构（含 HTML 后处理器） | 用户确认 |
| 2026-05-04 | 三件兜底（home/list/menu）必须一起做 | 用户提出 |
| 2026-05-04 | Layout 字段必须从编辑器贯通到 front matter | 用户提出 |
| 2026-05-04 | 信用条与社交链接是 CMS 主控，不依赖主题合作 | 用户强调 |
| 2026-05-04 | CSS 极简，命名空间 cms-* | 用户强调 |
| 2026-05-04 | 设计 token / 套餐门控信用条 推迟到 P1+ | 用户决定 |
| 2026-05-04 | 多语言菜单结构 P0 必须支持（per-menu × per-lang × items 三层 JSON） | 用户决定 |
| 2026-05-04 | 三态语义（NULL/空对象/数组）应用到每层（菜单组、语言、项） | 同上 |
| 2026-05-04 | 老 `tc.Navigation` 单数组格式自动迁移到 `{main: {<primary>: [...]}}` | 同上 |

---

## 附录 A：关键文件清单

```
新建：
  pkg/build/fallback_layouts/_default/baseof.html
  pkg/build/fallback_layouts/_default/list.html
  pkg/build/fallback_layouts/_default/single.html
  pkg/build/fallback_layouts/_default/taxonomy.html
  pkg/build/fallback_layouts/_default/term.html
  pkg/build/fallback_layouts/_default/lang-fallback.html
  pkg/build/fallback_layouts/index.html
  pkg/build/fallback_layouts/404.html
  pkg/build/fallback_partials/cms-head.html
  pkg/build/fallback_partials/cms-header.html
  pkg/build/fallback_partials/cms-footer.html
  pkg/build/fallback_partials/cms-footer-credit.html
  pkg/build/fallback_partials/cms-social-links.html
  pkg/build/fallback_partials/cms-social-icon.html
  pkg/build/fallback_partials/cms-menu-name.html
  pkg/build/fallback_partials/cms-chrome-notice.html
  pkg/build/fallback_partials/cms-pagination.html
  pkg/build/fallback_static/cms-shell.css
  pkg/build/fallback_i18n/zh.toml
  pkg/build/fallback_i18n/en.toml
  pkg/build/embed.go              (embed.FS 声明)
  internal/build/inject.go        (注入逻辑)
  internal/build/i18n_merge.go    (i18n 合并)
  internal/build/postprocess.go   (HTML 后处理)
  internal/build/triad_check.go   (互校验)
  migrations/01x_theme_fallback.sql

修改：
  internal/build/content_exporter.go    (Layer 1 通用补全 + layout 字段)
  internal/build/executor.go            (调用注入 / 后处理)
  internal/render/types.go              (ContentRecord 扩字段)
  internal/creator/handler.go           (PUT /contents 接收 layout/meta)
  frontend/src/app/creator/contents/[id]/edit/page.tsx  (Layout 选择器)
  frontend/src/types/index.ts           (Content 类型扩字段)

测试：
  internal/build/*_test.go              (单元)
  test/e2e/theme_fallback_test.go       (端到端)
  themes/fixtures/empty-shell/          (破损主题 fixture)
```

## 附录 B：构建流程（最终版）

```
ExportToHugo(opts)
│
├─ 探测主题能力（扫 layouts/ partials/ i18n/）→ ThemeCapabilities
│
├─ Layer 1  内容/配置补全
│   ├─ content/<slug>/index.md  (per content)
│   ├─ content/<section>/_index.md  (auto)
│   ├─ content/categories/<slug>/_index.md  (auto)
│   ├─ content/tags/<slug>/_index.md  (auto)
│   └─ config.yaml  (含 menus.main 兜底)
│
├─ Layer 1.5  Layout 字段贯通
│   └─ Content.Layout / MetaJSON → front matter
│
├─ Layer 2  CMS 主控外壳注入
│   ├─ layouts/_default/{baseof,list,single,taxonomy,term,lang-fallback}.html  (条件注入)
│   ├─ layouts/index.html  (条件注入)
│   ├─ layouts/partials/cms-*.html  (始终注入)
│   └─ static/css/cms-shell.css  (始终注入)
│
├─ Layer 3  多语言降级
│   ├─ i18n/<lang>.toml  (CMS 兜底 ∪ 主题字典)
│   ├─ content/.../{slug}.<lang>.md  (缺翻译 stub)
│   └─ data/cms_runtime.json  (partial_chrome_langs)
│
├─ 互校验（home/list/menu 三件闭环）
│
├─ run hugo build → public/
│
└─ Layer 4  HTML 后处理器
    ├─ 扫描 public/*.html
    ├─ 注入 cms-credit
    └─ 注入 cms-chrome-notice (按页面 lang 判定)
```
