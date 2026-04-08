# 内容导入工具实施规格（Hugo / Ghost / WordPress）

日期: 2026-04-08  
状态: Ready for Implementation（需先完成 RBAC 模块后再编码）

---

## 1. 目标与顺序

按既定优先级，本模块在 `RBAC + Creator Plan 联动` 落地后实施。

目标：

1. 导入 `Hugo / Ghost / WordPress` 内容到现有租户站点。  
2. 支持导航导入并兼容三方来源差异。  
3. 支持多语言内容导入（源语言识别 + 语言映射 + 默认语言回退）。  
4. 全流程可追踪、可重试、可回滚。  

---

## 2. 数据库规划

## 2.1 新增表：`import_jobs`

字段建议：

- `id` BIGINT UNSIGNED PK AI
- `tenant_id` BIGINT UNSIGNED NOT NULL
- `source_type` ENUM('hugo','ghost','wordpress') NOT NULL
- `source_mode` ENUM('upload_file','remote_url','api_pull') NOT NULL DEFAULT 'upload_file'
- `status` ENUM('draft','preflight_running','preflight_failed','ready','running','completed','failed','canceled','rolled_back') NOT NULL DEFAULT 'draft'
- `artifact_id` BIGINT UNSIGNED NULL
- `options_json` JSON NULL
- `summary_json` JSON NULL
- `error_message` TEXT NULL
- `created_by` BIGINT UNSIGNED NOT NULL
- `started_at` TIMESTAMP NULL
- `finished_at` TIMESTAMP NULL
- `created_at` TIMESTAMP
- `updated_at` TIMESTAMP
- `deleted_at` TIMESTAMP NULL

索引建议：

- `idx_import_jobs_tenant_status (tenant_id, status)`
- `idx_import_jobs_creator (created_by, created_at)`
- `idx_import_jobs_source (source_type, status)`

## 2.2 新增表：`import_artifacts`

字段建议：

- `id` BIGINT UNSIGNED PK AI
- `job_id` BIGINT UNSIGNED NOT NULL
- `storage_path` VARCHAR(512) NOT NULL
- `original_name` VARCHAR(255) NOT NULL
- `mime_type` VARCHAR(128) NULL
- `size_bytes` BIGINT UNSIGNED NOT NULL
- `sha256` CHAR(64) NOT NULL
- `detected_type` ENUM('hugo','ghost','wordpress','unknown') NOT NULL DEFAULT 'unknown'
- `created_at` TIMESTAMP

索引建议：

- `idx_import_artifacts_job (job_id)`
- `idx_import_artifacts_sha256 (sha256)`

## 2.3 新增表：`import_mappings`

用途：记录源实体与目标实体映射，支持幂等与回滚。

字段建议：

- `id` BIGINT UNSIGNED PK AI
- `job_id` BIGINT UNSIGNED NOT NULL
- `entity_type` ENUM('post','page','category','tag','menu','media','author','redirect') NOT NULL
- `source_id` VARCHAR(255) NULL
- `source_slug` VARCHAR(255) NULL
- `source_path` VARCHAR(512) NULL
- `target_table` VARCHAR(64) NOT NULL
- `target_id` BIGINT UNSIGNED NULL
- `target_slug` VARCHAR(255) NULL
- `action` ENUM('created','updated','skipped','failed') NOT NULL
- `message` TEXT NULL
- `created_at` TIMESTAMP

约束与索引：

- `uk_import_mapping (job_id, entity_type, source_id, source_slug)`
- `idx_import_mapping_target (target_table, target_id)`

## 2.4 新增表：`import_checkpoints`

字段建议：

- `id` BIGINT UNSIGNED PK AI
- `job_id` BIGINT UNSIGNED NOT NULL
- `stage` ENUM('preflight','taxonomy','media','content','navigation','finalize') NOT NULL
- `cursor` VARCHAR(255) NULL
- `payload_json` JSON NULL
- `created_at` TIMESTAMP

索引建议：

- `idx_import_ckpt_job_stage (job_id, stage, created_at)`

## 2.5 新增表：`import_warnings`

字段建议：

- `id` BIGINT UNSIGNED PK AI
- `job_id` BIGINT UNSIGNED NOT NULL
- `severity` ENUM('info','warning','error') NOT NULL
- `code` VARCHAR(64) NOT NULL
- `message` TEXT NOT NULL
- `entity_type` VARCHAR(64) NULL
- `source_ref` VARCHAR(512) NULL
- `context_json` JSON NULL
- `created_at` TIMESTAMP

---

## 3. 迁移文件规划

- `012_import_tool_core.sql`
  - 建表：`import_jobs`, `import_artifacts`, `import_mappings`, `import_checkpoints`, `import_warnings`
- `013_import_tool_indexes.sql`
  - 新增索引与约束

回滚策略：

- 回滚新表与索引，不影响既有业务表。

---

## 4. 接口、路由与参数规划

统一前缀：`/api/v1/creator/imports`

## 4.1 创建导入任务

### POST `/api/v1/creator/imports`

说明：创建导入任务（上传文件后创建，或直接传远端地址）。

请求体：

```json
{
  "source_type": "hugo",
  "source_mode": "upload_file",
  "artifact_id": 123,
  "options": {
    "navigation_mode": "replace",
    "slug_strategy": "suffix",
    "media_strategy": "copy"
  }
}
```

参数校验：

- `source_type`: `hugo|ghost|wordpress`
- `source_mode`: `upload_file|remote_url|api_pull`
- `artifact_id`: `source_mode=upload_file` 时必填
- `options.navigation_mode`: `replace|append|skip`
- `options.slug_strategy`: `suffix|skip|overwrite`
- `options.media_strategy`: `copy|reference`

## 4.2 上传导入源文件

### POST `/api/v1/creator/imports/upload`

`multipart/form-data`：

- `file`（必填）
- `source_type`（可选，服务端可自动识别）

限制：

- 最大体积建议：`500MB`
- 允许类型：`zip`, `json`, `xml`

响应：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "artifact_id": 123,
    "detected_type": "hugo",
    "sha256": "..."
  }
}
```

## 4.3 预检（Preflight）

### POST `/api/v1/creator/imports/:id/preflight`

请求体：

```json
{
  "scan_navigation": true,
  "scan_media_links": true,
  "scan_shortcodes": true
}
```

响应包含：

- 识别出的 source 类型
- 可导入数量统计（post/page/media/category/tag/menu）
- 多语言统计（`languages`，例如 `zh-cn/en`）
- 冲突预测（slug、重复媒体）
- 风险清单（不支持语法、潜在 XSS）
- `can_execute`（是否允许执行）

## 4.4 执行导入

### POST `/api/v1/creator/imports/:id/execute`

请求体：

```json
{
  "confirm_token": "preflight-ack-token",
  "navigation_mode": "replace",
  "slug_strategy": "suffix",
  "language_strategy": "keep_source",
  "default_language": "zh",
  "language_map": {
    "zh-cn": "zh",
    "en": "en"
  },
  "content_status_map": {
    "draft": "draft",
    "published": "published",
    "private": "draft"
  },
  "import_comments": false,
  "import_authors": "map_to_current",
  "dry_run": false
}
```

校验：

- `confirm_token` 必填且与最近一次 preflight 匹配
- `navigation_mode`: `replace|append|skip`
- `language_strategy`: `keep_source|map|default`
- `default_language`: 目标站点默认语言（source 无语言时回退）
- `language_map`: 语言映射（仅 `language_strategy=map` 生效）
- `import_authors`: `map_to_current|create_shadow|skip`
- `dry_run=true` 时不得写业务表

## 4.5 查询任务

### GET `/api/v1/creator/imports`

参数：

- `status`（可选）
- `source_type`（可选）
- `page`, `per_page`

### GET `/api/v1/creator/imports/:id`

返回任务详情、阶段、统计、失败原因、最近 checkpoint。

### GET `/api/v1/creator/imports/:id/report`

返回完整报告：warnings/errors/mappings 摘要。

## 4.6 取消与回滚

### POST `/api/v1/creator/imports/:id/cancel`

规则：

- 仅 `draft|ready|running` 可取消。

### POST `/api/v1/creator/imports/:id/rollback`

请求体：

```json
{
  "mode": "strict",
  "reason": "import produced incorrect navigation"
}
```

`mode`：

- `strict`：遇冲突即中止
- `best_effort`：尽可能回滚并记录失败项

---

## 5. 权限规划（与 RBAC 联动）

能力码建议：

- `menu.creator.imports`
- `action.import.create`
- `action.import.preflight`
- `action.import.execute`
- `action.import.cancel`
- `action.import.rollback`
- `data.import.read.tenant`

计划联动：

- Free 默认允许 `preflight`，可限制 `execute`（按产品策略）。
- 可新增 quota：`import_jobs_monthly`（后续扩展）。

---

## 6. 导入执行规则

## 6.1 导航导入规则

- Hugo：`config/_default/menus.*` > `config.*:menu.main` > front matter menu。
- Ghost：导出 settings/navigation > Admin API > fallback 自动导航。
- WordPress：WXR `nav_menu_item` > REST 菜单 > fallback 页面导航。

`navigation_mode` 语义：

- `replace`：完全替换 tenant 当前导航
- `append`：追加到当前导航尾部（按 order）
- `skip`：不改导航

## 6.2 内容冲突规则（slug）

- `suffix`：自动追加 `-2/-3...`
- `skip`：跳过并记 warning
- `overwrite`：覆盖目标内容（需显式确认）

## 6.3 多语言规则

- Hugo：优先 front matter `lang/language`，其次路径语言段（如 `content/en/...`）。
- Ghost：优先 `locale` 字段。
- WordPress：优先 item 级语言元数据（postmeta），其次 channel `language`。
- 执行导入时按 `language_strategy` 决定最终写入的 `contents.language`：
  - `keep_source`：保留源语言（缺失则回退默认语言）
  - `map`：按 `language_map` 映射，未命中回退默认语言
  - `default`：统一写入 `default_language`

## 6.4 幂等规则

- 幂等键：`job_id + entity_type + source_id/source_slug`
- 重试执行时优先读取 `import_mappings`，避免重复创建。

## 6.5 回滚规则

- 仅回滚该 `job_id` 产生的 `created/updated` 记录。
- 回滚完成后触发全量构建。

---

## 7. 路由注册规划

建议新模块：`internal/importer`

- `handler.go`：creator 路由
- `service.go`：任务编排
- `adapters/`
  - `hugo_adapter.go`
  - `ghost_adapter.go`
  - `wordpress_adapter.go`
- `preflight.go`
- `executor.go`
- `rollback.go`

注册位置：

- `creatorGroup`：注册 `/creator/imports*` 全部接口

---

## 8. 安全与稳定性要求

- 文件解压防 Zip Slip。
- 拒绝符号链接与可执行文件。
- HTML/Markdown sanitize（阻断脚本注入）。
- 外链抓取超时、重试、类型校验。
- 任务超时与并发限制（同租户同一时刻最多 1 个 running）。
- 全部关键操作写审计日志（创建任务、执行、取消、回滚）。

---

## 9. 实施顺序（编码前冻结）

1. 完成 migration（012/013）与 GORM model。  
2. 完成任务生命周期 API（create/upload/preflight/execute/status/report）。  
3. 先实现 Hugo 适配器（MVP）。  
4. 接入构建触发与回滚能力。  
5. 扩展 Ghost / WordPress 适配器。  

---

## 10. 测试计划（最小集）

- 单元测试：
  - source detector 判定
  - slug 冲突策略
  - navigation_mode 行为
  - rollback 映射逆操作
- 集成测试：
  - Hugo 样本导入成功并可访问
  - 导航成功渲染
  - 失败任务可重试
  - 回滚后页面恢复

---

## 11. 验收标准

- 三类导入源均可通过 preflight。  
- Hugo 导入 MVP 可执行并成功渲染导航、内容、媒体。  
- 导入全流程可追踪（job/report/mapping/checkpoint）。  
- 能取消、能回滚、能重新执行。  
