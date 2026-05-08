# Hugo 原生内容架构设计

> 分类 = Section = 目录，编辑器是 Hugo 之上的所见即所得

## 1. 设计原则

CMS 的内容组织完全遵循 Hugo 约定：

| 概念 | Hugo 含义 | CMS 对应 |
|------|-----------|----------|
| **Section** | `content/` 下的一级子目录 | 平台「分类 (Category)」 |
| **Tag** | Taxonomy，多对多标签 | 平台「标签 (Tag)」 |
| **`_index.md`** | Branch bundle，Section 元数据 | 分类标题 / 描述来源 |
| **`index.md`** | Leaf bundle，具体文章 | 一篇内容 |
| **layout** | Front matter 中指定模板 | 内容记录的 `layout` 字段 |

核心约束：

- **分类即目录**：文章属于哪个分类，就导出到哪个 Section 目录
- **标签是标签**：Tag 是多对多的 list 筛选维度，不影响目录结构，不出现在导航菜单
- **DB 元数据是增值层**：数据库存储分类/标签关系是为了平台服务（推荐、内容流），Hugo build 时通过 `resolveContentSection()` 将 DB 分类映射回目录结构

## 2. 内容导入流程

### 2.1 Hugo 压缩包导入

```
用户上传 .zip/.tar.gz
  └─ parseHugoArchive()
       ├─ 识别 content/ 目录下的文件
       ├─ _index.md → 提取 title 存入 SectionMetas（不作为内容导入）
       ├─ index.md / *.md → parseHugoContentFile()
       │    ├─ extractHugoSection(): 从路径提取 section
       │    │   content/posts/my-article/index.md → section = "posts"
       │    ├─ 解析 front matter: title, description, tags, categories, layout, date...
       │    └─ 构建 importEntry{Section, Categories, FrontMatterTags, ...}
       └─ 解析 config (toml/yaml): 提取 menu 定义用于分类命名
```

### 2.2 分类名称解析优先级

在 `buildSectionNameLookup()` 中按以下优先级确定分类显示名称：

1. **Config menu**: 配置文件中定义了 `menu.main`，其 URL 匹配 section slug，且支持 i18n → 取 menu name
2. **`_index.md` title**: Section 目录下的 `_index.md` front matter 中的 `title` 字段
3. **目录名**: 直接使用 section slug 作为 fallback

```go
// 伪代码
func buildSectionNameLookup(data parsedImportData) map[string]string {
    names := map[string]string{}
    // 1. _index.md titles
    for slug, meta := range data.SectionMetas {
        names[slug] = meta.Title
    }
    // 2. config menu overrides (higher priority)
    for _, item := range configMenuItems {
        slug := extractSlugFromURL(item.URL)
        if item.Name != "" { names[slug] = item.Name }
    }
    return names
}
```

### 2.3 导入时的 DB 写入

`importOneEntry()` 处理每条内容：

- 创建/查找 `ContentRecord`，写入 title, body, slug, type, layout, excerpt, cover_image_url, published_at
- 通过 `findOrCreateCategory()` 创建分类记录，关联到 `content_categories` 表
- 通过 `findOrCreateTag()` 创建标签记录，关联到 `content_tags` 表
- 重复导入时（slug 匹配）走 overwrite 路径，保留已有元数据

## 3. 内容导出 / Build 流程

### 3.1 Section 路由

`resolveContentSection()` 决定每篇内容导出到哪个 Hugo section 目录：

```go
func resolveContentSection(c ContentRecord) string {
    // 1. 有分类 → 用主分类 slug 作为 section
    if len(c.Categories) > 0 && c.Categories[0].Slug != "" {
        return c.Categories[0].Slug
    }
    // 2. type fallback
    switch strings.ToLower(c.Type) {
    case "post", "posts", "article", "articles":
        return "posts"
    case "page", "pages":
        return ""  // 根目录
    default:
        return ""
    }
}
```

### 3.2 导出目录结构

```
workdir/content/
├── posts/                    # section = "posts"
│   ├── _index.md             # section metadata
│   ├── hello-world/
│   │   └── index.md          # 文章（leaf bundle）
│   └── another-post/
│       └── index.md
├── tutorials/                # section = "tutorials"（来自分类）
│   ├── _index.md
│   └── getting-started/
│       └── index.md
└── about/                    # page，无 section
    └── index.md
```

### 3.3 Front Matter 生成

导出时写入的 front matter 字段：

```yaml
title: "文章标题"
description: "摘要"
date: 2026-01-15T10:30:00+08:00
type: post
layout: custom-layout      # 仅当 DB 中有值时写入
tags: ["go", "hugo"]       # 来自 content_tags
categories: ["tutorials"]  # 来自 content_categories
image: "/images/cover.jpg" # cover_image_url
```

## 4. 主题兼容性自动修复

`theme_compat.go` 在 Hugo build 前扫描主题模板，自动修复已知不兼容模式：

| 模式 | 问题 | 修复 |
|------|------|------|
| `.Site.IsServer` | Hugo 移除了此 API | 替换为 `false` |
| `.Hugo.Generator` | 已废弃 | 替换为 `hugo.Generator` |
| `.Hugo.Version` | 已废弃 | 替换为 `hugo.Version` |
| `.Hugo.Environment` | 已废弃 | 替换为 `hugo.Environment` |
| `.Hugo.CommitHash` | 已废弃 | 替换为 `hugo.CommitHash` |
| `.Hugo.BuildDate` | 已废弃 | 替换为 `hugo.BuildDate` |
| `os.Getenv` | 沙箱环境不可用 | 替换为空字符串 |

对于 symlink 挂载的主题，会先复制到可写目录再修补。

## 5. 自动导航菜单

### 5.1 菜单构建策略

当创作者没有手动配置导航菜单时（`settings.navigation` 为空），系统自动从分类数据构建菜单：

1. **有分类数据**: 按文章数量降序排列，取前 N 个分类（默认 5）作为菜单项
2. **分类过多时**: 超过 N 个时，显示前 N 个 + 一个"更多"链接指向 `/posts/`
3. **无分类数据**: 退化为 `首页 + 文章` 两个链接

### 5.2 show_in_menu 控制

分类有 `show_in_menu` 字段（默认 `true`）。创作者可以在分类管理中关闭某个分类的菜单显示，效果是：

- 分类本身不受影响（文章仍归属该分类，Hugo build 仍生成该 section）
- 仅从自动生成的导航菜单中隐藏
- 手动配置的菜单不受影响（那是创作者完全控制的）

### 5.3 优先级

菜单数据来源优先级（三态语义）：

1. `settings.navigation.main.<lang>` 非空数组 → 使用创作者配置
2. `settings.navigation.main.<lang>` 空数组 `[]` → 创作者明确要求无菜单，尊重
3. 无配置 → 自动构建（分类 + 文章数排序 + overflow 省略）

## 6. Fallback 模板设计

当用户未选择主题时，使用内置 fallback 模板：

- **首页** (`index.html`): 分页文章网格 (12篇/页)，带 prev/next 分页导航
- **列表页** (`list.html`): 垂直 feed 布局，Section 页显示 tag cloud 导航
- **单页** (`single.html`): 阅读优化布局，底部标签链接
- **CSS** (`cms-shell.css`): 自适应暗色模式，响应式断点，无外部依赖
- **i18n**: 中英文分页文案 (`prev_page`, `next_page`)

## 7. 创作者中心闭环

### 7.1 内容列表

创作者中心内容列表 (`/creator/contents`) 支持：

- **分类列筛选**: 下拉菜单列出所有分类（层级缩进），选中后按 `category_id` 过滤
- **分类展示**: 每篇文章显示所属分类 badge，可点击跳转筛选
- **搜索+状态+分类**: 三维度组合过滤

### 7.2 内容编辑

编辑器中通过 `CategoryCheckboxTree` 组件选择分类，保存时写入 `content_categories` 关联。

### 7.3 闭环

```
导入 Hugo zip ──→ 解析目录结构 ──→ 建立分类关系 ──→ DB
                                                      │
创作者编辑 ──→ 选择分类 ──→ 更新 DB 分类关系 ──────────┤
                                                      │
                                                      ▼
                                              Build 导出
                                                      │
                                    resolveContentSection()
                                                      │
                                                      ▼
                                    content/<category>/<slug>/index.md
                                                      │
                                                      ▼
                                              Hugo build → 静态站点
```

无论内容来源是导入还是创作，分类关系统一存储在 DB，build 时统一通过 `resolveContentSection()` 映射回 Hugo section 目录，保证产出的静态站点目录结构与 Hugo 原生一致。

## 8. 设计决策记录

### 为什么分类 = Section = 目录？

Hugo 的 section 由目录结构决定，不受 front matter `type` 影响。如果 CMS 的分类与目录脱节，会导致：
- 分页 URL 404（Hugo 只为有 `_index.md` 的 section 生成列表页）
- 导航链接断裂
- 主题模板无法正确匹配 layout

### 为什么 Tag 不做菜单项？

Tag 是多对多关系，一篇文章可以有多个 tag。如果把 tag 提升为菜单项，会导致：
- 菜单膨胀（tag 数量远多于分类）
- 文章归属模糊（出现在多个菜单下）
- 与 Hugo 的 section/taxonomy 语义冲突

Tag 的正确用途是作为列表页内的筛选维度（tag cloud）。

### 为什么 `_index.md` 不导入为内容？

`_index.md` 是 Hugo 的 branch bundle，代表 section 本身的元数据（标题、描述），不是一篇文章。导入时应提取其 title 作为分类显示名，而不是创建一条内容记录。

### DB 元数据的角色

DB 中的分类/标签关系不是 Hugo build 的唯一真相来源，而是 Hugo 目录结构在平台层的映射。这样设计是为了支持：
- 内容推荐系统（按分类/标签推荐）
- 创作者中心的内容管理（筛选、批量操作）
- 未来的内容流/Feed 功能
- 跨站点的内容聚合
