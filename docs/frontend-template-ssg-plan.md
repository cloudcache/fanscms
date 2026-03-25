# 前端规划: 模板引擎、SSG 与主题管理

> 本文档规划 LookingGlass CMS 管理后台中与模板引擎、静态站点生成 (SSG) 和主题管理相关的前端页面与组件。
>
> 技术栈: Next.js 16 + Tailwind CSS v4 + TypeScript
>
> 前端代码位置: `cms/frontend/`

---

## 1. 新增页面清单

| 路由 | 页面 | 功能 |
|------|------|------|
| `/admin/themes` | 主题管理 | 主题列表、预览、切换、上传 |
| `/admin/themes/[name]/customize` | 主题自定义 | CSS 变量编辑、样式调整、实时预览 |
| `/admin/templates` | 模板编辑器 | 文件树 + 代码编辑器 + 实时预览 |
| `/admin/build` | 静态构建 | 触发构建、构建历史、日志查看 |

### 已有后端 API

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/admin/themes` | 获取已安装主题列表 |
| `PUT` | `/admin/themes/active` | 切换激活主题 `{"theme": "name"}` |
| `GET` | `/admin/templates/*path` | 读取模板文件源码 |
| `PUT` | `/admin/templates/*path` | 保存模板文件编辑 |
| `POST` | `/internal/build` | 触发 SSG 构建 `{"content_ids":[], "full_rebuild": true}` |
| `POST` | `/internal/cache-purge` | 清除缓存 |

---

## 2. 主题管理页 (`/admin/themes`)

### 2.1 页面布局

```
+----------------------------------------------------------+
| 主题管理                              [ 上传主题 ]        |
+----------------------------------------------------------+
| +------------------+ +------------------+ +------------+ |
| | [预览截图]       | | [预览截图]       | | [预览截图]  | |
| | Default          | | Minimal          | | Magazine   | |
| | v1.0.0 · 作者    | | v2.1.0 · 作者    | | v1.3.0     | |
| | [当前使用]       | | [激活] [预览]    | | [激活]     | |
| | [自定义] [预览]  | | [自定义] [删除]  | | [自定义]   | |
| +------------------+ +------------------+ +------------+ |
+----------------------------------------------------------+
```

- **顶部**: 页面标题 "主题管理" + 右侧 "上传主题" 按钮 (primary)
- **主题卡片网格**: 响应式 2~3 列 (`grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-6`)
  - 每张卡片包含:
    - 主题预览截图 (`aspect-video` 比例，无图时显示主题名称 + 配色占位)
    - 主题名称、版本号、作者
    - 简要描述 (最多两行截断)
    - 状态徽章: 当前激活主题显示绿色 "当前使用" 徽章
    - 操作按钮组: "激活" / "预览" / "自定义" / "删除"
- **切换确认弹窗**: 点击 "激活" 后弹出 Dialog，提示 "切换主题后需重新构建静态页面，是否继续？"，确认后调用 API 并自动提示 "是否立即触发全量构建？"

### 2.2 组件设计

```
ThemesPage
├── PageHeader ("主题管理" + 上传按钮)
├── ThemeGrid
│   └── ThemeCard (循环渲染)
│       ├── ThemePreviewImage (aspect-video 预览图)
│       ├── ThemeInfo (name, version, author, description)
│       ├── StatusBadge (active 绿色 / inactive 灰色)
│       └── ActionButtons (激活, 预览, 自定义, 删除)
├── ThemeSwitchDialog (确认切换弹窗)
├── ThemeUploadDialog (上传 .zip 主题包)
└── BuildPromptDialog (切换后提示重新构建)
```

### 2.3 API 调用流程

1. 页面加载 → `GET /admin/themes` → 渲染主题卡片列表
2. 点击 "激活" → 弹出确认弹窗 → 确认 → `PUT /admin/themes/active` body `{"theme": "theme-name"}`
3. 切换成功 → Toast 提示 "主题已切换为 xxx"
4. 弹出构建提示 → 用户选择 "立即构建" → `POST /internal/build` body `{"full_rebuild": true}`
5. 跳转到 `/admin/build` 查看构建进度 (或在当前页显示构建状态)

### 2.4 主题上传

- 点击 "上传主题" → 弹出上传弹窗
- 支持拖拽或点击上传 `.zip` 文件
- 上传后后端解压到 `themes/` 目录，校验 `theme.yaml` 合法性
- 成功后刷新主题列表

---

## 3. 主题自定义页 (`/admin/themes/[name]/customize`)

### 3.1 布局设计 (三栏)

```
+----------+-----------------------------------+
| 自定义面板 |         实时预览 iframe            |
| (w-64)   |         (flex-1)                  |
|          |  [桌面] [平板] [手机]              |
| 颜色     |  +-----------------------------+  |
|  主色    |  |                             |  |
|  强调色  |  |     预览内容                 |  |
|  背景色  |  |     (iframe)                 |  |
|  文字色  |  |                             |  |
|          |  +-----------------------------+  |
| 字体     |                                   |
|  正文    |                                   |
|  标题    |                                   |
|  代码    |                                   |
|          |                                   |
| 布局     |                                   |
|  文章宽度|                                   |
|  侧边栏  |                                   |
|          |                                   |
| 自定义CSS|                                   |
| [textarea]                                   |
|          |                                   |
| [重置] [保存]                                |
+----------+-----------------------------------+
```

- **左栏 (`w-64`)**: 自定义面板，可滚动
  - **颜色变量组**: 使用 color picker 组件
    - `accent_color` — 主题强调色 (对应 `theme.yaml` 中的 `params.accent_color`)
    - `color_primary` — 主色
    - `background` — 背景色
    - `text_color` — 文字颜色
  - **字体选择组**: 下拉菜单或 radio
    - 正文字体 (对应 `params.font_family`)
    - 代码字体 (对应 `params.code_font`)
  - **布局选项**:
    - 文章最大宽度 (slider: 640px ~ 960px)
    - 侧边栏显示 (开关: `params.show_sidebar`)
    - 每页文章数 (数字输入: `params.posts_per_page`)
  - **自定义 CSS**: 多行文本框，支持自由书写覆盖样式
  - 底部操作: "重置为默认" + "保存" 按钮
- **右栏 (`flex-1`)**: 实时预览区域
  - 顶部: 设备尺寸切换按钮 (桌面 1280px / 平板 768px / 手机 375px)
  - iframe 加载当前主题渲染的 demo 页面

### 3.2 实时预览机制

1. 左栏中的颜色/字体/布局修改 → 转换为 CSS 变量
2. 通过 `postMessage` 向 iframe 注入 CSS 变量覆盖:
   ```js
   iframe.contentWindow.postMessage({
     type: 'theme-customize',
     variables: {
       '--accent-color': '#1a8917',
       '--font-body': 'charter, Georgia, serif',
       '--content-max-width': '720px',
     }
   }, '*');
   ```
3. iframe 内预置监听脚本，收到消息后动态更新 `document.documentElement.style`
4. 自定义 CSS 文本框变更 → 同样通过 `postMessage` 注入 `<style>` 标签

### 3.3 保存流程

- 点击 "保存" → 将修改后的 `params` 和自定义 CSS 写回
- `params` 更新: 调用后端 API 更新 `theme.yaml` 中的 params 字段
- 自定义 CSS: 保存到主题目录下 `static/css/custom_overrides.css`
- 保存成功后提示 "是否立即重新构建？"

### 3.4 组件设计

```
ThemeCustomizePage
├── CustomizePanel (左栏)
│   ├── ColorSection
│   │   └── ColorPicker (每个颜色变量)
│   ├── FontSection
│   │   └── FontSelector (下拉菜单)
│   ├── LayoutSection
│   │   ├── WidthSlider
│   │   └── ToggleSwitch (侧边栏等)
│   └── CustomCSSEditor (textarea)
├── PreviewPanel (右栏)
│   ├── DeviceSwitcher (desktop / tablet / mobile)
│   └── PreviewIframe
└── ActionBar (重置 + 保存)
```

---

## 4. 模板编辑器页 (`/admin/templates`)

### 4.1 布局设计 (IDE 风格三栏)

```
+------------+---------------------------+------------------+
| 文件树      |     代码编辑器             |   实时预览       |
| (w-60)     |     (flex-1)              |   (w-96)         |
|            |                           |                  |
| layouts/   | [baseof.html] [single.x]  | [桌面][手机]     |
|  _default/ | +-----------------------+ | +-------------+  |
|   baseof   | | <!DOCTYPE html>       | | |             |  |
|   single   | | <html>                | | | 预览渲染    |  |
|   list     | |   <head>              | | | 结果        |  |
|  partials/ | |     {{ .Title }}      | | |             |  |
|   header   | |   </head>            | | |             |  |
|   footer   | |   <body>             | | |  错误提示   |  |
|   ...      | |   ...                | | |             |  |
|  taxonomy/ | +-----------------------+ | +-------------+  |
|  shortcodes| | 行 12, 列 15  Go Tmpl | |                  |
+------------+---------------------------+------------------+
```

- **左栏 (`w-60`)**: 文件树面板
  - 显示当前激活主题 `layouts/` 目录下的完整文件结构
  - 目录层级:
    - `_default/` — baseof.html, single.html, list.html
    - `partials/` — header.html, footer.html, sidebar.html, article-card.html, ...
    - `taxonomy/` — category.html, tag.html
    - `shortcodes/` — youtube.html, paid.html, gallery.html
    - `page/` — single.html
  - 文件夹可展开/折叠
  - 文件图标区分类型: `.html` (模板), `.css` (样式), `.yaml` (配置)
  - 右键菜单: 新建文件/新建文件夹/重命名/删除
  - 修改未保存的文件名旁显示圆点标记
- **中栏 (`flex-1`)**: 代码编辑器
  - 使用 Monaco Editor 嵌入 (`@monaco-editor/react`)
  - 标签页系统: 支持同时打开多个文件，可关闭/切换
  - 语法高亮: Go template (`{{ }}`) / Handlebars (`{{# }}`) 自定义语言
  - 快捷键: `Ctrl/Cmd + S` 保存当前文件
  - 状态栏: 行号/列号、文件语言、修改状态
  - 修改指示: 标签标题旁显示 "已修改" 圆点
- **右栏 (`w-96`)**: 实时预览面板
  - 顶部: 设备切换 (桌面/手机) + 刷新按钮
  - 使用 demo 数据 + 当前模板内容渲染预览
  - 编辑内容变更后自动刷新 (debounce 500ms)
  - 模板语法错误时显示红色错误信息面板
  - 可折叠/展开，全屏编辑模式下隐藏预览栏

### 4.2 文件树数据结构

```typescript
interface TemplateFile {
  name: string;          // 文件名，如 "baseof.html"
  path: string;          // 相对于 layouts/ 的路径，如 "_default/baseof.html"
  type: 'file' | 'directory';
  children?: TemplateFile[];  // type 为 directory 时的子节点
  modified?: boolean;    // 前端状态: 是否有未保存的修改
  size?: number;         // 文件大小 (bytes)
  modified_at?: string;  // 最后修改时间 (ISO 8601)
}
```

### 4.3 代码编辑器选型

**推荐方案: Monaco Editor** (`@monaco-editor/react`)

- 优势:
  - VSCode 同款编辑器，用户体验优秀
  - 支持自定义语言定义 (Go template / Handlebars 语法高亮)
  - 内置搜索/替换 (`Ctrl+H`)
  - 多光标编辑、代码折叠
  - 丰富的 API，便于集成保存/自动补全
- 劣势:
  - 包体较大 (~2MB)，需 lazy load
  - SSR 不兼容，需 `dynamic(() => import(...), { ssr: false })`

**备选方案: CodeMirror 6** (`@codemirror/view`)

- 更轻量，但需自行拼装扩展
- 适合对包体大小敏感的场景

### 4.4 模板变量智能提示

在 Monaco Editor 中注册自定义 CompletionItemProvider，提供以下变量的自动补全:

**页面上下文变量 (PageContext)**:
- `.Title`, `.Slug`, `.Content`, `.Excerpt`, `.CoverImage`
- `.Author.Name`, `.Author.Avatar`, `.Author.Bio`
- `.PublishedAt`, `.UpdatedAt`, `.ReadTime`
- `.Categories`, `.Tags`
- `.Visibility`, `.RequiredTier`
- `.PrevPost.Title`, `.NextPost.Title`
- `.Reactions.Like`, `.Reactions.Total`

**站点全局变量 (SiteContext)**:
- `.Site.Title`, `.Site.Description`, `.Site.BaseURL`, `.Site.Language`
- `.Site.Menus.main`, `.Site.Menus.footer`
- `.Site.Params.accent_color`, `.Site.Params.font_family`
- `.Site.Categories`, `.Site.Tags`

**列表上下文变量 (ListContext)**:
- `.Pages`, `.Paginator.TotalPages`, `.Paginator.CurrentPage`
- `.Term`, `.Taxonomy`

**Go template 函数**:
- `partial "name" .` — 引入局部模板
- `range .Pages` — 遍历集合
- `with .Author` — 上下文切换
- `if`, `else`, `end` — 条件分支
- `block "name" .` — 定义可覆盖区块

**CMS 自定义函数**:
- `paidContent` — 付费内容渲染
- `tierCheck` — 订阅等级检查
- `formatDate` — 日期格式化

### 4.5 API 调用流程

| 操作 | API 调用 | 说明 |
|------|----------|------|
| 加载文件树 | `GET /admin/templates/` | 返回递归文件树结构 |
| 读取文件 | `GET /admin/templates/{path}` | path 为相对路径，如 `_default/baseof.html` |
| 保存文件 | `PUT /admin/templates/{path}` | body: `{"content": "..."}` |
| 预览渲染 | 前端将模板源码 + demo 数据发送给预览 API | debounce 500ms |

### 4.6 编辑器状态管理

```typescript
interface EditorState {
  openFiles: OpenFile[];         // 已打开的文件列表 (标签页)
  activeFilePath: string | null; // 当前激活的文件路径
  fileTree: TemplateFile[];      // 文件树数据
  unsavedChanges: Map<string, string>; // path → 修改后的内容
}

interface OpenFile {
  path: string;
  name: string;
  content: string;       // 从服务端加载的原始内容
  language: string;      // 语法高亮语言标识
  modified: boolean;     // 是否有未保存修改
}
```

---

## 5. 静态构建页 (`/admin/build`)

### 5.1 页面布局

```
+----------------------------------------------------------+
| 静态构建                                                  |
+----------------------------------------------------------+
| [全量构建]  [增量构建]  [清除缓存]     状态: ● 空闲       |
+----------------------------------------------------------+
| +------------+ +------------+ +------------+ +----------+ |
| | 上次构建   | | 构建耗时   | | 生成页面   | | 输出大小 | |
| | 03-21 14:30| | 3.2s       | | 128 页     | | 12.4 MB  | |
| +------------+ +------------+ +------------+ +----------+ |
+----------------------------------------------------------+
| 构建历史                                                  |
| +------+------+-------+------+------+--------+--------+  |
| | ID   | 类型 | 触发者 | 页面 | 耗时 | 状态   | 时间   |  |
| +------+------+-------+------+------+--------+--------+  |
| | #042 | 全量 | admin | 128  | 3.2s | 成功   | 14:30  |  |
| | #041 | 增量 | system|  3   | 0.4s | 成功   | 13:15  |  |
| | #040 | 全量 | admin | 125  | 3.1s | 失败   | 11:00  |  |
| +------+------+-------+------+------+--------+--------+  |
+----------------------------------------------------------+
| 构建日志 (#042)                                           |
| +------------------------------------------------------+ |
| | [2024-03-21 14:30:01] 开始全量构建...                | |
| | [2024-03-21 14:30:01] 加载主题: Default v1.0.0       | |
| | [2024-03-21 14:30:02] 渲染文章: 128 篇               | |
| | [2024-03-21 14:30:03] 生成分类页: 8 个               | |
| | [2024-03-21 14:30:03] 生成标签页: 24 个              | |
| | [2024-03-21 14:30:03] 复制静态资源...                 | |
| | [2024-03-21 14:30:04] 构建完成! 总耗时: 3.2s         | |
| +------------------------------------------------------+ |
+----------------------------------------------------------+
```

- **顶部操作区**:
  - "全量构建" 按钮 (primary, 较大) — 重新生成所有页面
  - "增量构建" 按钮 (secondary) — 仅构建指定内容
  - "清除缓存" 按钮 (outline/ghost) — 清除模板缓存和渲染缓存
  - 构建状态指示器: 空闲 (灰色圆点) / 构建中 (蓝色动画) / 成功 (绿色) / 失败 (红色)
- **构建统计卡片** (`grid grid-cols-2 lg:grid-cols-4 gap-4`):
  - 上次构建时间
  - 构建耗时
  - 生成页面数
  - 输出目录大小
- **构建历史表格**:
  - 列: 构建 ID, 类型 (全量/增量), 触发者, 页面数, 耗时, 状态, 时间
  - 状态徽章颜色:
    - `queued` — 黄色
    - `building` — 蓝色 (带 `animate-pulse`)
    - `success` — 绿色
    - `failed` — 红色
  - 点击某行 → 展开显示构建日志
- **构建日志面板**:
  - 终端风格: 深色背景 (`bg-gray-900 text-green-400 font-mono text-sm`)
  - 实时流式输出 (优先 WebSocket，降级为 SSE 或轮询)
  - 自动滚动到最新行
  - 复制日志按钮

### 5.2 构建触发流程

#### 全量构建

1. 用户点击 "全量构建" 按钮
2. 弹出确认 Dialog: "确定要执行全量构建吗？这将重新生成所有页面。"
3. 确认后调用 `POST /internal/build`，请求体:
   ```json
   {
     "full_rebuild": true,
     "content_ids": []
   }
   ```
4. API 返回 `build_id`
5. 状态指示器切换为 "构建中" (蓝色动画)
6. 通过 WebSocket/SSE 实时接收构建日志，或轮询 (每 2s) 获取构建状态
7. 构建完成 → 更新状态为 "成功"/"失败" → Toast 通知
8. 刷新构建历史表格和统计卡片

#### 增量构建

1. 用户点击 "增量构建" → 弹出选择面板，选择要重建的内容
2. 或者: 在内容编辑页 (`/admin/contents`) 发布内容后，自动提示 "内容已发布，是否触发增量构建？"
3. 调用 `POST /internal/build`，请求体:
   ```json
   {
     "full_rebuild": false,
     "content_ids": [42, 56, 78]
   }
   ```
4. 后续流程同全量构建

#### 清除缓存

1. 点击 "清除缓存" → 调用 `POST /internal/cache-purge`
2. 成功后 Toast 提示 "缓存已清除"

### 5.3 组件设计

```
BuildPage
├── PageHeader ("静态构建")
├── BuildActions
│   ├── FullBuildButton
│   ├── IncrementalBuildButton
│   ├── PurgeCacheButton
│   └── BuildStatusIndicator
├── BuildStatsGrid
│   └── StatCard (x4: 时间、耗时、页面数、大小)
├── BuildHistoryTable
│   └── BuildRow (可展开)
│       └── BuildLogPanel (终端风格日志)
├── FullBuildConfirmDialog
└── IncrementalBuildDialog (内容选择器)
```

### 5.4 内部鉴权说明

`/internal/build` 和 `/internal/cache-purge` 属于 internal API，前端调用时需要:
- 方案 A: 通过 admin session 的 cookie/token 透传，后端验证 admin 权限后代理转发到 internal 端口
- 方案 B: 后端提供一个 admin 路由包装，如 `POST /admin/build` 代理到 internal API
- 推荐方案 B，避免前端直接接触 internal key

---

## 6. 管理后台导航更新

在现有 admin layout 侧边栏 `NAV_ITEMS` 中新增 "外观与构建" 分组。

### 当前导航结构 (layout.tsx 中的 NAV_ITEMS)

```
Dashboard
内容管理
分类管理
标签管理
评论审核
用户管理
媒体库
订阅产品
订单管理
站点配置        ← 在这之后插入新分组
审计日志
```

### 新增导航项

在 "站点配置" 和 "审计日志" 之间插入:

```typescript
// --- 外观与构建 ---
{ href: '/admin/themes',    label: '主题管理',   icon: Palette },
{ href: '/admin/templates', label: '模板编辑器', icon: Code },
{ href: '/admin/build',     label: '静态构建',   icon: Hammer },
```

需要从 `lucide-react` 新增导入: `Palette`, `Code`, `Hammer`

### 建议: 支持导航分组

当前 `NAV_ITEMS` 是扁平数组，建议升级为分组结构以提升可读性:

```typescript
interface NavGroup {
  label?: string;          // 分组标题，undefined 表示无标题的默认分组
  items: NavItem[];
}

const NAV_GROUPS: NavGroup[] = [
  {
    items: [
      { href: '/admin', label: 'Dashboard', icon: LayoutDashboard },
    ],
  },
  {
    label: '内容',
    items: [
      { href: '/admin/contents', label: '内容管理', icon: FileText },
      { href: '/admin/categories', label: '分类管理', icon: FolderTree },
      { href: '/admin/tags', label: '标签管理', icon: Tags },
      { href: '/admin/comments', label: '评论审核', icon: MessageSquare },
      { href: '/admin/media', label: '媒体库', icon: Image },
    ],
  },
  {
    label: '商业',
    items: [
      { href: '/admin/products', label: '订阅产品', icon: CreditCard },
      { href: '/admin/orders', label: '订单管理', icon: ShoppingCart },
    ],
  },
  {
    label: '外观与构建',
    items: [
      { href: '/admin/themes', label: '主题管理', icon: Palette },
      { href: '/admin/templates', label: '模板编辑器', icon: Code },
      { href: '/admin/build', label: '静态构建', icon: Hammer },
    ],
  },
  {
    label: '系统',
    items: [
      { href: '/admin/users', label: '用户管理', icon: Users },
      { href: '/admin/configs', label: '站点配置', icon: Settings },
      { href: '/admin/audit-logs', label: '审计日志', icon: Shield },
    ],
  },
];
```

---

## 7. 新增 API Client 方法

在前端 API client 模块中新增以下方法:

```typescript
// ============================================================
// 主题管理 (Theme Management)
// ============================================================

/** 获取已安装主题列表 */
async adminGetThemes(): Promise<ApiResponse<Theme[]>>

/** 切换激活主题 */
async adminSetActiveTheme(theme: string): Promise<ApiResponse<null>>

// ============================================================
// 模板编辑器 (Template Editor)
// ============================================================

/** 获取模板文件树 (递归目录结构) */
async adminGetTemplateTree(): Promise<ApiResponse<TemplateFile[]>>

/** 读取单个模板文件内容 */
async adminGetTemplate(path: string): Promise<ApiResponse<{ content: string; language: string }>>

/** 保存模板文件修改 */
async adminSaveTemplate(path: string, content: string): Promise<ApiResponse<null>>

// ============================================================
// 构建管理 (Build Management)
// ============================================================

/** 触发 SSG 构建 (全量或增量) */
async adminTriggerBuild(
  fullRebuild: boolean,
  contentIds?: number[]
): Promise<ApiResponse<{ build_id: string }>>

/** 获取构建历史列表 */
async adminGetBuildHistory(): Promise<ApiResponse<BuildRecord[]>>

/** 获取指定构建的日志 */
async adminGetBuildLog(buildId: string): Promise<ApiResponse<{ log: string; status: string }>>

/** 清除缓存 */
async adminPurgeCache(keys?: string[]): Promise<ApiResponse<null>>
```

---

## 8. 新增 TypeScript 类型定义

建议放置在 `cms/frontend/src/types/theme.ts`:

```typescript
/** 主题信息 */
export interface Theme {
  name: string;
  version: string;
  description: string;
  author: string;
  license: string;
  screenshot_url?: string;
  is_active: boolean;
  engine: 'go' | 'handlebars';
  min_version?: string;
  params: Record<string, any>;
  menus?: ThemeMenu[];
}

export interface ThemeMenu {
  name: string;
  description: string;
}

/** 模板文件树节点 */
export interface TemplateFile {
  name: string;
  path: string;            // 相对于 layouts/ 的路径
  type: 'file' | 'directory';
  children?: TemplateFile[];
  size?: number;
  modified_at?: string;    // ISO 8601
}

/** 构建记录 */
export interface BuildRecord {
  build_id: string;
  type: 'full' | 'incremental';
  status: 'queued' | 'building' | 'success' | 'failed';
  triggered_by: string;
  pages_built: number;
  duration_ms: number;
  errors: string[];
  created_at: string;      // ISO 8601
  completed_at?: string;   // ISO 8601
}

/** 构建统计 */
export interface BuildStats {
  last_build_at: string;
  last_duration_ms: number;
  total_pages: number;
  output_size_bytes: number;
}
```

---

## 9. 第三方依赖

| 包名 | 用途 | 预估大小 | 加载策略 |
|------|------|----------|----------|
| `@monaco-editor/react` | 模板代码编辑器 (Monaco Editor) | ~2MB | `dynamic(() => import(...), { ssr: false })` lazy load |
| `react-split` 或纯 CSS `resize` | 三栏面板拖拽调整宽度 | ~5KB | 直接导入 |
| `@xterm/xterm` (可选) | 终端风格构建日志面板 | ~500KB | lazy load，也可用纯 `<pre>` 替代 |

### 依赖安装

```bash
cd cms/frontend
npm install @monaco-editor/react
# 可选
npm install react-split
npm install @xterm/xterm @xterm/addon-fit
```

### Monaco Editor 自定义语言注册

需要为 Go template 和 Handlebars 注册自定义语法高亮:

```typescript
// lib/monaco-languages.ts
import { languages } from 'monaco-editor';

export function registerGoTemplate() {
  languages.register({ id: 'gotemplate' });
  languages.setMonarchTokensProvider('gotemplate', {
    tokenizer: {
      root: [
        [/\{\{-?\s*\/\*/, 'comment', '@comment'],
        [/\{\{-?/, 'delimiter.bracket', '@action'],
        [/<\/?[\w]+/, 'tag', '@tag'],
        [/[^{<]+/, 'text'],
      ],
      comment: [
        [/\*\/\s*-?\}\}/, 'comment', '@pop'],
        [/./, 'comment'],
      ],
      action: [
        [/-?\}\}/, 'delimiter.bracket', '@pop'],
        [/\b(if|else|end|range|with|block|define|template|partial)\b/, 'keyword'],
        [/\.\w+/, 'variable'],
        [/"[^"]*"/, 'string'],
        [/\|/, 'operator'],
        [/\s+/, 'white'],
      ],
      tag: [
        [/>/, 'tag', '@pop'],
        [/[\w-]+/, 'attribute.name'],
        [/=/, 'delimiter'],
        [/"[^"]*"/, 'attribute.value'],
      ],
    },
  });
}
```

---

## 10. 实施优先级

| 优先级 | 页面/任务 | 依赖 | 预估工时 | 原因 |
|--------|-----------|------|----------|------|
| **P0** | `/admin/themes` 主题管理 | 无 | 2~3 天 | 基础功能，允许查看和切换主题 |
| **P0** | `/admin/build` 静态构建 | 无 | 2~3 天 | 触发 SSG 构建是核心流程，发布内容后必须构建 |
| **P0** | 导航栏更新 | 无 | 0.5 天 | 三个新页面都需要导航入口 |
| **P0** | API Client + 类型定义 | 无 | 1 天 | 所有页面的基础设施 |
| **P1** | `/admin/templates` 模板编辑器 | Monaco Editor | 4~5 天 | 高级功能，需要集成 Monaco、文件树、预览，工作量较大 |
| **P2** | `/admin/themes/[name]/customize` 主题自定义 | 主题管理页 | 3~4 天 | 锦上添花，初期可直接编辑模板文件替代 |

### 建议实施顺序

```
第 1 周: P0 — API Client + 类型定义 → 主题管理页 → 导航栏更新
第 2 周: P0 — 静态构建页 (含日志面板)
第 3~4 周: P1 — 模板编辑器 (文件树 + Monaco + 预览)
第 5 周: P2 — 主题自定义页
```

---

## 11. 文件结构规划

```
cms/frontend/src/
├── app/admin/
│   ├── themes/
│   │   ├── page.tsx                    # 主题管理页
│   │   └── [name]/
│   │       └── customize/
│   │           └── page.tsx            # 主题自定义页
│   ├── templates/
│   │   └── page.tsx                    # 模板编辑器页
│   └── build/
│       └── page.tsx                    # 静态构建页
├── components/
│   ├── themes/
│   │   ├── ThemeCard.tsx               # 主题卡片
│   │   ├── ThemeGrid.tsx               # 主题网格
│   │   ├── ThemeSwitchDialog.tsx       # 切换确认弹窗
│   │   ├── ThemeUploadDialog.tsx       # 上传弹窗
│   │   ├── CustomizePanel.tsx          # 自定义面板 (左栏)
│   │   ├── ColorPicker.tsx             # 颜色选择器
│   │   └── PreviewIframe.tsx           # 预览 iframe
│   ├── templates/
│   │   ├── FileTree.tsx                # 文件树
│   │   ├── FileTreeNode.tsx            # 文件树节点
│   │   ├── MonacoEditor.tsx            # Monaco 编辑器封装
│   │   ├── EditorTabs.tsx              # 编辑器标签页
│   │   └── TemplatePreview.tsx         # 模板预览面板
│   └── build/
│       ├── BuildActions.tsx            # 构建操作按钮组
│       ├── BuildStatsGrid.tsx          # 统计卡片网格
│       ├── BuildHistoryTable.tsx       # 构建历史表格
│       ├── BuildLogPanel.tsx           # 终端风格日志面板
│       └── BuildStatusIndicator.tsx    # 状态指示器
├── types/
│   └── theme.ts                        # Theme, TemplateFile, BuildRecord 等类型
└── lib/
    └── monaco-languages.ts             # Monaco 自定义语言定义
```
