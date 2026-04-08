# 内容导入工具测试计划（Hugo / Ghost / WordPress）

日期: 2026-04-08  
关联规格: `docs/import-tool-implementation-spec.md`

---

## 1. 测试范围

- 导入任务生命周期：创建、上传、预检、执行、查询、取消、回滚。
- 三种源类型的识别与导航导入规则。
- 多语言识别与语言策略（keep_source/map/default）。
- 冲突策略（slug）、导航策略（replace/append/skip）、幂等与回滚。
- 导入安全检查（格式、大小、恶意包、不支持语法告警）。

---

## 2. 测试环境

- API 基础地址: `http://localhost:8080/api/v1`
- 工具: `bash`, `curl`, `jq`
- 账号:
  - `CREATOR_TOKEN`（有导入权限）
- 测试数据:
  - `fixtures/import/hugo-sample.zip`
  - `fixtures/import/ghost-sample.json`
  - `fixtures/import/wp-sample.xml`

---

## 3. 用例矩阵

## 3.1 任务创建与上传

| ID | 接口 | 用例 | 预期 |
|---|---|---|---|
| IMP-API-01 | `POST /creator/imports/upload` | 上传 hugo zip | 返回 artifact_id + detected_type |
| IMP-API-02 | `POST /creator/imports` | 使用 artifact 创建任务 | status=draft |
| IMP-API-03 | `POST /creator/imports` | 缺失必填参数 | 400 |
| IMP-API-04 | `POST /creator/imports/upload` | 超大文件 | 413/400（按实现） |

## 3.2 预检与执行

| ID | 接口 | 用例 | 预期 |
|---|---|---|---|
| IMP-PF-01 | `POST /creator/imports/:id/preflight` | hugo 预检 | can_execute=true，统计正确 |
| IMP-PF-02 | `POST /creator/imports/:id/preflight` | 恶意包（符号链接/越界路径） | preflight_failed |
| IMP-PF-03 | `POST /creator/imports/:id/preflight` | 多语言源（zh/en） | `languages` 返回正确分布 |
| IMP-EXE-01 | `POST /creator/imports/:id/execute` | valid token 正常执行 | status=running/completed |
| IMP-EXE-02 | `POST /creator/imports/:id/execute` | confirm_token 错误 | 400 |
| IMP-EXE-03 | `POST /creator/imports/:id/execute` | dry_run=true | 不落业务表 |

## 3.3 策略与幂等

| ID | 场景 | 预期 |
|---|---|---|
| IMP-STR-01 | `slug_strategy=suffix` 重名文章 | 自动追加后缀 |
| IMP-STR-02 | `slug_strategy=skip` | 记录 warning，目标不新增 |
| IMP-STR-03 | `navigation_mode=replace` | 导航完全替换 |
| IMP-STR-04 | `navigation_mode=append` | 导航保留并追加 |
| IMP-LANG-01 | `language_strategy=keep_source` | 语言按源数据保留 |
| IMP-LANG-02 | `language_strategy=map` + `language_map` | 语言按映射写入 |
| IMP-LANG-03 | `language_strategy=default` | 全量写入默认语言 |
| IMP-IDEM-01 | 同 job 重试 execute | 不重复创建，mappings 可复用 |

## 3.4 查询、取消、回滚

| ID | 接口 | 用例 | 预期 |
|---|---|---|---|
| IMP-Q-01 | `GET /creator/imports` | 列表分页 | 返回分页数据 |
| IMP-Q-02 | `GET /creator/imports/:id` | 详情查询 | 返回阶段与统计 |
| IMP-Q-03 | `GET /creator/imports/:id/report` | 报告查询 | warnings/errors/mappings |
| IMP-C-01 | `POST /creator/imports/:id/cancel` | running 任务取消 | status=canceled |
| IMP-RB-01 | `POST /creator/imports/:id/rollback` strict | 回滚成功 | 内容恢复 + 触发构建 |

---

## 4. 脚本映射

- 脚本: `scripts/tests/import_tool_e2e.sh`
- 覆盖:
  - IMP-API-01~03
  - IMP-PF-01
  - IMP-EXE-01~02
  - IMP-Q-01~03
  - IMP-C-01
  - IMP-RB-01

说明：

- 安全类与大文件类测试（IMP-API-04/IMP-PF-02）建议在 CI 增加专门 fixture 后执行。
- 三源完整覆盖（Ghost/WP）在适配器实现后再启用脚本分支。

---

## 5. 执行命令

```bash
bash scripts/tests/import_tool_e2e.sh
```

可选环境变量:

- `BASE_URL`（默认 `http://localhost:8080/api/v1`）
- `CREATOR_TOKEN`
- `IMPORT_SOURCE_TYPE`（默认 `hugo`）
- `IMPORT_FIXTURE_PATH`（默认 `fixtures/import/hugo-sample.zip`）
