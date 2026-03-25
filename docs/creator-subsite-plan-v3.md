# 创作者独立子站 — 最终方案 v3

> 基于 `multi-tenant-platform-architecture.md` 和 `creator-system.md` 演进
>
> 版本: v3.0 | 日期: 2026-03-25
> 状态: 待审查

---

## 决策锁定

| # | 决策 | 确认 |
|---|------|------|
| 1 | Slug | `/@alice` 格式，子域名时为 `alice.platform.com` |
| 2 | 主题市场 | 开放，社区开发者可上传 |
| 3 | 模板兼容 | 完美兼容 Hugo + Ghost 模板（已有双引擎基础） |
| 4 | 创作者后台 | 复用 `/creator` 扩展，Ghost Admin 风格 |
| 5 | Git 同步 | 预留字段，暂不实现 |
| 6 | 自定义存储 | 暂不考虑 |
| 7 | 多语言 | 每个创作者独立语言 |

---

## 一、现有基础盘点

### 已经有的（不用重建）

| 能力 | 现状 | 可用度 |
|------|------|--------|
| Go Template 引擎 | 43 个 Hugo 兼容函数 | ✅ 直接可用 |
| Handlebars 引擎 | Ghost 7 个 Helper | ✅ 直接可用，需补充 Helper |
| 双引擎工厂 | `"go"` / `"handlebars"` 切换 | ✅ 已实现 |
| 主题目录结构 | Hugo 标准布局 | ✅ 已实现 |
| SSG 构建 | 全量/增量构建 | ⚠️ 需加 tenant_id 过滤 |
| 创作者 API | 31 个路由 | ✅ 可扩展 |
| 创作者前端 | 5 个页面 + layout | ⚠️ 缺 settings，需补充 |
| 租户中间件 | 有完整伪代码文档 | ❌ 未实现 |
| Caddy 集成 | 有文档+Caddyfile 示例 | ❌ 未实现 |

### 对现有方案的修订

#### 精简掉的模块（暂不实施）

| 模块 | 文档中状态 | 调整 |
|------|-----------|------|
| `encrypted_assets` 加密资产表 | 已设计 | **P3 延后**，当前用 markdown access tag 够用 |
| `blockchain_records` 区块链记录 | 已设计 | **P4 延后** |
| `ad_configs` 广告配置 | 已设计 | **P3 延后** |
| WASM 解密器 / 水印系统 | 已设计 | **P4 延后** |
| 自定义存储后端 | 未设计 | **暂不考虑** |
| Git 同步 | 未设计 | **预留字段，暂不实现** |

#### 需要补充的模块（现有文档缺失）

| 模块 | 说明 |
|------|------|
| **主题市场** | `theme_marketplace` 表、主题上架/购买/安装流程 |
| **Ghost/Hugo 模板导入** | 模板格式适配层 |
| **付费功能门控** | 哪些功能是免费/付费的 `tenant_plans` |
| **Per-creator SSG 构建** | 独立构建流程、输出隔离 |
| **多语言** | `tenants.settings` 中的语言配置 + 前端 i18n |

---

## 二、数据模型（最终版）

### 2.1 核心表

```sql
-- =========================================================
-- Migration 004: 创作者子站 + 主题市场
-- =========================================================

-- 租户表：每个创作者 = 一个租户
CREATE TABLE tenants (
    id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    uuid          VARCHAR(36)   NOT NULL UNIQUE,
    creator_id    BIGINT UNSIGNED NOT NULL UNIQUE,
    slug          VARCHAR(64)   NOT NULL UNIQUE,          -- "alice" → /@alice 和 alice.platform.com

    -- 品牌
    name          VARCHAR(255)  NOT NULL,                  -- 站点名称
    tagline       VARCHAR(255)  NULL,                      -- 一句话简介
    description   TEXT          NULL,                      -- 详细介绍（支持 markdown）
    logo_url      VARCHAR(512)  NULL,                      -- 站点 logo
    favicon_url   VARCHAR(512)  NULL,
    cover_url     VARCHAR(512)  NULL,                      -- 主页封面
    accent_color  VARCHAR(7)    DEFAULT '#15803d',         -- 品牌主色

    -- 主题
    theme_mode    ENUM('platform','marketplace','custom') DEFAULT 'platform',
    theme_engine  ENUM('go','handlebars')                 DEFAULT 'go',
    theme_id      BIGINT UNSIGNED NULL,                    -- → theme_marketplace.id
    theme_name    VARCHAR(128)  DEFAULT 'default',         -- 平台内置主题名
    theme_params  JSON          NULL,                      -- 覆盖参数
    custom_css    TEXT          NULL,

    -- Git（预留）
    git_repo_url        VARCHAR(512)  NULL,
    git_branch          VARCHAR(128)  DEFAULT 'main',
    git_deploy_key_enc  TEXT          NULL,
    git_webhook_secret  VARCHAR(128)  NULL,
    git_sync_enabled    BOOLEAN       DEFAULT FALSE,
    git_last_synced_at  DATETIME(3)   NULL,
    git_last_commit     VARCHAR(40)   NULL,

    -- 配置
    plan          VARCHAR(20)   NOT NULL DEFAULT 'free',   -- free | creator_pro | enterprise
    status        VARCHAR(20)   NOT NULL DEFAULT 'active', -- active | suspended | archived
    language      VARCHAR(10)   NOT NULL DEFAULT 'zh',
    timezone      VARCHAR(64)   DEFAULT 'Asia/Shanghai',
    locale        VARCHAR(10)   DEFAULT 'zh-CN',           -- 前端 UI 语言
    per_page      INT UNSIGNED  DEFAULT 10,

    -- SEO & 社交
    settings      JSON          NULL,
    -- settings 结构:
    -- {
    --   "seo": { "meta_title": "", "meta_description": "", "og_image": "" },
    --   "social": { "twitter": "", "github": "", "weibo": "" },
    --   "navigation": [{"label":"首页","url":"/"},{"label":"关于","url":"/about"}],
    --   "newsletter": { "enabled": false, "provider": "", "api_key_enc": "" },
    --   "analytics": { "ga_id": "", "umami_url": "" },
    --   "features": { "comments": true, "reactions": true, "toc": true, "reading_time": true }
    -- }

    created_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    deleted_at    DATETIME(3)   NULL,

    INDEX idx_creator (creator_id),
    INDEX idx_status_plan (status, plan)
);

-- 自定义域名
CREATE TABLE tenant_domains (
    id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id     BIGINT UNSIGNED NOT NULL,
    domain        VARCHAR(255)  NOT NULL UNIQUE,
    is_primary    TINYINT(1)    DEFAULT 0,
    verify_token  VARCHAR(64)   NOT NULL,                  -- TXT 记录验证值
    ssl_status    ENUM('pending','verifying','provisioning','active','failed') DEFAULT 'pending',
    verified_at   DATETIME(3)   NULL,
    last_check_at DATETIME(3)   NULL,
    created_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    INDEX idx_tenant (tenant_id),
    CONSTRAINT fk_td_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
);

-- 主题市场
CREATE TABLE theme_marketplace (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    uuid            VARCHAR(36)   NOT NULL UNIQUE,

    -- 基本信息
    name            VARCHAR(128)  NOT NULL,
    slug            VARCHAR(128)  NOT NULL UNIQUE,
    description     TEXT          NULL,
    long_description TEXT         NULL,                     -- 支持 markdown
    author_id       BIGINT UNSIGNED NULL,                   -- 平台用户（可为 NULL 代表外部作者）
    author_name     VARCHAR(128)  NOT NULL,

    -- 版本
    version         VARCHAR(20)   NOT NULL DEFAULT '1.0.0',
    changelog       TEXT          NULL,

    -- 引擎兼容
    engine_type     ENUM('go','handlebars','dual') NOT NULL DEFAULT 'go',
    source_format   ENUM('native','hugo','ghost') NOT NULL DEFAULT 'native',
    min_cms_version VARCHAR(20)   NULL,

    -- 分类
    category        VARCHAR(64)   DEFAULT 'blog',           -- blog|portfolio|newsletter|magazine|docs|landing
    tags            JSON          NULL,

    -- 定价
    pricing         ENUM('free','paid','freemium') DEFAULT 'free',
    price           DECIMAL(10,2) DEFAULT 0,
    currency        VARCHAR(8)    DEFAULT 'CNY',

    -- 资产
    screenshots     JSON          NULL,                     -- ["url1","url2","url3"]
    preview_url     VARCHAR(512)  NULL,
    demo_url        VARCHAR(512)  NULL,
    package_path    VARCHAR(512)  NOT NULL,                  -- 存储中的主题包路径
    package_hash    VARCHAR(64)   NULL,                      -- SHA-256

    -- 功能声明
    features        JSON          NULL,
    -- ["dark_mode","i18n","toc","comments","search","gallery","code_highlight",
    --  "membership","newsletter","multilingual","rtl","cjk_optimized"]

    -- 统计
    install_count   INT UNSIGNED  DEFAULT 0,
    rating_avg      DECIMAL(3,2)  DEFAULT 0,
    rating_count    INT UNSIGNED  DEFAULT 0,

    -- 状态
    status          ENUM('draft','review','published','rejected','suspended') DEFAULT 'draft',
    review_note     TEXT          NULL,
    published_at    DATETIME(3)   NULL,

    created_at      DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at      DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),

    INDEX idx_category_status (category, status),
    INDEX idx_source (source_format),
    INDEX idx_engine (engine_type),
    INDEX idx_pricing (pricing),
    INDEX idx_author (author_id)
);

-- 主题评价
CREATE TABLE theme_reviews (
    id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    theme_id    BIGINT UNSIGNED NOT NULL,
    user_id     BIGINT UNSIGNED NOT NULL,
    rating      TINYINT UNSIGNED NOT NULL,               -- 1-5
    title       VARCHAR(255)  NULL,
    body        TEXT          NULL,
    created_at  DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    UNIQUE KEY uk_theme_user (theme_id, user_id),
    CONSTRAINT fk_tr_theme FOREIGN KEY (theme_id) REFERENCES theme_marketplace(id)
);

-- 主题安装记录
CREATE TABLE theme_installations (
    id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    tenant_id     BIGINT UNSIGNED NOT NULL,
    theme_id      BIGINT UNSIGNED NOT NULL,
    version       VARCHAR(20)   NOT NULL,
    order_id      BIGINT UNSIGNED NULL,                    -- 付费主题关联订单
    installed_at  DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    uninstalled_at DATETIME(3)  NULL,

    UNIQUE KEY uk_tenant_theme (tenant_id, theme_id),
    CONSTRAINT fk_ti_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id),
    CONSTRAINT fk_ti_theme FOREIGN KEY (theme_id) REFERENCES theme_marketplace(id)
);

-- 主题版本历史（支持回滚）
CREATE TABLE theme_versions (
    id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    theme_id      BIGINT UNSIGNED NOT NULL,
    version       VARCHAR(20)   NOT NULL,
    changelog     TEXT          NULL,
    package_path  VARCHAR(512)  NOT NULL,
    package_hash  VARCHAR(64)   NULL,
    created_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    UNIQUE KEY uk_theme_version (theme_id, version),
    CONSTRAINT fk_tv_theme FOREIGN KEY (theme_id) REFERENCES theme_marketplace(id)
);
```

### 2.2 现有表改造

```sql
-- 所有需要租户隔离的表添加 tenant_id
ALTER TABLE contents
    ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER uuid,
    ADD INDEX idx_tenant (tenant_id),
    DROP INDEX uk_contents_slug,
    ADD UNIQUE KEY uk_tenant_slug (tenant_id, slug);      -- slug 改为 per-tenant 唯一

ALTER TABLE media
    ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id,
    ADD INDEX idx_tenant (tenant_id);

ALTER TABLE comments
    ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id,
    ADD INDEX idx_tenant (tenant_id);

ALTER TABLE categories
    ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id,
    ADD INDEX idx_tenant (tenant_id),
    DROP INDEX uk_categories_slug,
    ADD UNIQUE KEY uk_tenant_cat_slug (tenant_id, slug);

ALTER TABLE tags
    ADD COLUMN tenant_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id,
    ADD INDEX idx_tenant (tenant_id),
    DROP INDEX uk_tags_slug,
    ADD UNIQUE KEY uk_tenant_tag_slug (tenant_id, slug);

-- 数据迁移：为 admin 创建默认租户，现有数据归入
INSERT INTO tenants (uuid, creator_id, slug, name, plan, status)
VALUES (UUID(), 1, 'main', '主站', 'enterprise', 'active');

UPDATE contents SET tenant_id = 1 WHERE tenant_id = 0;
UPDATE media SET tenant_id = 1 WHERE tenant_id = 0;
UPDATE comments SET tenant_id = 1 WHERE tenant_id = 0;
UPDATE categories SET tenant_id = 1 WHERE tenant_id = 0;
UPDATE tags SET tenant_id = 1 WHERE tenant_id = 0;
```

---

## 三、付费功能门控

```
┌─────────────────────────────────────────────────────────────────────┐
│                        功能与套餐矩阵                                │
├────────────────────────┬──────────┬──────────────┬─────────────────┤
│ 功能                    │ Free     │ Creator Pro  │ Enterprise      │
├────────────────────────┼──────────┼──────────────┼─────────────────┤
│ 独立子站 (@username)    │ ✓        │ ✓            │ ✓               │
│ 平台内置主题切换         │ ✓ (3个)  │ ✓ (全部)     │ ✓               │
│ 主题参数自定义           │ 配色     │ 全部参数      │ ✓               │
│ 自定义 CSS              │ ✗        │ ✓            │ ✓               │
│ 市场主题购买             │ ✗        │ ✓            │ ✓               │
│ 完全自定义模板上传        │ ✗        │ ✓            │ ✓               │
│ Ghost/Hugo 主题导入      │ ✗        │ ✓            │ ✓               │
│ 自定义域名绑定           │ ✗        │ ✓ (1个)      │ ✓ (5个)         │
│ Git Repo 绑定(未来)     │ ✗        │ ✓            │ ✓               │
│ 独立语言设置             │ ✓        │ ✓            │ ✓               │
│ 自定义上传端点(未来)     │ ✗        │ ✗            │ ✓               │
│ 移除平台品牌标识         │ ✗        │ ✗            │ ✓               │
│ 多人协作(多 editor)     │ ✗        │ ✗            │ ✓               │
├────────────────────────┼──────────┼──────────────┼─────────────────┤
│ 价格                    │ 免费     │ ¥29/月       │ ¥199/月         │
└────────────────────────┴──────────┴──────────────┴─────────────────┘
```

---

## 四、Ghost/Hugo 完美兼容方案

### 4.1 Hugo — 差距分析

| Hugo 功能 | 当前系统 | 差距 |
|-----------|---------|------|
| 43 个模板函数 | ✅ 已有 43 个 | 无差距 |
| layouts/ 目录结构 | ✅ 完全一致 | 无差距 |
| Shortcodes | ✅ 已支持 | 无差距 |
| Partials with context | ✅ 已支持 | 无差距 |
| `baseof.html` 继承 | ✅ 已支持 | 无差距 |
| `config.toml/yaml` | ⚠️ 需解析 → `theme.yaml` | **需要适配器** |
| `.Params` 自定义参数 | ⚠️ 部分支持 | **需补充 Frontmatter→Params 映射** |
| `resources.Get` 管道 | ❌ 未实现 | **Hugo 独有的图片处理管道，需 stub** |
| `hugo.Environment` | ❌ 未实现 | **简单 stub 即可** |
| Menu 系统 | ❌ 未实现 | **需要从 tenant.settings.navigation 映射** |
| Taxonomies 自定义 | ⚠️ 固定 category/tag | **Hugo 支持自定义 taxonomy** |
| i18n 函数 `i18n`/`T` | ❌ 未实现 | **需要加语言包支持** |

### 4.2 Ghost — 差距分析

| Ghost 功能 | 当前系统 | 差距 |
|-----------|---------|------|
| 7 个 Helpers | ✅ 已有 | 基础有了 |
| `{{ghost_head}}` / `{{ghost_foot}}` | ❌ 缺失 | **注入 meta/scripts** |
| `{{navigation}}` | ❌ 缺失 | **从 tenant.settings.navigation 渲染** |
| `{{@site.*}}` 全局变量 | ⚠️ 部分 | **需补充 logo/cover/social** |
| `{{#get}}` 数据查询 | ❌ 缺失 | **Ghost 最复杂的 Helper，需实现** |
| `{{tags}}` / `{{authors}}` | ❌ 缺失 | **列表输出 Helper** |
| `{{reading_time}}` | ✅ 有 `readTime` | 需别名 |
| `{{t}}` i18n | ❌ 缺失 | **同 Hugo** |
| `package.json` 主题描述 | ❌ | **需解析 → theme.yaml** |
| Ghost Card 系统 (Koenig) | ❌ | **Ghost 的富文本编辑器格式，可映射到 markdown** |

### 4.3 主题导入引擎

```
┌────────────────────────────────────────────────────────────┐
│                    Theme Import Pipeline                    │
│                                                            │
│  ① 上传/URL ─→ ② 检测格式 ─→ ③ 适配转换 ─→ ④ 验证 ─→ ⑤ 安装 │
└────────────────────────────────────────────────────────────┘

② 格式检测:
   package.json 存在?  → Ghost 主题
   config.toml/yaml + layouts/ 存在?  → Hugo 主题
   theme.yaml 存在?  → Native 主题

③ 适配转换:

   Hugo 主题:
   ┌─────────────────────────────────────┐
   │ config.toml → theme.yaml            │
   │ layouts/ → layouts/ (直接复制)       │
   │ static/ → static/ (直接复制)        │
   │ assets/ → static/ (合并)            │
   │ i18n/*.yaml → i18n/*.yaml           │
   │                                      │
   │ 函数映射 (需 stub 的):               │
   │   resources.Get → 静态路径替代       │
   │   hugo.Generator → 输出 CMS 版本    │
   │   .Page.Resources → 内容附件列表     │
   └─────────────────────────────────────┘

   Ghost 主题:
   ┌─────────────────────────────────────┐
   │ package.json → theme.yaml           │
   │ *.hbs → *.hbs (保留 Handlebars)     │
   │ assets/ → static/                   │
   │ partials/ → layouts/partials/       │
   │                                      │
   │ 引擎自动切换:                        │
   │   theme_engine = 'handlebars'        │
   │                                      │
   │ Helper 补充:                         │
   │   {{ghost_head}} → 注入 SEO meta     │
   │   {{ghost_foot}} → 注入脚本          │
   │   {{navigation}} → 渲染导航菜单       │
   │   {{#get "posts"}} → DB 查询代理     │
   │   {{@site.logo}} → tenant.logo_url  │
   └─────────────────────────────────────┘

④ 验证:
   - 必须有 layouts/_default/single 或 post.hbs
   - 必须有 layouts/_default/list 或 index.hbs
   - 文件总大小 < 50MB
   - 无 <script src="外部域名"> (安全)
   - 模板渲染测试通过 (用 mock 数据)
```

### 4.4 模板变量映射表

| Ghost (Handlebars) | Hugo (Go Template) | 我们的系统 |
|---|---|---|
| `{{@site.title}}` | `{{ .Site.Title }}` | `{{ .Site.Title }}` |
| `{{content}}` | `{{ .Content }}` | `{{ .Content }}` |
| `{{#foreach posts}}` | `{{ range .Pages }}` | `{{ range .Pages }}` |
| `{{title}}` | `{{ .Title }}` | `{{ .Title }}` |
| `{{url}}` | `{{ .Permalink }}` | `{{ .Permalink }}` |
| `{{date}}` | `{{ .Date }}` | `{{ .Date }}` |
| `{{@site.logo}}` | N/A | `{{ .Site.Logo }}` ← **新增** |
| `{{pagination}}` | `{{ partial "pagination" }}` | `{{ partial "pagination" . }}` |

---

## 五、创作者后台（Ghost Admin 风格）

### 5.1 页面规划

```
/creator                        ← Dashboard (已有)
/creator/contents               ← 内容列表 (已有)
/creator/contents/new           ← 新建内容 (已有)
/creator/contents/:id/edit      ← 编辑内容 (已有)
/creator/stats                  ← 数据分析 (已有)

--- 以下为新增 ---

/creator/settings               ← 站点设置 (总览，当前 404)
/creator/settings/general       ← 基本信息: 名称、简介、logo、封面、语言
/creator/settings/design        ← 外观设计: 主题切换、配色、自定义 CSS
/creator/settings/navigation    ← 导航菜单: 拖拽排序
/creator/settings/domain        ← 域名管理: 子域名 + 自定义域名绑定
/creator/settings/seo           ← SEO: meta title/desc/og image
/creator/settings/social        ← 社交链接
/creator/settings/integrations  ← 集成: Analytics、Newsletter
/creator/settings/billing       ← 套餐管理: 当前套餐、升级

/creator/themes                 ← 主题管理
/creator/themes/installed       ← 已安装主题
/creator/themes/marketplace     ← 主题市场 (浏览、搜索、购买)
/creator/themes/:id/preview     ← 主题预览
/creator/themes/upload          ← 上传自定义主题 (Pro+)
/creator/themes/import          ← 导入 Hugo/Ghost 主题 (Pro+)

/creator/subscribers            ← 订阅者管理 (未来)
/creator/newsletter             ← Newsletter (未来)
```

### 5.2 后端 API 扩展

```
--- 租户/站点管理 ---
GET    /creator/site                    ← 获取当前站点信息
PUT    /creator/site                    ← 更新站点基本信息
PUT    /creator/site/design             ← 更新主题/设计配置
PUT    /creator/site/navigation         ← 更新导航菜单
PUT    /creator/site/seo                ← 更新 SEO 配置

--- 域名管理 ---
GET    /creator/domains                 ← 列出绑定的域名
POST   /creator/domains                 ← 添加自定义域名
DELETE /creator/domains/:id             ← 删除域名
POST   /creator/domains/:id/verify      ← 触发 DNS 验证

--- 主题管理 ---
GET    /creator/themes/installed        ← 已安装主题列表
POST   /creator/themes/install/:id      ← 安装市场主题
DELETE /creator/themes/uninstall/:id    ← 卸载主题
PUT    /creator/themes/activate         ← 激活/切换主题
POST   /creator/themes/upload           ← 上传自定义主题 (Pro+)
POST   /creator/themes/import           ← 导入 Hugo/Ghost 主题 (Pro+)
GET    /creator/themes/preview/:id      ← 预览主题 (SSG 渲染预览)

--- 主题市场 (公开) ---
GET    /api/v1/themes/marketplace       ← 浏览市场
GET    /api/v1/themes/marketplace/:slug ← 主题详情
GET    /api/v1/themes/marketplace/:slug/reviews ← 评价列表
POST   /api/v1/themes/marketplace/:slug/reviews ← 提交评价

--- 主题开发者 (需要 creator 角色) ---
POST   /creator/themes/publish          ← 提交主题到市场
PUT    /creator/themes/publish/:id      ← 更新已发布主题
GET    /creator/themes/publish/mine     ← 我发布的主题

--- 平台管理 (admin) ---
GET    /admin/themes/marketplace        ← 审核列表
PUT    /admin/themes/marketplace/:id/review ← 审核操作
```

### 5.3 创作者后台 Layout

```
┌─────────────────────────────────────────────────────────────────┐
│  ┌─────┐                                                        │
│  │Logo │   alice.platform.com          Preview Site    🔔  👤   │
│  └─────┘                                                        │
├─────────┬───────────────────────────────────────────────────────┤
│         │                                                       │
│  📊 概览 │          [主内容区]                                    │
│         │                                                       │
│  ✏️ 内容 │                                                       │
│    全部  │                                                       │
│    草稿  │                                                       │
│    页面  │                                                       │
│         │                                                       │
│  📈 分析 │                                                       │
│         │                                                       │
│  🎨 外观 │                                                       │
│    主题  │                                                       │
│    导航  │                                                       │
│         │                                                       │
│  ⚙️ 设置 │                                                       │
│    基本  │                                                       │
│    域名  │                                                       │
│    SEO   │                                                       │
│    集成  │                                                       │
│    套餐  │                                                       │
│         │                                                       │
├─────────┴───────────────────────────────────────────────────────┤
│  View Site  |  Help  |  v1.0.0               Powered by LG CMS │
└─────────────────────────────────────────────────────────────────┘
```

---

## 六、Per-Creator SSG 构建流程

```
                  构建触发（创作者保存/发布内容时）
                            │
                            ▼
                 ┌─────────────────────┐
                 │ BuildQueue (Redis)   │
                 │ 按 tenant_id 排队    │
                 │ 防止并发构建同一站点   │
                 └──────────┬──────────┘
                            │
                            ▼
                 ┌─────────────────────┐
                 │ 加载 TenantConfig   │
                 │                     │
                 │ theme_mode:         │
                 │   platform → themes/default/        │
                 │   marketplace → themes/market/{id}/ │
                 │   custom → themes/@{username}/      │
                 │                     │
                 │ language: zh        │
                 │ base_url: /@alice   │
                 │   或 https://alice.blog.com          │
                 └──────────┬──────────┘
                            │
                            ▼
                 ┌─────────────────────┐
                 │ SSGBuilder.Build()  │
                 │                     │
                 │ Content Filter:     │
                 │  WHERE tenant_id=?  │
                 │  AND status='pub'   │
                 │                     │
                 │ SiteContext:        │
                 │  .Title = tenant.name│
                 │  .Logo = tenant.logo│
                 │  .Language = zh     │
                 │  .BaseURL = /@alice │
                 └──────────┬──────────┘
                            │
                            ▼
                 ┌─────────────────────┐
                 │ Output              │
                 │ public/@alice/      │
                 │   ├── index.html    │
                 │   ├── posts/        │
                 │   │   ├── my-post/  │
                 │   │   └── ...       │
                 │   ├── tags/         │
                 │   ├── sitemap.xml   │
                 │   ├── rss.xml       │
                 │   └── static/       │
                 └─────────────────────┘
```

### SSGConfig 改造

```go
// 当前 SSGConfig — 全局单站
type SSGConfig struct {
    Engine    string
    ThemesDir string
    Theme     string
    OutputDir string
    BaseURL   string
    ...
}

// 改为 — 支持 per-tenant
type SSGConfig struct {
    Engine    string
    ThemesDir string
    Theme     string          // 可被 tenant 覆盖
    OutputDir string          // 可被 tenant 覆盖为 public/@{slug}/
    BaseURL   string          // 可被 tenant 覆盖
    TenantID  uint64          // 0 = 全站构建, >0 = 单站点构建
    Language  string          // 可被 tenant 覆盖
    SiteOverrides *SiteContext // tenant 级品牌信息覆盖
}
```

---

## 七、URL 路由策略

```
Caddy (L7)
    │
    ├─ alice.platform.com          ──→ Go API (X-Forwarded-Host: alice.platform.com)
    ├─ alice-blog.com              ──→ Go API (X-Forwarded-Host: alice-blog.com)
    ├─ platform.com                ──→ Go API (平台主站)
    └─ platform.com/api/v1/*       ──→ Go API (API 直连)

Go API TenantMiddleware 解析:
    │
    ├─ X-Forwarded-Host: alice.platform.com
    │   → slug="alice" → tenant_id=42
    │
    ├─ X-Forwarded-Host: alice-blog.com
    │   → 查 tenant_domains → tenant_id=42
    │
    ├─ Path: /@alice/*
    │   → slug="alice" → tenant_id=42
    │
    └─ 无匹配 → tenant_id=1 (主站默认租户)

Next.js 前端路由:
    /                                → 平台首页 (发现页)
    /@alice                          → Alice 子站首页 (SSG 或 ISR)
    /@alice/posts/:slug              → 文章页
    /@alice/tags/:tag                → 标签页
    /@alice/about                    → 自定义页面
    /login, /register                → 全局认证
    /creator/*                       → 创作者后台
    /admin/*                         → 平台管理后台
    /themes                          → 主题市场 (公开浏览)
```

---

## 八、实施路径

```
Phase 0 — 地基 (1 周)
├── Migration 004: tenants + tenant_domains + theme_marketplace + theme_installations
├── 现有表添加 tenant_id + 数据迁移
├── internal/tenant/ 包: model, repo, service
├── TenantMiddleware 实现 (基于文档伪代码)
├── GORM TenantScope 注册
├── 创作者审核通过 → 自动创建 tenant 记录
└── /internal/domain-check 端点 (Caddy 集成)

Phase 1 — 创作者后台 Settings (1 周)
├── GET/PUT /creator/site API
├── /creator/settings 前端页面 (general, design, navigation, domain, seo)
├── 创作者后台 layout 改造 (Ghost Admin 风格)
├── "Preview Site" 按钮 → 打开 /@slug 预览
└── 补全所有前端页面 (settings 子页面)

Phase 2 — Per-Tenant SSG (1-2 周)
├── SSGConfig 支持 tenant_id / 租户级覆盖
├── SiteContext 从 tenant 记录加载 (logo, title, language, navigation)
├── Content 查询注入 tenant_id 过滤
├── 输出到 public/@{slug}/
├── 构建触发: 创作者发布内容时 → 自动增量构建该租户
├── /@slug 路由: Next.js 动态路由 or Caddy 直接静态服务
└── contents.slug 改为 per-tenant 唯一

Phase 3 — 主题市场 (2-3 周)
├── theme_marketplace CRUD + 审核流程
├── 主题上传: 打包为 .tar.gz → 存储 → 解压到 themes/market/{id}/
├── 主题安装: 复制到 themes/@{slug}/ → 更新 tenant.theme_id
├── 主题市场前端: 浏览、搜索、详情、评价
├── /creator/themes 管理页面: 已安装、切换、参数调整
├── 主题开发者: 提交、更新、查看统计
└── 平台管理: 审核队列

Phase 4 — Hugo/Ghost 导入 (2 周)
├── Hugo 适配器: config.toml/yaml 解析 → theme.yaml
├── Hugo 函数补全: resources.Get stub, Menu 系统, i18n, .Params
├── Ghost 适配器: package.json 解析, hbs 保留, 引擎切换
├── Ghost Helper 补全: ghost_head/foot, navigation, #get, tags/authors
├── 导入验证: 安全检查 + 模板渲染测试
├── /creator/themes/import 前端 (上传 zip + 选择格式)
└── 兼容性测试: 下载 Top 10 Hugo/Ghost 主题逐一测试

Phase 5 — 域名绑定 + Caddy (1 周)
├── /creator/domains 前端页面
├── DNS 验证服务 (TXT + CNAME 轮询)
├── /internal/domain-check 端点（已有伪代码）
├── Caddy on_demand_tls 配置
├── Docker Compose 集成 Caddy
├── 域名状态轮询 + 前端状态展示
└── SSL 证书自动签发验证

Phase 6 — 付费门控 (1 周)
├── 套餐定义: free / creator_pro / enterprise
├── 功能检查中间件: RequirePlan("creator_pro")
├── /creator/settings/billing 页面
├── 升级/降级流程 (对接现有订单系统)
└── 到期处理: 降级但不删除数据
```

---

## 九、风险点与缓解

| 风险 | 严重度 | 缓解措施 |
|------|--------|----------|
| Ghost `{{#get}}` Helper 涉及数据库查询，模板中可能出现 N+1 | 高 | 限制查询次数 (max 5 per render)，查询缓存 |
| 用户上传恶意模板 (`<script>` 注入) | 高 | 模板沙箱：禁止 `safeJS` 中外部 URL，HTML 白名单过滤 |
| 多租户数据泄露 (忘记加 tenant_id 过滤) | 高 | GORM 全局 Callback 自动注入，Code Review Checklist |
| 大量租户同时触发 SSG 构建 | 中 | Redis 队列 + 并发数限制 (max 3 并发构建) |
| Hugo/Ghost 主题 100% 兼容不现实 | 中 | 导入时生成兼容报告，列出不支持的功能，让用户手动修复 |
| Caddy on_demand_tls 被滥用签发证书 | 中 | `/internal/domain-check` 严格验证 + rate limit |

---

## 十、关联文档

- [多租户创作者平台架构设计](./multi-tenant-platform-architecture.md) — 完整技术架构（含加密、区块链等延后模块）
- [创作者系统设计文档](./creator-system.md) — 创作者角色、审核、自动晋升
- [模板引擎文档](./template-engine.md) — 43 个函数 + Handlebars 引擎
- [部署文档](./deployment.md) — Caddy 配置、Docker Compose
- [前端模板 SSG 计划](./frontend-template-ssg-plan.md)
