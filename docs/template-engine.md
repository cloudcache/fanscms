# 模板引擎设计文档

> CMS 技术栈: Go + Gin + GORM + MySQL，内容以 Markdown 文件存储于磁盘。

---

## 1. 模板语言对比与选型

### 1.1 Hugo 模板语法 (Go `html/template`)

Hugo 基于 Go 标准库 `html/template`，语法特点:

| 功能 | 语法 | 说明 |
|------|------|------|
| 变量输出 | `{{ .Title }}` | 输出当前上下文的 Title 字段 |
| 条件判断 | `{{ if .Draft }}...{{ end }}` | 条件分支 |
| 循环 | `{{ range .Pages }}...{{ end }}` | 遍历集合 |
| 局部模板 | `{{ partial "header.html" . }}` | 引入 partial |
| 上下文切换 | `{{ with .Author }}...{{ end }}` | 切换 `.` 的指向 |
| 管道 | `{{ .Title \| upper }}` | 管道式函数调用 |
| 模板继承 | `{{ block "main" . }}...{{ end }}` | 定义可覆盖的区块 |

### 1.2 Ghost 模板语法 (Handlebars)

Ghost 基于 Handlebars 模板引擎:

| 功能 | 语法 | 说明 |
|------|------|------|
| 变量输出 | `{{title}}` | 无需 `.` 前缀 |
| 条件判断 | `{{#if featured}}...{{/if}}` | 块级 helper |
| 循环 | `{{#foreach posts}}...{{/foreach}}` | Ghost 自定义迭代器 |
| 局部模板 | `{{> partials/header}}` | partial 引入 |
| HTML 安全输出 | `{{{content}}}` | 三花括号不转义 |

### 1.3 我们的方案: 双引擎架构

采用**配置驱动的双引擎**方案，在 `config.yaml` 中选择模板引擎:

- **默认引擎**: Go `html/template` -- 与 Hugo 100% 语法兼容，性能优异，Go 原生支持
- **可选引擎**: Handlebars (通过 `aymerick/raymond` 库) -- 兼容 Ghost 主题生态

```
┌─────────────────────────────────────────────┐
│              模板引擎调度器                    │
│         TemplateEngineDispatcher             │
├──────────────────┬──────────────────────────┤
│  engine: "go"    │  engine: "handlebars"    │
│                  │                          │
│  html/template   │  aymerick/raymond        │
│  Hugo 兼容        │  Ghost 兼容              │
└──────────────────┴──────────────────────────┘
```

引擎接口定义:

```go
type TemplateEngine interface {
    // LoadTheme 加载主题目录下的所有模板
    LoadTheme(themeDir string) error

    // Render 渲染指定模板，返回 HTML
    Render(templateName string, ctx interface{}) (string, error)

    // RegisterFunc 注册自定义模板函数
    RegisterFunc(name string, fn interface{})

    // RegisterPartial 注册局部模板
    RegisterPartial(name string, content string) error

    // ClearCache 清除模板缓存
    ClearCache()
}
```

---

## 2. 主题目录结构 (Hugo 兼容)

```
themes/
  my-theme/
    layouts/
      _default/
        baseof.html           <- 基础布局模板 (定义整体 HTML 骨架)
        single.html           <- 文章详情页模板
        list.html             <- 列表/索引页模板
      partials/
        header.html           <- 页头
        footer.html           <- 页脚
        sidebar.html          <- 侧边栏
        article-card.html     <- 文章卡片组件
        paywall.html          <- 付费墙组件
        comment.html          <- 评论组件
      page/
        single.html           <- 静态页面模板 (关于、联系等)
      taxonomy/
        category.html         <- 分类归档页模板
        tag.html              <- 标签归档页模板
      shortcodes/             <- Hugo 风格短代码模板
        youtube.html          <- YouTube 嵌入
        gallery.html          <- 图片画廊
        paid.html             <- 付费内容短代码
    static/                   <- 静态资源 (CSS, JS, 图片，直接复制到输出目录)
    assets/                   <- 需处理的资源 (SCSS, TypeScript 等)
    theme.yaml                <- 主题元数据与配置
```

### 2.1 模板查找优先级

渲染一篇文章时，模板查找顺序如下 (与 Hugo 一致):

```
1. layouts/article/single.html        <- 按内容类型精确匹配
2. layouts/_default/single.html        <- 默认 single 模板
3. layouts/_default/baseof.html        <- 回退到基础模板
```

渲染列表页时:

```
1. layouts/taxonomy/category.html      <- 分类专属模板
2. layouts/taxonomy/tag.html           <- 标签专属模板
3. layouts/_default/list.html          <- 默认列表模板
```

### 2.2 `baseof.html` 示例

```html
<!DOCTYPE html>
<html lang="{{ .Site.Language }}">
<head>
    <meta charset="UTF-8">
    <title>{{ block "title" . }}{{ .Title }} - {{ .Site.Title }}{{ end }}</title>
    {{ block "head" . }}{{ end }}
</head>
<body>
    {{ partial "header.html" . }}

    <main>
        {{ block "main" . }}{{ end }}
    </main>

    {{ partial "footer.html" . }}
    {{ block "scripts" . }}{{ end }}
</body>
</html>
```

### 2.3 `theme.yaml` 结构

```yaml
name: "my-theme"
description: "一个简洁的博客主题"
version: "1.0.0"
author: "作者名"
license: "MIT"
min_cms_version: "0.1.0"
engine: "go"                  # 声明主题使用的模板引擎

# 主题参数 (在模板中通过 .Site.Params 访问)
params:
  color_primary: "#3366ff"
  color_accent: "#ff6633"
  font_body: "Noto Sans SC"
  font_heading: "Noto Serif SC"
  show_sidebar: true
  posts_per_page: 10

# 主题支持的菜单位置
menus:
  - name: "main"
    description: "主导航菜单"
  - name: "footer"
    description: "页脚菜单"
```

---

## 3. 模板上下文 (Template Context)

### 3.1 全局上下文 (Site)

所有页面均可访问的全局数据，通过 `.Site` 字段引用:

```go
type SiteContext struct {
    Title       string                    // 站点标题
    Description string                    // 站点描述
    BaseURL     string                    // 站点根 URL (如 https://example.com)
    Language    string                    // 语言代码 (如 "zh-CN")
    Menus       map[string][]MenuItem     // 导航菜单 (按位置分组)
    Params      map[string]interface{}    // 主题自定义参数
    Categories  []Category                // 所有分类
    Tags        []Tag                     // 所有标签
}

type MenuItem struct {
    Name   string    // 菜单项文本
    URL    string    // 链接地址
    Weight int       // 排序权重 (越小越靠前)
    Active bool      // 是否为当前页面对应的菜单项
}
```

### 3.2 页面上下文 (Page) -- 用于 `single.html`

渲染单篇文章时传入的上下文:

```go
type PageContext struct {
    Site         *SiteContext
    Title        string             // 文章标题
    Slug         string             // URL slug
    Content      template.HTML      // 已渲染的 HTML (从 Markdown 转换)
    RawContent   string             // 原始 Markdown 内容
    Excerpt      string             // 摘要
    CoverImage   string             // 封面图 URL
    Author       AuthorContext       // 作者信息
    PublishedAt  time.Time          // 发布时间
    UpdatedAt    time.Time          // 最后更新时间
    Categories   []Category         // 所属分类
    Tags         []Tag              // 标签列表
    ReadTime     int                // 预计阅读时间 (分钟)
    Reactions    ReactionCounts     // 各类 Reaction 数量
    PrevPost     *PageSummary       // 上一篇文章
    NextPost     *PageSummary       // 下一篇文章
    // 订阅与付费相关
    Visibility   string             // "public" | "members" | "paid"
    RequiredTier string             // 要求的订阅等级 (如 "gold", "silver")
}

type AuthorContext struct {
    Name      string
    Slug      string
    Avatar    string
    Bio       string
}

type PageSummary struct {
    Title      string
    Slug       string
    Excerpt    string
    CoverImage string
}

type ReactionCounts struct {
    Like    int
    Love    int
    Clap    int
    Think   int
    Total   int
}
```

### 3.3 列表上下文 (List) -- 用于 `list.html`

渲染列表页 (首页、分类页、标签页) 时传入的上下文:

```go
type ListContext struct {
    Site       *SiteContext
    Title      string             // 页面标题 (如 "所有文章"、分类名)
    Pages      []PageSummary      // 当前页的文章列表
    Paginator  Paginator          // 分页信息
    // 分类/标签归档页专用
    Term       string             // 当前分类或标签名称
    Taxonomy   string             // 分类法类型: "category" 或 "tag"
}

type Paginator struct {
    TotalPages  int               // 总页数
    CurrentPage int               // 当前页码 (从 1 开始)
    PageSize    int               // 每页条数
    TotalItems  int               // 总条目数
    HasPrev     bool              // 是否有上一页
    HasNext     bool              // 是否有下一页
    PrevURL     string            // 上一页 URL
    NextURL     string            // 下一页 URL
    Pages       []PaginatorPage   // 页码列表 (用于渲染分页导航)
}

type PaginatorPage struct {
    Number  int
    URL     string
    Current bool
}
```

### 3.4 模板中的使用示例

```html
<!-- single.html -->
{{ define "main" }}
<article class="post">
    <header>
        <h1>{{ .Title }}</h1>
        <div class="meta">
            <span class="author">{{ .Author.Name }}</span>
            <time>{{ .PublishedAt | dateFormat "2006年01月02日" }}</time>
            <span class="read-time">{{ .ReadTime }} 分钟阅读</span>
        </div>
        {{ if .CoverImage }}
        <img src="{{ .CoverImage }}" alt="{{ .Title }}" class="cover">
        {{ end }}
    </header>

    <div class="content">
        {{ .Content }}
    </div>

    <nav class="post-nav">
        {{ with .PrevPost }}<a href="{{ .Slug | relURL }}">{{ .Title }}</a>{{ end }}
        {{ with .NextPost }}<a href="{{ .Slug | relURL }}">{{ .Title }}</a>{{ end }}
    </nav>
</article>
{{ end }}
```

---

## 4. 自定义模板函数

### 4.1 Hugo 兼容函数

这些函数与 Hugo 行为一致，确保 Hugo 主题可直接迁移:

| 函数 | 说明 | 示例 |
|------|------|------|
| `markdownify` | 将 Markdown 片段渲染为 HTML | `{{ .Excerpt \| markdownify }}` |
| `safeHTML` | 标记字符串为安全 HTML (不转义) | `{{ .Content \| safeHTML }}` |
| `safeCSS` | 标记为安全 CSS | `{{ .Style \| safeCSS }}` |
| `safeJS` | 标记为安全 JS | `{{ .Script \| safeJS }}` |
| `dateFormat` | 按 Go 时间格式化日期 | `{{ .PublishedAt \| dateFormat "2006-01-02" }}` |
| `truncate` | 截断文本到指定长度 | `{{ .Excerpt \| truncate 100 }}` |
| `humanize` | 人性化显示 (如数字→阅读时间) | `{{ .ReadTime \| humanize }}` |
| `plainify` | 去除 HTML 标签，保留纯文本 | `{{ .Content \| plainify }}` |
| `partial` | 引入局部模板并传递上下文 | `{{ partial "header.html" . }}` |
| `dict` | 创建键值对字典 | `{{ dict "title" .Title "class" "hero" }}` |
| `slice` | 创建切片 | `{{ slice "a" "b" "c" }}` |
| `where` | 按条件过滤集合 | `{{ where .Pages "Type" "article" }}` |
| `first` | 取集合前 N 个元素 | `{{ first 5 .Pages }}` |
| `last` | 取集合后 N 个元素 | `{{ last 3 .Pages }}` |
| `sort` | 按字段排序 | `{{ sort .Pages "PublishedAt" "desc" }}` |
| `default` | 当值为零值时返回默认值 | `{{ default "未知" .Author.Name }}` |
| `isset` | 检查字段是否已设置 | `{{ if isset .Params "featured" }}` |
| `relURL` | 生成相对 URL | `{{ .Slug \| relURL }}` |
| `absURL` | 生成绝对 URL | `{{ .Slug \| absURL }}` |
| `upper` | 转为大写 | `{{ .Title \| upper }}` |
| `lower` | 转为小写 | `{{ .Tag \| lower }}` |
| `replace` | 字符串替换 | `{{ replace .Title " " "-" }}` |
| `urlize` | URL 安全化 | `{{ .Title \| urlize }}` |

### 4.2 CMS 专有函数

以下函数为本 CMS 特有，用于付费内容、订阅等级等业务逻辑:

| 函数 | 说明 | 示例 |
|------|------|------|
| `paidContent` | 根据用户订阅状态处理付费内容 | `{{ paidContent .Content .User }}` |
| `tierCheck` | 检查用户是否达到指定订阅等级 | `{{ if tierCheck .User "gold" }}` |
| `reactionButton` | 渲染 Reaction 按钮组件 | `{{ reactionButton .Reactions "like" }}` |
| `commentSection` | 渲染评论区 | `{{ commentSection .Slug }}` |

### 4.3 函数注册实现

```go
func registerHugoCompatFuncs(engine TemplateEngine) {
    engine.RegisterFunc("markdownify", func(s string) template.HTML {
        html := goldmark.Convert([]byte(s))
        return template.HTML(html)
    })

    engine.RegisterFunc("dateFormat", func(layout string, t time.Time) string {
        return t.Format(layout)
    })

    engine.RegisterFunc("truncate", func(length int, s string) string {
        runes := []rune(s)
        if len(runes) <= length {
            return s
        }
        return string(runes[:length]) + "..."
    })

    engine.RegisterFunc("where", func(items interface{}, key, value string) interface{} {
        // 通过反射遍历切片，过滤 key 字段等于 value 的元素
        // ...
    })

    engine.RegisterFunc("first", func(n int, items interface{}) interface{} {
        // 通过反射取切片前 n 个元素
        // ...
    })

    engine.RegisterFunc("sort", func(items interface{}, key, order string) interface{} {
        // 通过反射按指定字段排序
        // ...
    })

    engine.RegisterFunc("default", func(dflt, value interface{}) interface{} {
        if reflect.ValueOf(value).IsZero() {
            return dflt
        }
        return value
    })

    engine.RegisterFunc("relURL", func(path string) string {
        return "/" + strings.TrimPrefix(path, "/")
    })

    engine.RegisterFunc("absURL", func(path string) string {
        return config.BaseURL + "/" + strings.TrimPrefix(path, "/")
    })

    // CMS 专有函数
    engine.RegisterFunc("paidContent", func(content template.HTML, user *UserContext) template.HTML {
        // 解析 <!-- paid --> 标记，根据 user 订阅状态决定显示完整内容或付费墙
        // ...
    })

    engine.RegisterFunc("tierCheck", func(user *UserContext, tier string) bool {
        if user == nil {
            return false
        }
        return user.SubscriptionTier >= tierRank(tier)
    })
}
```

---

## 5. Shortcodes (Hugo 兼容)

### 5.1 Shortcode 语法

与 Hugo 完全一致的短代码语法:

```markdown
<!-- 自闭合短代码 -->
{{< youtube id="dQw4w9WgXcQ" >}}

<!-- 带内容的短代码 -->
{{< paid tier="gold" >}}
  此内容仅对黄金会员可见
{{< /paid >}}

<!-- 图片画廊 -->
{{< gallery images="img1.jpg,img2.jpg,img3.jpg" cols="3" >}}
```

### 5.2 Shortcode 处理流程

```
原始 Markdown
     │
     ▼
┌─────────────┐
│ Shortcode   │  1. 正则匹配 {{< name ... >}} 语法
│ 预处理器     │  2. 解析参数和内嵌内容
│             │  3. 加载 shortcodes/{name}.html 模板
│             │  4. 渲染模板，替换原文中的短代码标记
└─────────────┘
     │
     ▼
处理后的 Markdown (短代码已替换为 HTML)
     │
     ▼
┌─────────────┐
│ Markdown    │  goldmark 渲染
│ 渲染器       │
└─────────────┘
     │
     ▼
完整 HTML 内容
```

### 5.3 Shortcode 模板示例

**`shortcodes/youtube.html`**:

```html
<div class="video-container">
    <iframe
        src="https://www.youtube.com/embed/{{ .Get "id" }}"
        frameborder="0"
        allowfullscreen>
    </iframe>
</div>
```

**`shortcodes/paid.html`**:

```html
<div class="paid-content" data-tier="{{ .Get "tier" }}">
    {{ if tierCheck .User (.Get "tier") }}
        {{ .Inner }}
    {{ else }}
        {{ partial "paywall.html" (dict "tier" (.Get "tier")) }}
    {{ end }}
</div>
```

**`shortcodes/gallery.html`**:

```html
{{ $images := split (.Get "images") "," }}
{{ $cols := default "3" (.Get "cols") }}
<div class="gallery" style="grid-template-columns: repeat({{ $cols }}, 1fr)">
    {{ range $images }}
    <figure>
        <img src="{{ . }}" loading="lazy" alt="">
    </figure>
    {{ end }}
</div>
```

### 5.4 Shortcode 解析器实现

```go
var shortcodeRegex = regexp.MustCompile(
    `\{\{<\s*(\w+)\s*(.*?)\s*>\}\}` +           // 开始标记
    `(?:([\s\S]*?)\{\{<\s*/\1\s*>\}\})?`,        // 可选的内嵌内容 + 结束标记
)

type ShortcodeProcessor struct {
    engine    TemplateEngine
    themeDir  string
}

func (sp *ShortcodeProcessor) Process(markdown string, ctx interface{}) string {
    return shortcodeRegex.ReplaceAllStringFunc(markdown, func(match string) string {
        groups := shortcodeRegex.FindStringSubmatch(match)
        name := groups[1]
        params := parseShortcodeParams(groups[2])
        inner := groups[3]

        scCtx := ShortcodeContext{
            Params: params,
            Inner:  template.HTML(inner),
            Page:   ctx,
        }

        tmplPath := filepath.Join(sp.themeDir, "layouts/shortcodes", name+".html")
        html, err := sp.engine.Render(tmplPath, scCtx)
        if err != nil {
            return fmt.Sprintf("<!-- shortcode error: %s -->", err)
        }
        return html
    })
}
```

---

## 6. 付费内容与模板集成

### 6.1 Markdown 中的付费标记

内容编辑者在 Markdown 中使用注释标记划分付费内容:

```markdown
这是免费的开头内容，所有人可见。

<!-- paid -->

这一段需要登录会员才能阅读。

<!-- paid tier=gold -->

这一段仅黄金会员可见。
```

### 6.2 处理策略

根据渲染模式不同，采用不同策略:

#### 静态生成 (SSG) 模式

为避免直接暴露付费内容到静态 HTML 中，采用以下方案:

```
┌──────────────┐
│  Markdown    │
│  (含付费标记)  │
└──────┬───────┘
       │
       ▼
┌──────────────────────────────┐
│   内容分割器                   │
│   将内容按 <!-- paid --> 拆分   │
│   为多个片段                   │
└──────┬───────────────────────┘
       │
       ├──► 免费片段 → 直接嵌入 HTML
       │
       └──► 付费片段 → 存储为独立 JSON 端点
                       /api/content/{slug}/paid?section=1
```

生成的静态页面中，付费区域显示占位符:

```html
<div class="content-free">
    <!-- 免费内容正常显示 -->
    <p>这是免费的开头内容...</p>
</div>
<div class="content-paid" data-section="1" data-tier="member">
    <!-- 由 JS 动态加载 -->
    <div class="paywall">
        <p>此内容需要会员订阅才能查看</p>
        <a href="/subscribe" class="btn">立即订阅</a>
    </div>
</div>
```

前端 JS 检测用户登录状态后动态请求付费内容:

```javascript
document.querySelectorAll('.content-paid').forEach(el => {
    const section = el.dataset.section;
    const tier = el.dataset.tier;

    fetch(`/api/content/${slug}/paid?section=${section}`, {
        headers: { 'Authorization': `Bearer ${token}` }
    })
    .then(r => r.json())
    .then(data => {
        if (data.authorized) {
            el.innerHTML = data.html;
        }
    });
});
```

#### 动态渲染 (SSR) 模式

当使用服务端渲染时，模板可直接判断用户权限:

```html
{{ if .User }}
    {{ if tierCheck .User .RequiredTier }}
        <div class="content-full">
            {{ .Content | safeHTML }}
        </div>
    {{ else }}
        <div class="content-free">
            {{ .FreeContent | safeHTML }}
        </div>
        {{ partial "paywall.html" . }}
    {{ end }}
{{ else }}
    <div class="content-free">
        {{ .FreeContent | safeHTML }}
    </div>
    {{ partial "paywall.html" . }}
{{ end }}
```

### 6.3 `{{< paid >}}` Shortcode

短代码方式提供更灵活的付费内容标记:

```markdown
{{< paid tier="gold" >}}
这段内容仅黄金会员可见。支持完整的 **Markdown** 语法。
{{< /paid >}}
```

对应的 `shortcodes/paid.html` 模板会将内容包裹在付费墙容器中，由前端 JS 或服务端逻辑控制显示。

---

## 7. 静态构建流程 (SSG Pipeline)

### 7.1 构建流程概览

```
┌─────────────────────────────────────────────────────────┐
│                     SSG 构建流程                          │
├─────────────────────────────────────────────────────────┤
│                                                         │
│  1. 加载主题                                              │
│     themes/{active_theme}/ → 解析 theme.yaml              │
│                                                         │
│  2. 解析模板                                              │
│     layouts/ → 解析所有模板文件                              │
│     partials/ → 注册局部模板                                │
│     shortcodes/ → 注册短代码模板                            │
│                                                         │
│  3. 查询内容                                              │
│     DB → 获取所有 status=published 的文章                   │
│                                                         │
│  4. 逐篇渲染                                              │
│     对每篇文章:                                            │
│     a. 从磁盘读取 Markdown 文件                            │
│     b. 预处理 Shortcode → 替换为 HTML                      │
│     c. goldmark 渲染 Markdown → HTML                      │
│     d. 构建 PageContext                                   │
│     e. 用 single.html 模板渲染完整页面                      │
│     f. 写入 output/{slug}/index.html                     │
│                                                         │
│  5. 生成列表页                                             │
│     首页 (list.html + 分页)                                │
│     分类页 (taxonomy/category.html)                       │
│     标签页 (taxonomy/tag.html)                            │
│                                                         │
│  6. 复制静态资源                                           │
│     themes/{theme}/static/ → output/static/              │
│                                                         │
│  7. 生成附属文件                                           │
│     sitemap.xml                                          │
│     rss.xml (Atom feed)                                  │
│     robots.txt                                           │
│                                                         │
└─────────────────────────────────────────────────────────┘
```

### 7.2 构建器实现

```go
type SSGBuilder struct {
    engine       TemplateEngine
    config       *TemplateConfig
    db           *gorm.DB
    contentDir   string
    outputDir    string
}

func (b *SSGBuilder) Build() error {
    // 1. 加载主题
    themeDir := filepath.Join(b.config.ThemesDir, b.config.Theme)
    if err := b.engine.LoadTheme(themeDir); err != nil {
        return fmt.Errorf("加载主题失败: %w", err)
    }

    // 2. 注册自定义函数
    registerHugoCompatFuncs(b.engine)

    // 3. 查询已发布内容
    var articles []Article
    b.db.Where("status = ?", "published").
        Preload("Author").Preload("Categories").Preload("Tags").
        Order("published_at DESC").
        Find(&articles)

    // 4. 构建全局上下文
    siteCtx := b.buildSiteContext()

    // 5. 渲染每篇文章
    for _, article := range articles {
        if err := b.renderSingle(siteCtx, article); err != nil {
            log.Printf("渲染文章失败 [%s]: %v", article.Slug, err)
        }
    }

    // 6. 生成列表页
    b.renderListPages(siteCtx, articles)

    // 7. 复制静态资源
    b.copyStaticAssets(themeDir)

    // 8. 生成 sitemap 和 RSS
    b.generateSitemap(articles)
    b.generateRSS(articles)

    return nil
}

func (b *SSGBuilder) renderSingle(site *SiteContext, article Article) error {
    // 读取 Markdown
    mdPath := filepath.Join(b.contentDir, article.ContentPath)
    mdBytes, err := os.ReadFile(mdPath)
    if err != nil {
        return err
    }
    markdown := string(mdBytes)

    // 处理 Shortcodes
    processor := &ShortcodeProcessor{engine: b.engine, themeDir: b.config.ThemesDir + "/" + b.config.Theme}
    markdown = processor.Process(markdown, nil)

    // Markdown → HTML
    htmlContent := goldmark.Convert([]byte(markdown))

    // 构建页面上下文
    pageCtx := &PageContext{
        Site:        site,
        Title:       article.Title,
        Slug:        article.Slug,
        Content:     template.HTML(htmlContent),
        RawContent:  string(mdBytes),
        // ... 其他字段
    }

    // 渲染模板
    html, err := b.engine.Render("_default/single.html", pageCtx)
    if err != nil {
        return err
    }

    // 写入文件
    outPath := filepath.Join(b.outputDir, article.Slug, "index.html")
    os.MkdirAll(filepath.Dir(outPath), 0755)
    return os.WriteFile(outPath, []byte(html), 0644)
}
```

### 7.3 输出目录结构

构建完成后的输出:

```
public/
  index.html                   <- 首页 (文章列表第 1 页)
  page/2/index.html            <- 第 2 页
  page/3/index.html            <- 第 3 页
  my-first-post/index.html     <- 文章页 (clean URL)
  another-post/index.html
  category/
    tech/index.html            <- "技术" 分类页
    life/index.html            <- "生活" 分类页
  tag/
    golang/index.html          <- "golang" 标签页
    cms/index.html
  static/
    css/style.css
    js/main.js
    images/...
  sitemap.xml
  rss.xml
  robots.txt
```

---

## 8. Ghost Handlebars 兼容层

### 8.1 实现方式

通过 `aymerick/raymond` 库提供 Handlebars 模板引擎支持，使 Ghost 主题可直接或低成本迁移:

```go
type HandlebarsEngine struct {
    templates map[string]*raymond.Template
    partials  map[string]string
}

func NewHandlebarsEngine() *HandlebarsEngine {
    e := &HandlebarsEngine{
        templates: make(map[string]*raymond.Template),
        partials:  make(map[string]string),
    }
    e.registerGhostHelpers()
    return e
}
```

### 8.2 Ghost Helper 映射

Ghost 的 Handlebars 模板通过 helper 实现功能，需要映射到我们的上下文结构:

| Ghost Helper | 功能 | 映射方式 |
|-------------|------|---------|
| `{{title}}` | 文章标题 | 直接映射 `{{.Title}}` (raymond 自动解析) |
| `{{content}}` | 文章内容 | 映射 `{{.Content}}` |
| `{{date}}` | 日期 | 自定义 helper，包装 `dateFormat` |
| `{{excerpt}}` | 摘要 | 映射 `{{.Excerpt}}` |
| `{{url}}` | 文章 URL | 自定义 helper，调用 `relURL` |
| `{{#foreach posts}}` | 遍历文章 | 自定义块级 helper |
| `{{> partials/header}}` | 引入 partial | raymond 原生支持 |
| `{{#if featured}}` | 条件判断 | raymond 原生支持 |
| `{{#is "home"}}` | 页面类型判断 | 自定义 helper |
| `{{{content}}}` | 不转义的 HTML | raymond 原生支持 (三花括号) |
| `{{pagination}}` | 分页组件 | 自定义 helper，渲染分页 HTML |

### 8.3 自定义 Helper 注册

```go
func (e *HandlebarsEngine) registerGhostHelpers() {
    // {{#foreach}} 块级 helper: 遍历集合
    raymond.RegisterHelper("foreach", func(items interface{}, options *raymond.Options) raymond.SafeString {
        val := reflect.ValueOf(items)
        var buf strings.Builder
        for i := 0; i < val.Len(); i++ {
            buf.WriteString(options.FnWith(val.Index(i).Interface()))
        }
        return raymond.SafeString(buf.String())
    })

    // {{date}} helper: 格式化日期
    raymond.RegisterHelper("date", func(t time.Time, options *raymond.Options) string {
        format := options.HashStr("format")
        if format == "" {
            format = "2006-01-02"
        }
        return t.Format(format)
    })

    // {{url}} helper: 生成 URL
    raymond.RegisterHelper("url", func(options *raymond.Options) string {
        ctx := options.Ctx()
        if page, ok := ctx.(map[string]interface{}); ok {
            if slug, ok := page["Slug"].(string); ok {
                return "/" + slug + "/"
            }
        }
        return "/"
    })

    // {{pagination}} helper: 渲染分页
    raymond.RegisterHelper("pagination", func(options *raymond.Options) raymond.SafeString {
        // 从上下文获取 Paginator，渲染分页 HTML
        // ...
    })

    // {{#is}} helper: 页面类型判断
    raymond.RegisterHelper("is", func(pageType string, options *raymond.Options) raymond.SafeString {
        // 判断当前页面类型是否匹配
        // ...
    })
}
```

### 8.4 Ghost 主题目录适配

Ghost 主题的目录结构与 Hugo 不同，需要做路径映射:

```
Ghost 主题结构              映射到内部路径
─────────────              ──────────────
index.hbs                → layouts/_default/list.html
post.hbs                 → layouts/_default/single.html
page.hbs                 → layouts/page/single.html
tag.hbs                  → layouts/taxonomy/tag.html
author.hbs               → layouts/taxonomy/author.html
partials/header.hbs      → layouts/partials/header.html
```

Ghost 主题加载时自动完成此路径映射，使引擎内部保持统一的模板查找逻辑。

---

## 9. 配置

### 9.1 模板引擎配置

在 CMS 的 `config.yaml` 中添加模板引擎配置段:

```yaml
template:
  engine: "go"                # 模板引擎: "go" (Hugo 兼容) 或 "handlebars" (Ghost 兼容)
  theme: "default"            # 当前激活的主题名称
  themes_dir: "./themes"      # 主题存放目录
  output_dir: "./public"      # SSG 输出目录
  shortcodes_enabled: true    # 是否启用 Shortcode 处理
  cache_templates: true       # 生产环境缓存已解析的模板 (提升性能)
```

### 9.2 配置结构体

```go
type TemplateConfig struct {
    Engine            string `yaml:"engine" default:"go"`
    Theme             string `yaml:"theme" default:"default"`
    ThemesDir         string `yaml:"themes_dir" default:"./themes"`
    OutputDir         string `yaml:"output_dir" default:"./public"`
    ShortcodesEnabled bool   `yaml:"shortcodes_enabled" default:"true"`
    CacheTemplates    bool   `yaml:"cache_templates" default:"true"`
}
```

### 9.3 引擎初始化

```go
func NewTemplateEngine(config *TemplateConfig) (TemplateEngine, error) {
    switch config.Engine {
    case "go":
        return NewGoTemplateEngine(config), nil
    case "handlebars":
        return NewHandlebarsEngine(config), nil
    default:
        return nil, fmt.Errorf("不支持的模板引擎: %s", config.Engine)
    }
}
```

---

## 10. API 扩展

### 10.1 主题管理接口

新增以下 Admin API 端点，用于后台主题管理:

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/admin/themes` | 获取已安装的主题列表 |
| `PUT` | `/admin/themes/active` | 切换当前激活的主题 |
| `POST` | `/admin/themes/preview` | 使用指定主题预览渲染 |
| `GET` | `/admin/templates/:name` | 读取模板源码 |
| `PUT` | `/admin/templates/:name` | 编辑模板源码 (自定义覆盖) |

### 10.2 接口详细定义

#### 获取主题列表

```
GET /admin/themes
```

响应:

```json
{
    "themes": [
        {
            "name": "default",
            "description": "默认主题",
            "version": "1.0.0",
            "author": "CMS Team",
            "engine": "go",
            "active": true,
            "screenshot": "/admin/themes/default/screenshot.png"
        },
        {
            "name": "minimal",
            "description": "极简风格主题",
            "version": "0.9.0",
            "author": "社区贡献",
            "engine": "go",
            "active": false,
            "screenshot": "/admin/themes/minimal/screenshot.png"
        }
    ]
}
```

#### 切换主题

```
PUT /admin/themes/active
Content-Type: application/json

{
    "theme": "minimal"
}
```

响应:

```json
{
    "message": "主题已切换为 minimal",
    "rebuild_required": true
}
```

#### 预览主题

```
POST /admin/themes/preview
Content-Type: application/json

{
    "theme": "minimal",
    "slug": "my-first-post"
}
```

响应:

```json
{
    "html": "<!DOCTYPE html>...",
    "preview_url": "/admin/preview/abc123"
}
```

#### 读取模板源码

```
GET /admin/templates/partials/header.html
```

响应:

```json
{
    "name": "partials/header.html",
    "content": "<header>...</header>",
    "theme": "default",
    "is_override": false
}
```

#### 编辑模板 (自定义覆盖)

```
PUT /admin/templates/partials/header.html
Content-Type: application/json

{
    "content": "<header class=\"custom\">...</header>"
}
```

自定义覆盖的模板存放在 `themes/{theme}/custom/` 目录下，不修改原始主题文件，方便主题升级时保留自定义修改。

### 10.3 路由注册

```go
func RegisterTemplateRoutes(r *gin.RouterGroup, ctrl *TemplateController) {
    admin := r.Group("/admin")
    admin.Use(middleware.RequireAdmin())
    {
        admin.GET("/themes", ctrl.ListThemes)
        admin.PUT("/themes/active", ctrl.SwitchTheme)
        admin.POST("/themes/preview", ctrl.PreviewTheme)
        admin.GET("/templates/:name", ctrl.GetTemplate)
        admin.PUT("/templates/:name", ctrl.UpdateTemplate)
    }
}
```
