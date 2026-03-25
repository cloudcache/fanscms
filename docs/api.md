# CMS API 接口文档

> 版本: v1
> Base URL: `/api/v1`

---

## 全局规范

### 请求头

| Header         | 值                        | 说明             |
| -------------- | ------------------------- | ---------------- |
| Content-Type   | `application/json`        | 所有请求默认格式 |
| Authorization  | `Bearer <jwt_token>`      | 需要鉴权的接口   |

### 成功响应格式

```json
{
  "code": 0,
  "message": "success",
  "data": {},
  "meta": {
    "page": 1,
    "per_page": 20,
    "total": 100
  }
}
```

> `meta` 仅在分页列表接口中返回。

### 错误响应格式

```json
{
  "code": 40101,
  "message": "未授权",
  "errors": [
    {
      "field": "email",
      "reason": "格式无效"
    }
  ]
}
```

> `errors` 数组仅在参数校验失败时返回。

### 分页参数

| 参数     | 类型   | 默认值       | 说明                         |
| -------- | ------ | ------------ | ---------------------------- |
| page     | int    | 1            | 页码，最小值 1               |
| per_page | int    | 20           | 每页条数，范围 1-100         |
| sort     | string | `created_at` | 排序字段                     |
| order    | string | `desc`       | 排序方向，`asc` 或 `desc`    |

### 角色权限等级

| 角色        | 说明       |
| ----------- | ---------- |
| super_admin | 超级管理员 |
| admin       | 管理员     |
| editor      | 编辑       |
| author      | 作者       |
| member      | 普通会员   |

权限层级: `super_admin > admin > editor > author > member`

### 错误码一览

| 错误码 | 说明               |
| ------ | ------------------ |
| 40001  | 参数格式无效       |
| 40101  | Token 缺失         |
| 40102  | Token 过期         |
| 40103  | Token 无效         |
| 40301  | 权限不足           |
| 40401  | 内容不存在         |
| 40402  | 媒体不存在         |
| 40901  | Slug 已存在        |
| 42201  | 内容状态流转非法   |
| 42202  | 订阅未生效无权访问 |
| 42203  | Markdown 付费内容访问权限不足 |
| 42901  | 限流触发           |
| 50001  | 内部服务错误       |
| 50002  | 文件存储失败       |
| 50003  | 数据库操作失败     |

---

## 1. 认证模块 (Auth)

### 1.1 用户注册

`POST /api/v1/auth/register`

注册新用户，默认角色为 `member`。密码使用 bcrypt 加密，cost >= 12。

**请求参数:**

| 字段     | 类型   | 必填 | 说明                          |
| -------- | ------ | ---- | ----------------------------- |
| username | string | 是   | 用户名，长度 3-64 字符        |
| email    | string | 是   | 邮箱地址                      |
| password | string | 是   | 密码，长度 8-72 字符          |

**请求示例:**

```json
{
  "username": "zhangsan",
  "email": "zhangsan@example.com",
  "password": "MySecureP@ss123"
}
```

**成功响应 (201):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "user": {
      "id": 1,
      "username": "zhangsan",
      "email": "zhangsan@example.com",
      "role": "member",
      "status": "active",
      "created_at": "2026-03-21T10:00:00Z"
    },
    "access_token": "eyJhbGciOiJIUzI1NiIs...",
    "refresh_token": "dGhpcyBpcyBhIHJlZnJl...",
    "expires_in": 3600
  }
}
```

**错误响应 (400):**

```json
{
  "code": 40001,
  "message": "参数格式无效",
  "errors": [
    { "field": "username", "reason": "长度必须在 3-64 字符之间" },
    { "field": "password", "reason": "长度必须在 8-72 字符之间" }
  ]
}
```

**错误响应 (409):**

```json
{
  "code": 40901,
  "message": "邮箱已被注册"
}
```

---

### 1.2 用户登录

`POST /api/v1/auth/login`

通过邮箱和密码登录。IP 维度限流：5 分钟内最多 10 次请求；连续 5 次登录失败后账户锁定 15 分钟。

**请求参数:**

| 字段     | 类型   | 必填 | 说明     |
| -------- | ------ | ---- | -------- |
| email    | string | 是   | 邮箱地址 |
| password | string | 是   | 密码     |

**请求示例:**

```json
{
  "email": "zhangsan@example.com",
  "password": "MySecureP@ss123"
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "user": {
      "id": 1,
      "username": "zhangsan",
      "email": "zhangsan@example.com",
      "role": "member",
      "status": "active"
    },
    "access_token": "eyJhbGciOiJIUzI1NiIs...",
    "refresh_token": "dGhpcyBpcyBhIHJlZnJl...",
    "expires_in": 3600
  }
}
```

**错误响应 (401):**

```json
{
  "code": 40101,
  "message": "邮箱或密码错误"
}
```

**错误响应 (429):**

```json
{
  "code": 42901,
  "message": "登录尝试过于频繁，账户已锁定 15 分钟"
}
```

---

### 1.3 刷新令牌

`POST /api/v1/auth/refresh`

使用 refresh_token 获取新的 access_token。采用令牌轮换机制，旧 refresh_token 在使用后立即失效。

**请求参数:**

| 字段          | 类型   | 必填 | 说明           |
| ------------- | ------ | ---- | -------------- |
| refresh_token | string | 是   | 刷新令牌       |

**请求示例:**

```json
{
  "refresh_token": "dGhpcyBpcyBhIHJlZnJl..."
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "access_token": "eyJhbGciOiJIUzI1NiIs...",
    "refresh_token": "bmV3IHJlZnJlc2ggdG9r...",
    "expires_in": 3600
  }
}
```

**错误响应 (401):**

```json
{
  "code": 40103,
  "message": "Token 无效或已过期"
}
```

---

### 1.4 登出

`POST /api/v1/auth/logout`

登出并将 refresh_token 加入黑名单。

**请求头:** 需要 `Authorization: Bearer <access_token>`

**请求参数:**

| 字段          | 类型   | 必填 | 说明           |
| ------------- | ------ | ---- | -------------- |
| refresh_token | string | 是   | 要作废的刷新令牌 |

**请求示例:**

```json
{
  "refresh_token": "dGhpcyBpcyBhIHJlZnJl..."
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": null
}
```

---

## 2. 用户管理 (Users)

### 2.1 获取用户列表

`GET /api/v1/users`

**权限:** `admin`

**查询参数:**

| 参数     | 类型   | 必填 | 说明                                   |
| -------- | ------ | ---- | -------------------------------------- |
| page     | int    | 否   | 页码，默认 1                           |
| per_page | int    | 否   | 每页条数，默认 20                      |
| status   | string | 否   | 筛选状态: `active`/`disabled`/`banned` |
| role     | string | 否   | 筛选角色                               |
| keyword  | string | 否   | 搜索关键词（匹配用户名或邮箱）         |

**请求示例:**

```
GET /api/v1/users?page=1&per_page=10&status=active&role=member
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": [
    {
      "id": 1,
      "username": "zhangsan",
      "email": "zhangsan@example.com",
      "display_name": "张三",
      "avatar_url": "https://cdn.example.com/avatars/1.jpg",
      "role": "member",
      "status": "active",
      "created_at": "2026-03-01T08:00:00Z",
      "updated_at": "2026-03-15T12:00:00Z"
    }
  ],
  "meta": {
    "page": 1,
    "per_page": 10,
    "total": 56
  }
}
```

---

### 2.2 获取用户详情

`GET /api/v1/users/:id`

**权限:** `admin` 或本人

**路径参数:**

| 参数 | 类型 | 说明   |
| ---- | ---- | ------ |
| id   | int  | 用户ID |

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 1,
    "username": "zhangsan",
    "email": "zhangsan@example.com",
    "display_name": "张三",
    "avatar_url": "https://cdn.example.com/avatars/1.jpg",
    "role": "member",
    "status": "active",
    "created_at": "2026-03-01T08:00:00Z",
    "updated_at": "2026-03-15T12:00:00Z"
  }
}
```

**错误响应 (403):**

```json
{
  "code": 40301,
  "message": "权限不足"
}
```

---

### 2.3 修改用户状态

`PUT /api/v1/users/:id/status`

**权限:** `admin`

**请求参数:**

| 字段   | 类型   | 必填 | 说明                                 |
| ------ | ------ | ---- | ------------------------------------ |
| status | string | 是   | 目标状态: `active`/`disabled`/`banned` |

**请求示例:**

```json
{
  "status": "disabled"
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 5,
    "status": "disabled",
    "updated_at": "2026-03-21T10:30:00Z"
  }
}
```

---

### 2.4 修改用户角色

`PUT /api/v1/users/:id/roles`

**权限:** `super_admin`

**请求参数:**

| 字段     | 类型    | 必填 | 说明       |
| -------- | ------- | ---- | ---------- |
| role_ids | []int   | 是   | 角色ID数组 |

**请求示例:**

```json
{
  "role_ids": [2, 3]
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 5,
    "roles": [
      { "id": 2, "name": "editor" },
      { "id": 3, "name": "author" }
    ],
    "updated_at": "2026-03-21T10:35:00Z"
  }
}
```

---

### 2.5 获取当前用户信息

`GET /api/v1/users/me`

**权限:** `member+`（所有已登录用户）

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 1,
    "username": "zhangsan",
    "email": "zhangsan@example.com",
    "display_name": "张三",
    "avatar_url": "https://cdn.example.com/avatars/1.jpg",
    "role": "member",
    "status": "active",
    "created_at": "2026-03-01T08:00:00Z",
    "updated_at": "2026-03-15T12:00:00Z"
  }
}
```

---

### 2.6 更新当前用户资料

`PUT /api/v1/users/me`

**权限:** `member+`

**请求参数:**

| 字段         | 类型   | 必填 | 说明     |
| ------------ | ------ | ---- | -------- |
| display_name | string | 否   | 显示名称 |
| avatar_url   | string | 否   | 头像地址 |

**请求示例:**

```json
{
  "display_name": "张三丰",
  "avatar_url": "https://cdn.example.com/avatars/new.jpg"
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 1,
    "username": "zhangsan",
    "display_name": "张三丰",
    "avatar_url": "https://cdn.example.com/avatars/new.jpg",
    "updated_at": "2026-03-21T11:00:00Z"
  }
}
```

---

## 3. 内容管理 - 后台 (Admin Contents)

### 3.1 获取内容列表

`GET /api/v1/admin/contents`

**权限:** `editor+`

**查询参数:**

| 参数        | 类型   | 必填 | 说明                                        |
| ----------- | ------ | ---- | ------------------------------------------- |
| type        | string | 否   | 内容类型筛选                                |
| status      | string | 否   | 状态筛选: `draft`/`reviewing`/`published`/`archived` |
| author_id   | int    | 否   | 按作者筛选                                  |
| category_id | int    | 否   | 按分类筛选                                  |
| keyword     | string | 否   | 搜索关键词（匹配标题或正文）                |
| page        | int    | 否   | 页码                                        |
| per_page    | int    | 否   | 每页条数                                    |

**请求示例:**

```
GET /api/v1/admin/contents?type=article&status=published&page=1&per_page=10
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": [
    {
      "id": 42,
      "title": "Golang 性能优化指南",
      "slug": "golang-performance-guide",
      "type": "article",
      "status": "published",
      "render_mode": "markdown",
      "language": "zh-CN",
      "visibility": "public",
      "author": {
        "id": 3,
        "username": "lisi",
        "display_name": "李四"
      },
      "categories": [
        { "id": 1, "name": "技术", "slug": "tech" }
      ],
      "tags": [
        { "id": 5, "name": "Golang" },
        { "id": 12, "name": "性能优化" }
      ],
      "published_at": "2026-03-20T09:00:00Z",
      "created_at": "2026-03-18T14:00:00Z",
      "updated_at": "2026-03-20T09:00:00Z"
    }
  ],
  "meta": {
    "page": 1,
    "per_page": 10,
    "total": 128
  }
}
```

---

### 3.2 创建内容

`POST /api/v1/admin/contents`

**权限:** `author+`

**请求参数:**

| 字段          | 类型     | 必填 | 说明                                          |
| ------------- | -------- | ---- | --------------------------------------------- |
| title         | string   | 是   | 标题                                          |
| slug          | string   | 是   | URL 别名，全局唯一                            |
| type          | string   | 是   | 内容类型，如 `article`/`page`/`tutorial`      |
| render_mode   | string   | 否   | 渲染模式: `markdown`，默认 `markdown`         |
| language      | string   | 否   | 语言代码，默认 `zh-CN`                        |
| seo_meta      | object   | 否   | SEO 元数据                                    |
| category_ids  | []int    | 否   | 分类ID数组                                    |
| tag_ids       | []int    | 否   | 标签ID数组                                    |
| visibility    | string   | 否   | 可见性: `public`/`member_only`/`paid`，默认 `public` |
| access_policy | object   | 否   | 访问策略配置                                  |

**请求示例:**

```json
{
  "title": "Golang 性能优化指南",
  "slug": "golang-performance-guide",
  "type": "article",
  "render_mode": "markdown",
  "language": "zh-CN",
  "seo_meta": {
    "title": "Golang 性能优化完全指南 | CMS",
    "description": "深入了解 Golang 性能优化的各种技巧和最佳实践",
    "keywords": ["golang", "性能优化", "编程"]
  },
  "category_ids": [1, 3],
  "tag_ids": [5, 12],
  "visibility": "public",
  "access_policy": {
    "require_subscription": false
  }
}
```

**成功响应 (201):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 43,
    "title": "Golang 性能优化指南",
    "slug": "golang-performance-guide",
    "type": "article",
    "status": "draft",
    "render_mode": "markdown",
    "language": "zh-CN",
    "visibility": "public",
    "author": {
      "id": 3,
      "username": "lisi",
      "display_name": "李四"
    },
    "seo_meta": {
      "title": "Golang 性能优化完全指南 | CMS",
      "description": "深入了解 Golang 性能优化的各种技巧和最佳实践",
      "keywords": ["golang", "性能优化", "编程"]
    },
    "categories": [
      { "id": 1, "name": "技术", "slug": "tech" },
      { "id": 3, "name": "教程", "slug": "tutorials" }
    ],
    "tags": [
      { "id": 5, "name": "Golang" },
      { "id": 12, "name": "性能优化" }
    ],
    "created_at": "2026-03-21T11:00:00Z",
    "updated_at": "2026-03-21T11:00:00Z"
  }
}
```

**错误响应 (409):**

```json
{
  "code": 40901,
  "message": "Slug 已存在"
}
```

---

### 3.3 获取内容详情

`GET /api/v1/admin/contents/:id`

**权限:** `author`（仅限自己的内容）或 `editor+`

**路径参数:**

| 参数 | 类型 | 说明   |
| ---- | ---- | ------ |
| id   | int  | 内容ID |

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 42,
    "title": "Golang 性能优化指南",
    "slug": "golang-performance-guide",
    "type": "article",
    "status": "published",
    "render_mode": "markdown",
    "language": "zh-CN",
    "visibility": "public",
    "access_policy": {
      "require_subscription": false
    },
    "author": {
      "id": 3,
      "username": "lisi",
      "display_name": "李四"
    },
    "seo_meta": {
      "title": "Golang 性能优化完全指南 | CMS",
      "description": "深入了解 Golang 性能优化的各种技巧和最佳实践",
      "keywords": ["golang", "性能优化", "编程"]
    },
    "categories": [
      { "id": 1, "name": "技术", "slug": "tech" }
    ],
    "tags": [
      { "id": 5, "name": "Golang" },
      { "id": 12, "name": "性能优化" }
    ],
    "version": 3,
    "published_at": "2026-03-20T09:00:00Z",
    "created_at": "2026-03-18T14:00:00Z",
    "updated_at": "2026-03-20T09:00:00Z"
  }
}
```

**错误响应 (404):**

```json
{
  "code": 40401,
  "message": "内容不存在"
}
```

---

### 3.4 更新内容元数据

`PUT /api/v1/admin/contents/:id`

**权限:** `author`（仅限自己的内容）或 `editor+`

**请求参数:**

| 字段          | 类型     | 必填 | 说明                       |
| ------------- | -------- | ---- | -------------------------- |
| title         | string   | 否   | 标题                       |
| slug          | string   | 否   | URL 别名                   |
| render_mode   | string   | 否   | 渲染模式                   |
| language      | string   | 否   | 语言代码                   |
| seo_meta      | object   | 否   | SEO 元数据                 |
| category_ids  | []int    | 否   | 分类ID数组                 |
| tag_ids       | []int    | 否   | 标签ID数组                 |
| visibility    | string   | 否   | 可见性                     |
| access_policy | object   | 否   | 访问策略                   |

**请求示例:**

```json
{
  "title": "Golang 性能优化完全指南（修订版）",
  "seo_meta": {
    "title": "Golang 性能优化完全指南（修订版）",
    "description": "最新修订，涵盖 Go 1.22 新特性"
  },
  "tag_ids": [5, 12, 20]
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 42,
    "title": "Golang 性能优化完全指南（修订版）",
    "slug": "golang-performance-guide",
    "version": 4,
    "updated_at": "2026-03-21T12:00:00Z"
  }
}
```

---

### 3.5 内容状态变更

`PUT /api/v1/admin/contents/:id/status`

**权限:** `editor+`

状态流转遵循状态机规则：

- `draft` -> `reviewing`
- `reviewing` -> `published` | `draft`
- `published` -> `archived` | `draft`
- `archived` -> `draft`

**请求参数:**

| 字段   | 类型   | 必填 | 说明                                              |
| ------ | ------ | ---- | ------------------------------------------------- |
| status | string | 是   | 目标状态: `draft`/`reviewing`/`published`/`archived` |

**请求示例:**

```json
{
  "status": "published"
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 42,
    "status": "published",
    "published_at": "2026-03-21T12:30:00Z",
    "updated_at": "2026-03-21T12:30:00Z"
  }
}
```

**错误响应 (422):**

```json
{
  "code": 42201,
  "message": "内容状态流转非法，不允许从 draft 直接变更为 published"
}
```

---

### 3.6 删除内容（软删除）

`DELETE /api/v1/admin/contents/:id`

**权限:** `admin+`

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": null
}
```

---

### 3.7 获取内容版本列表

`GET /api/v1/admin/contents/:id/versions`

**权限:** `editor+`

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": [
    {
      "version": 4,
      "title": "Golang 性能优化完全指南（修订版）",
      "operator": {
        "id": 3,
        "username": "lisi",
        "display_name": "李四"
      },
      "changes_summary": "更新标题和 SEO 元数据",
      "created_at": "2026-03-21T12:00:00Z"
    },
    {
      "version": 3,
      "title": "Golang 性能优化指南",
      "operator": {
        "id": 3,
        "username": "lisi",
        "display_name": "李四"
      },
      "changes_summary": "新增标签",
      "created_at": "2026-03-20T09:00:00Z"
    }
  ],
  "meta": {
    "page": 1,
    "per_page": 20,
    "total": 4
  }
}
```

---

### 3.8 版本回滚

`POST /api/v1/admin/contents/:id/rollback`

**权限:** `editor+`

**请求参数:**

| 字段    | 类型 | 必填 | 说明         |
| ------- | ---- | ---- | ------------ |
| version | int  | 是   | 目标版本号   |

**请求示例:**

```json
{
  "version": 2
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 42,
    "title": "Golang 性能优化指南",
    "version": 5,
    "rollback_from": 4,
    "rollback_to": 2,
    "updated_at": "2026-03-21T13:00:00Z"
  }
}
```

---

## 4. Markdown 正文接口

### 4.1 获取原始 Markdown 正文

`GET /api/v1/admin/contents/:id/markdown`

**权限:** `editor+`

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "content_id": 42,
    "content": "# 引言\n\nGolang 作为一门高性能编程语言...\n\n![Go 性能基准测试结果](https://cdn.example.com/images/go-bench.png)\n\n```go\nfunc main() {\n    fmt.Println(\"Hello\")\n}\n```\n\n<!-- paid -->\n## 高级优化技巧\n\n这部分内容需要订阅后查看...\n<!-- /paid -->",
    "version": 5,
    "updated_at": "2026-03-21T13:00:00Z"
  }
}
```

---

### 4.2 保存 Markdown 正文

`PUT /api/v1/admin/contents/:id/markdown`

**权限:** `editor+`

全量覆盖保存，提交的 Markdown 内容将完全替换已有正文。

**请求参数:**

| 字段      | 类型    | 必填 | 说明                                  |
| --------- | ------- | ---- | ------------------------------------- |
| content   | string  | 是   | Markdown 正文内容                     |
| auto_save | boolean | 否   | 是否为自动保存，默认 `false`          |

**请求示例:**

```json
{
  "content": "# 引言\n\nGolang 作为一门高性能编程语言，被广泛用于后端服务开发。\n\n> **Tip:** 建议使用 Go 1.22 以上版本\n\n<!-- paid -->\n## 付费章节\n\n详细的性能优化方案...\n<!-- /paid -->",
  "auto_save": false
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "content_id": 42,
    "version": 6,
    "word_count": 1250,
    "updated_at": "2026-03-21T14:00:00Z"
  }
}
```

---

### 4.3 上传 Markdown 图片

`POST /api/v1/admin/contents/:id/markdown/upload-image`

**权限:** `editor+`

**请求类型:** `multipart/form-data`

| 字段 | 类型 | 必填 | 说明               |
| ---- | ---- | ---- | ------------------ |
| file | file | 是   | 图片文件           |

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "url": "https://cdn.example.com/uploads/2026/03/21/abc123.webp",
    "width": 1200,
    "height": 800,
    "size": 156432,
    "mime_type": "image/webp"
  }
}
```

**错误响应 (500):**

```json
{
  "code": 50002,
  "message": "文件存储失败"
}
```

---

## 5. 内容公开接口 (Public Contents)

### 5.1 获取公开内容列表

`GET /api/v1/contents`

**权限:** 公开，无需鉴权。仅返回已发布（`published`）的内容。

**查询参数:**

| 参数          | 类型   | 必填 | 说明             |
| ------------- | ------ | ---- | ---------------- |
| type          | string | 否   | 内容类型筛选     |
| category_slug | string | 否   | 分类 slug 筛选   |
| tag_slug      | string | 否   | 标签 slug 筛选   |
| page          | int    | 否   | 页码             |
| per_page      | int    | 否   | 每页条数         |

**请求示例:**

```
GET /api/v1/contents?type=article&category_slug=tech&page=1&per_page=10
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": [
    {
      "id": 42,
      "title": "Golang 性能优化指南",
      "slug": "golang-performance-guide",
      "type": "article",
      "visibility": "public",
      "excerpt": "深入了解 Golang 性能优化的各种技巧...",
      "cover_image": "https://cdn.example.com/covers/42.jpg",
      "author": {
        "display_name": "李四",
        "avatar_url": "https://cdn.example.com/avatars/3.jpg"
      },
      "categories": [
        { "name": "技术", "slug": "tech" }
      ],
      "tags": [
        { "name": "Golang" },
        { "name": "性能优化" }
      ],
      "reaction_count": { "like": 128, "dislike": 3 },
      "comment_count": 25,
      "published_at": "2026-03-20T09:00:00Z"
    }
  ],
  "meta": {
    "page": 1,
    "per_page": 10,
    "total": 58
  }
}
```

---

### 5.2 获取公开内容详情

`GET /api/v1/contents/:slug`

**权限:** 公开（`public` 内容无需鉴权，`member_only` / `paid` 内容需验证访问权限）

**路径参数:**

| 参数 | 类型   | 说明        |
| ---- | ------ | ----------- |
| slug | string | 内容 slug   |

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 42,
    "title": "Golang 性能优化指南",
    "slug": "golang-performance-guide",
    "type": "article",
    "render_mode": "markdown",
    "visibility": "public",
    "language": "zh-CN",
    "seo_meta": {
      "title": "Golang 性能优化完全指南 | CMS",
      "description": "深入了解 Golang 性能优化的各种技巧和最佳实践",
      "keywords": ["golang", "性能优化", "编程"]
    },
    "author": {
      "display_name": "李四",
      "avatar_url": "https://cdn.example.com/avatars/3.jpg"
    },
    "categories": [
      { "name": "技术", "slug": "tech" }
    ],
    "tags": [
      { "name": "Golang" },
      { "name": "性能优化" }
    ],
    "markdown": "# 引言\n\nGolang 作为一门高性能编程语言...",
    "reaction_count": { "like": 128, "dislike": 3 },
    "comment_count": 25,
    "published_at": "2026-03-20T09:00:00Z"
  }
}
```

**错误响应 (422) - 需要订阅:**

```json
{
  "code": 42202,
  "message": "订阅未生效，无权访问付费内容"
}
```

---

### 5.3 获取过滤后的 Markdown 正文

`GET /api/v1/contents/:slug/markdown`

**权限:** 公开（未登录用户仅获取免费内容；已登录用户根据订阅状态过滤付费内容）

根据当前用户的订阅状态，自动过滤 Markdown 中的访问控制标签，返回用户有权查看的内容。未授权的付费区域将被替换为提示信息。

**路径参数:**

| 参数 | 类型   | 说明        |
| ---- | ------ | ----------- |
| slug | string | 内容 slug   |

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "content_id": 42,
    "markdown": "# 引言\n\nGolang 作为一门高性能编程语言...\n\n> 以下内容需要订阅后查看",
    "has_paid_content": true,
    "access": {
      "is_logged_in": true,
      "has_recurring": false,
      "has_one_time": false,
      "tier": "",
      "remaining_days": 0
    }
  }
}
```

**错误响应 (422):**

```json
{
  "code": 42203,
  "message": "Markdown 付费内容访问权限不足"
}
```

---

## 6. 内容预览 (Preview)

### 6.1 预览内容

`GET /api/v1/admin/contents/:id/preview`

**权限:** `editor+`

可通过 `as_role` 参数模拟不同角色查看效果。

**查询参数:**

| 参数    | 类型   | 必填 | 说明                                   |
| ------- | ------ | ---- | -------------------------------------- |
| as_role | string | 否   | 模拟角色: `member`/`guest`/`paid_user` |

**请求示例:**

```
GET /api/v1/admin/contents/42/preview?as_role=guest
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 42,
    "title": "Golang 性能优化指南",
    "slug": "golang-performance-guide",
    "status": "draft",
    "preview_as": "guest",
    "markdown": "# 引言\n\nGolang 作为一门高性能编程语言...\n\n> 以下内容需要订阅后查看",
    "has_paid_content": true,
    "rendered_at": "2026-03-21T15:00:00Z"
  }
}
```

---

## 7. 媒体管理 (Media)

### 7.1 上传媒体文件

`POST /api/v1/media`

**权限:** `author+`

**请求类型:** `multipart/form-data`

| 字段        | 类型   | 必填 | 说明                         |
| ----------- | ------ | ---- | ---------------------------- |
| file        | file   | 是   | 文件                         |
| alt_text    | string | 否   | 替代文本                     |
| description | string | 否   | 文件描述                     |

**成功响应 (201):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 156,
    "filename": "banner.webp",
    "original_name": "首页横幅.png",
    "mime_type": "image/webp",
    "size": 245760,
    "url": "https://cdn.example.com/media/2026/03/21/banner.webp",
    "width": 1920,
    "height": 480,
    "alt_text": "首页横幅图",
    "uploader": {
      "id": 3,
      "username": "lisi"
    },
    "created_at": "2026-03-21T15:30:00Z"
  }
}
```

**错误响应 (500):**

```json
{
  "code": 50002,
  "message": "文件存储失败"
}
```

---

### 7.2 获取媒体列表

`GET /api/v1/media`

**权限:** `author+`

**查询参数:**

| 参数      | 类型   | 必填 | 说明                     |
| --------- | ------ | ---- | ------------------------ |
| page      | int    | 否   | 页码                     |
| per_page  | int    | 否   | 每页条数                 |
| mime_type | string | 否   | MIME 类型筛选，如 `image` |

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": [
    {
      "id": 156,
      "filename": "banner.webp",
      "original_name": "首页横幅.png",
      "mime_type": "image/webp",
      "size": 245760,
      "url": "https://cdn.example.com/media/2026/03/21/banner.webp",
      "width": 1920,
      "height": 480,
      "created_at": "2026-03-21T15:30:00Z"
    }
  ],
  "meta": {
    "page": 1,
    "per_page": 20,
    "total": 342
  }
}
```

---

### 7.3 获取媒体详情

`GET /api/v1/media/:id`

**权限:** `author+`

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 156,
    "filename": "banner.webp",
    "original_name": "首页横幅.png",
    "mime_type": "image/webp",
    "size": 245760,
    "url": "https://cdn.example.com/media/2026/03/21/banner.webp",
    "width": 1920,
    "height": 480,
    "alt_text": "首页横幅图",
    "description": "用于首页轮播的横幅图",
    "uploader": {
      "id": 3,
      "username": "lisi",
      "display_name": "李四"
    },
    "created_at": "2026-03-21T15:30:00Z",
    "updated_at": "2026-03-21T15:30:00Z"
  }
}
```

---

### 7.4 删除媒体文件

`DELETE /api/v1/media/:id`

**权限:** `author`（仅限自己上传的）或 `admin`

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": null
}
```

**错误响应 (404):**

```json
{
  "code": 40402,
  "message": "媒体不存在"
}
```

---

### 7.5 访问受限文件

`GET /api/v1/media/:id/file`

**权限:** 根据关联内容的访问策略动态判断

返回文件二进制流，Content-Type 为对应 MIME 类型。

**成功响应 (200):** 返回文件内容（二进制流）

**错误响应 (422):**

```json
{
  "code": 42202,
  "message": "订阅未生效，无权访问该文件"
}
```

---

## 8. 分类与标签 (Categories & Tags)

### 8.1 获取公开分类列表

`GET /api/v1/categories`

**权限:** 公开

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": [
    {
      "id": 1,
      "name": "技术",
      "slug": "tech",
      "description": "技术相关文章",
      "parent_id": null,
      "sort_order": 0,
      "post_count": 42
    },
    {
      "id": 2,
      "name": "前端开发",
      "slug": "frontend",
      "description": "前端相关内容",
      "parent_id": 1,
      "sort_order": 1,
      "post_count": 18
    }
  ]
}
```

---

### 8.2 创建分类

`POST /api/v1/admin/categories`

**权限:** `admin+`

**请求参数:**

| 字段        | 类型   | 必填 | 说明           |
| ----------- | ------ | ---- | -------------- |
| name        | string | 是   | 分类名称       |
| slug        | string | 是   | URL 别名       |
| description | string | 否   | 分类描述       |
| parent_id   | int    | 否   | 父分类ID       |
| sort_order  | int    | 否   | 排序值，默认 0 |

**请求示例:**

```json
{
  "name": "后端开发",
  "slug": "backend",
  "description": "后端技术与架构",
  "parent_id": 1,
  "sort_order": 2
}
```

**成功响应 (201):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 5,
    "name": "后端开发",
    "slug": "backend",
    "description": "后端技术与架构",
    "parent_id": 1,
    "sort_order": 2,
    "created_at": "2026-03-21T16:00:00Z"
  }
}
```

---

### 8.3 更新分类

`PUT /api/v1/admin/categories/:id`

**权限:** `admin+`

**请求示例:**

```json
{
  "name": "后端架构",
  "description": "后端架构设计与实践"
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 5,
    "name": "后端架构",
    "slug": "backend",
    "description": "后端架构设计与实践",
    "parent_id": 1,
    "sort_order": 2,
    "updated_at": "2026-03-21T16:10:00Z"
  }
}
```

---

### 8.4 删除分类

`DELETE /api/v1/admin/categories/:id`

**权限:** `admin+`

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": null
}
```

---

### 8.5 获取公开标签列表

`GET /api/v1/tags`

**权限:** 公开

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": [
    {
      "id": 5,
      "name": "Golang",
      "slug": "golang",
      "post_count": 23
    },
    {
      "id": 12,
      "name": "性能优化",
      "slug": "performance",
      "post_count": 15
    }
  ]
}
```

---

### 8.6 创建标签

`POST /api/v1/admin/tags`

**权限:** `editor+`

**请求参数:**

| 字段 | 类型   | 必填 | 说明     |
| ---- | ------ | ---- | -------- |
| name | string | 是   | 标签名称 |
| slug | string | 是   | URL 别名 |

**请求示例:**

```json
{
  "name": "微服务",
  "slug": "microservices"
}
```

**成功响应 (201):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 25,
    "name": "微服务",
    "slug": "microservices",
    "created_at": "2026-03-21T16:20:00Z"
  }
}
```

---

### 8.7 删除标签

`DELETE /api/v1/admin/tags/:id`

**权限:** `admin+`

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": null
}
```

---

## 9. 评论管理 (Comments)

### 9.1 获取内容评论列表（公开）

`GET /api/v1/contents/:slug/comments`

**权限:** 公开，仅返回已审核通过（`approved`）的评论。

**查询参数:**

| 参数     | 类型 | 必填 | 说明     |
| -------- | ---- | ---- | -------- |
| page     | int  | 否   | 页码     |
| per_page | int  | 否   | 每页条数 |

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": [
    {
      "id": 301,
      "body": "这篇文章写得非常好，学到了很多！",
      "author": {
        "id": 10,
        "display_name": "王五",
        "avatar_url": "https://cdn.example.com/avatars/10.jpg"
      },
      "guest_name": null,
      "parent_id": null,
      "created_at": "2026-03-20T18:00:00Z"
    },
    {
      "id": 305,
      "body": "感谢分享！请问有没有相关的源码仓库？",
      "author": null,
      "guest_name": "匿名访客",
      "parent_id": 301,
      "created_at": "2026-03-21T08:00:00Z"
    }
  ],
  "meta": {
    "page": 1,
    "per_page": 20,
    "total": 25
  }
}
```

---

### 9.2 发表评论

`POST /api/v1/contents/:slug/comments`

**权限:** 公开（未登录用户需提供 guest_name 和 guest_email）

**请求参数:**

| 字段        | 类型   | 必填 | 说明                       |
| ----------- | ------ | ---- | -------------------------- |
| body        | string | 是   | 评论内容                   |
| parent_id   | int    | 否   | 父评论ID（用于回复）       |
| guest_name  | string | 否   | 游客昵称（未登录时必填）   |
| guest_email | string | 否   | 游客邮箱（未登录时必填）   |

**请求示例（已登录用户）:**

```json
{
  "body": "这篇文章写得非常好，学到了很多！"
}
```

**请求示例（游客）:**

```json
{
  "body": "感谢分享！请问有没有相关的源码仓库？",
  "parent_id": 301,
  "guest_name": "匿名访客",
  "guest_email": "guest@example.com"
}
```

**成功响应 (201):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 310,
    "body": "这篇文章写得非常好，学到了很多！",
    "status": "pending",
    "author": {
      "id": 10,
      "display_name": "王五"
    },
    "created_at": "2026-03-21T16:30:00Z"
  }
}
```

---

### 9.3 后台评论列表

`GET /api/v1/admin/comments`

**权限:** `editor+`

**查询参数:**

| 参数       | 类型   | 必填 | 说明                                        |
| ---------- | ------ | ---- | ------------------------------------------- |
| status     | string | 否   | 状态筛选: `pending`/`approved`/`rejected`   |
| content_id | int    | 否   | 按内容筛选                                  |
| page       | int    | 否   | 页码                                        |
| per_page   | int    | 否   | 每页条数                                    |

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": [
    {
      "id": 310,
      "body": "这篇文章写得非常好，学到了很多！",
      "status": "pending",
      "content": {
        "id": 42,
        "title": "Golang 性能优化指南",
        "slug": "golang-performance-guide"
      },
      "author": {
        "id": 10,
        "display_name": "王五"
      },
      "guest_name": null,
      "guest_email": null,
      "ip_address": "192.168.1.100",
      "created_at": "2026-03-21T16:30:00Z"
    }
  ],
  "meta": {
    "page": 1,
    "per_page": 20,
    "total": 156
  }
}
```

---

### 9.4 审核评论

`PUT /api/v1/admin/comments/:id/status`

**权限:** `editor+`

**请求参数:**

| 字段   | 类型   | 必填 | 说明                            |
| ------ | ------ | ---- | ------------------------------- |
| status | string | 是   | 目标状态: `approved`/`rejected` |

**请求示例:**

```json
{
  "status": "approved"
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 310,
    "status": "approved",
    "updated_at": "2026-03-21T17:00:00Z"
  }
}
```

---

### 9.5 删除评论

`DELETE /api/v1/admin/comments/:id`

**权限:** `editor+`

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": null
}
```

---

## 10. 互动反应 (Reactions)

### 10.1 点赞/踩（幂等切换）

`POST /api/v1/contents/:slug/reactions`

**权限:** `member+`

幂等操作：相同类型的重复请求为切换行为（取消后再次点击为重新添加）。若已点赞再提交踩，则自动切换。

**请求参数:**

| 字段 | 类型   | 必填 | 说明                    |
| ---- | ------ | ---- | ----------------------- |
| type | string | 是   | 反应类型: `like`/`dislike` |

**请求示例:**

```json
{
  "type": "like"
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "type": "like",
    "toggled": true,
    "reaction_count": {
      "like": 129,
      "dislike": 3
    }
  }
}
```

---

### 10.2 取消反应

`DELETE /api/v1/contents/:slug/reactions`

**权限:** `member+`

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "reaction_count": {
      "like": 128,
      "dislike": 3
    }
  }
}
```

---

### 10.3 获取当前用户反应状态

`GET /api/v1/contents/:slug/reactions/me`

**权限:** `member+`

**成功响应 (200) - 已有反应:**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "type": "like",
    "created_at": "2026-03-20T10:00:00Z"
  }
}
```

**成功响应 (200) - 无反应:**

```json
{
  "code": 0,
  "message": "success",
  "data": null
}
```

---

## 11. 订阅产品 (Subscription Products)

### 11.1 获取公开订阅产品列表

`GET /api/v1/subscription-products`

**权限:** 公开，仅返回状态为 `active` 的产品。

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": [
    {
      "id": 1,
      "name": "月度会员",
      "slug": "monthly-member",
      "description": "每月自动续费，享受所有付费内容访问权限",
      "price": 29.90,
      "currency": "CNY",
      "duration_days": 30,
      "features": [
        "无限访问付费文章",
        "专属会员评论标识",
        "优先获取新内容"
      ],
      "status": "active",
      "sort_order": 0
    },
    {
      "id": 2,
      "name": "年度会员",
      "slug": "yearly-member",
      "description": "一次性支付年费，享受最大折扣",
      "price": 199.00,
      "currency": "CNY",
      "duration_days": 365,
      "features": [
        "包含月度会员所有权益",
        "年度会员专属内容",
        "线下活动优先参与"
      ],
      "status": "active",
      "sort_order": 1
    }
  ]
}
```

---

### 11.2 创建订阅产品

`POST /api/v1/admin/subscription-products`

**权限:** `admin+`

**请求参数:**

| 字段          | 类型     | 必填 | 说明               |
| ------------- | -------- | ---- | ------------------ |
| name          | string   | 是   | 产品名称           |
| slug          | string   | 是   | URL 别名           |
| description   | string   | 否   | 产品描述           |
| price         | float    | 是   | 价格               |
| currency      | string   | 否   | 货币代码，默认 CNY |
| duration_days | int      | 是   | 有效天数           |
| features      | []string | 否   | 功能特性列表       |
| tier          | string   | 否   | 订阅等级: `basic`/`bronze`/`silver`/`gold`/`platinum`，留空表示免费 |
| sort_order    | int      | 否   | 排序值             |

**请求示例:**

```json
{
  "name": "季度会员",
  "slug": "quarterly-member",
  "description": "按季度付费，性价比之选",
  "price": 69.90,
  "currency": "CNY",
  "duration_days": 90,
  "tier": "silver",
  "features": ["包含月度会员所有权益", "季度专属折扣"],
  "sort_order": 1
}
```

**成功响应 (201):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 3,
    "name": "季度会员",
    "slug": "quarterly-member",
    "description": "按季度付费，性价比之选",
    "price": 69.90,
    "currency": "CNY",
    "duration_days": 90,
    "features": ["包含月度会员所有权益", "季度专属折扣"],
    "status": "active",
    "sort_order": 1,
    "created_at": "2026-03-21T17:30:00Z"
  }
}
```

---

### 11.3 更新订阅产品

`PUT /api/v1/admin/subscription-products/:id`

**权限:** `admin+`

**请求示例:**

```json
{
  "price": 59.90,
  "description": "限时优惠，按季度付费"
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 3,
    "name": "季度会员",
    "price": 59.90,
    "description": "限时优惠，按季度付费",
    "updated_at": "2026-03-21T17:45:00Z"
  }
}
```

---

### 11.4 切换订阅产品状态

`PUT /api/v1/admin/subscription-products/:id/status`

**权限:** `admin+`

**请求参数:**

| 字段   | 类型   | 必填 | 说明                        |
| ------ | ------ | ---- | --------------------------- |
| status | string | 是   | 目标状态: `active`/`inactive` |

**请求示例:**

```json
{
  "status": "inactive"
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 3,
    "status": "inactive",
    "updated_at": "2026-03-21T18:00:00Z"
  }
}
```

---

## 12. 订单与支付 (Orders & Payment)

### 12.1 创建订单

`POST /api/v1/orders`

**权限:** `member+`

**请求参数:**

| 字段            | 类型   | 必填 | 说明                               |
| --------------- | ------ | ---- | ---------------------------------- |
| product_id      | int    | 是   | 订阅产品ID                         |
| payment_channel | string | 是   | 支付渠道: `alipay`/`wechat_pay`   |
| return_url      | string | 否   | 支付完成后的回调地址               |

**请求示例:**

```json
{
  "product_id": 2,
  "payment_channel": "alipay",
  "return_url": "https://example.com/payment/callback"
}
```

**成功响应 (201):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "order_no": "ORD20260321180001",
    "product": {
      "id": 2,
      "name": "年度会员",
      "price": 199.00
    },
    "amount": 199.00,
    "currency": "CNY",
    "payment_channel": "alipay",
    "status": "pending",
    "payment_url": "https://openapi.alipay.com/gateway.do?...",
    "expires_at": "2026-03-21T18:30:00Z",
    "created_at": "2026-03-21T18:00:00Z"
  }
}
```

---

### 12.2 获取订单详情

`GET /api/v1/orders/:order_no`

**权限:** `member`（仅限自己的订单）或 `admin`

**路径参数:**

| 参数     | 类型   | 说明   |
| -------- | ------ | ------ |
| order_no | string | 订单号 |

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "order_no": "ORD20260321180001",
    "user": {
      "id": 1,
      "username": "zhangsan",
      "display_name": "张三"
    },
    "product": {
      "id": 2,
      "name": "年度会员",
      "duration_days": 365
    },
    "amount": 199.00,
    "currency": "CNY",
    "payment_channel": "alipay",
    "status": "paid",
    "paid_at": "2026-03-21T18:05:00Z",
    "created_at": "2026-03-21T18:00:00Z"
  }
}
```

---

### 12.3 后台订单列表

`GET /api/v1/admin/orders`

**权限:** `admin+`

**查询参数:**

| 参数            | 类型   | 必填 | 说明                                       |
| --------------- | ------ | ---- | ------------------------------------------ |
| status          | string | 否   | 状态: `pending`/`paid`/`expired`/`refunded` |
| payment_channel | string | 否   | 支付渠道筛选                               |
| user_id         | int    | 否   | 按用户筛选                                 |
| page            | int    | 否   | 页码                                       |
| per_page        | int    | 否   | 每页条数                                   |

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": [
    {
      "order_no": "ORD20260321180001",
      "user": {
        "id": 1,
        "username": "zhangsan",
        "display_name": "张三"
      },
      "product": {
        "id": 2,
        "name": "年度会员"
      },
      "amount": 199.00,
      "currency": "CNY",
      "payment_channel": "alipay",
      "status": "paid",
      "paid_at": "2026-03-21T18:05:00Z",
      "created_at": "2026-03-21T18:00:00Z"
    }
  ],
  "meta": {
    "page": 1,
    "per_page": 20,
    "total": 1024
  }
}
```

---

### 12.4 支付回调通知

`POST /api/v1/webhooks/payment`

**权限:** 无需 JWT，通过签名验证支付平台身份。

支付平台回调接口，用于接收支付结果通知。服务端需验证请求签名的合法性。

**请求示例（支付宝回调）:**

```json
{
  "trade_no": "2026032122001401234567890",
  "out_trade_no": "ORD20260321180001",
  "trade_status": "TRADE_SUCCESS",
  "total_amount": "199.00",
  "timestamp": "2026-03-21T18:05:00Z",
  "signature": "a1b2c3d4e5f6..."
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": null
}
```

---

### 12.5 获取当前用户订阅

`GET /api/v1/subscriptions/me`

**权限:** `member+`

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": [
    {
      "id": 88,
      "product": {
        "id": 2,
        "name": "年度会员"
      },
      "status": "active",
      "started_at": "2026-03-21T18:05:00Z",
      "expires_at": "2027-03-21T18:05:00Z",
      "order_no": "ORD20260321180001"
    }
  ]
}
```

---

### 12.6 获取当前用户访问权限信息

`GET /api/v1/subscriptions/me/access`

**权限:** `member+`

返回当前用户的订阅访问信息，用于前端判断 Markdown 付费内容的可见性。

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "is_logged_in": true,
    "has_recurring": true,
    "has_one_time": false,
    "tier": "gold",
    "remaining_days": 45
  }
}
```

**字段说明:**

| 字段           | 类型    | 说明                                        |
| -------------- | ------- | ------------------------------------------- |
| is_logged_in   | boolean | 是否已登录                                  |
| has_recurring   | boolean | 是否持有周期性订阅                          |
| has_one_time   | boolean | 是否持有一次性订阅                          |
| tier           | string  | 当前订阅等级，空字符串表示免费用户          |
| remaining_days | int     | 当前订阅剩余天数，无订阅时为 0              |

**Tier 等级排序（从低到高）:**

`(empty)` < `basic` < `bronze` < `silver` < `gold` < `platinum`

---

## 13. 站点配置 (Site Config)

### 13.1 获取配置列表

`GET /api/v1/admin/configs`

**权限:** `super_admin`

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": [
    {
      "key": "site_name",
      "value": "我的CMS站点",
      "type": "string",
      "description": "站点名称",
      "updated_at": "2026-03-01T00:00:00Z"
    },
    {
      "key": "site_description",
      "value": "一个基于 Golang 的内容管理系统",
      "type": "string",
      "description": "站点描述",
      "updated_at": "2026-03-01T00:00:00Z"
    },
    {
      "key": "comment_moderation",
      "value": true,
      "type": "boolean",
      "description": "评论是否需要审核",
      "updated_at": "2026-03-10T12:00:00Z"
    },
    {
      "key": "max_upload_size_mb",
      "value": 10,
      "type": "number",
      "description": "最大上传文件大小（MB）",
      "updated_at": "2026-03-01T00:00:00Z"
    }
  ]
}
```

---

### 13.2 更新配置项

`PUT /api/v1/admin/configs/:key`

**权限:** `super_admin`

**路径参数:**

| 参数 | 类型   | 说明   |
| ---- | ------ | ------ |
| key  | string | 配置键 |

**请求参数:**

| 字段  | 类型 | 必填 | 说明   |
| ----- | ---- | ---- | ------ |
| value | any  | 是   | 配置值 |

**请求示例:**

```json
{
  "value": "新站点名称"
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "key": "site_name",
    "value": "新站点名称",
    "updated_at": "2026-03-21T19:00:00Z"
  }
}
```

---

## 14. 内部接口 (Internal)

> 内部接口使用独立的密钥鉴权（非 JWT），仅供内部系统调用。

### 14.1 触发静态构建

`POST /api/v1/internal/build`

**鉴权:** 请求头 `X-Internal-Key: <internal_api_key>`

**请求参数:**

| 字段   | 类型   | 必填 | 说明                         |
| ------ | ------ | ---- | ---------------------------- |
| reason | string | 否   | 触发原因                     |
| scope  | string | 否   | 构建范围: `full`/`incremental`，默认 `incremental` |

**请求示例:**

```json
{
  "reason": "内容发布触发增量构建",
  "scope": "incremental"
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "build_id": "bld_20260321190001",
    "scope": "incremental",
    "status": "queued",
    "created_at": "2026-03-21T19:00:00Z"
  }
}
```

---

### 14.2 清除缓存

`POST /api/v1/internal/cache-purge`

**鉴权:** 请求头 `X-Internal-Key: <internal_api_key>`

**请求参数:**

| 字段    | 类型     | 必填 | 说明                                            |
| ------- | -------- | ---- | ----------------------------------------------- |
| targets | []string | 否   | 要清除的缓存目标，留空表示全部清除              |
| pattern | string   | 否   | 缓存键匹配模式，支持通配符                      |

**请求示例:**

```json
{
  "targets": ["content:42", "category:tech"],
  "pattern": "content:*"
}
```

**成功响应 (200):**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "purged_count": 15,
    "completed_at": "2026-03-21T19:01:00Z"
  }
}
```

---

## 附录

### A. Markdown 访问控制标签

在 Markdown 正文中，可通过 HTML 注释标签标记付费内容区域。前台接口 `GET /contents/:slug/markdown` 会根据用户的订阅状态自动过滤这些区域。

#### 标签语法

| 标签 | 说明 |
| ---- | ---- |
| 无标签 | 免费内容，所有用户可见 |
| `<!-- paid -->...<!-- /paid -->` | 需要周期性（recurring）订阅才可见 |
| `<!-- paid_once -->...<!-- /paid_once -->` | 需要一次性（one-time）订阅才可见 |
| `<!-- paid ttl=30d -->...<!-- /paid -->` | 需要订阅且剩余天数 >= 30 天才可见 |
| `<!-- paid tier=gold -->...<!-- /paid -->` | 需要 gold 及以上等级订阅才可见 |
| `<!-- paid tier=silver ttl=90d -->...<!-- /paid -->` | 需要 silver 及以上等级且剩余天数 >= 90 天才可见 |

#### 示例

```markdown
# 文章标题

这是所有人都能看到的免费内容。

<!-- paid -->
## 付费章节

这部分内容只有持有周期性订阅的用户才能看到。
<!-- /paid -->

<!-- paid_once -->
## 一次性购买内容

这部分内容只有一次性购买的用户才能看到。
<!-- /paid_once -->

<!-- paid tier=gold ttl=30d -->
## 高级会员专属

需要 gold 及以上等级、且订阅剩余 >= 30 天的用户才能看到。
<!-- /paid -->
```

#### 规则说明

1. 未被任何标签包裹的内容默认为免费内容，所有用户（包括未登录用户）均可访问
2. `paid` 标签要求用户持有有效的周期性订阅
3. `paid_once` 标签要求用户持有有效的一次性订阅
4. `ttl` 参数指定所需的最低剩余订阅天数，格式为数字 + `d`（天）
5. `tier` 参数指定所需的最低订阅等级，等级排序: `(empty)` < `basic` < `bronze` < `silver` < `gold` < `platinum`
6. `tier` 和 `ttl` 可组合使用，两个条件需同时满足
7. 未满足条件的付费区域在前台接口中将被替换为订阅提示信息

---

### B. 内容状态流转图

```
                +-----------+
                |   draft   |
                +-----+-----+
                      |
                      v
               +------+------+
          +--->| reviewing   |<---+
          |    +------+------+    |
          |           |           |
          |           v           |
          |    +------+------+    |
          +----+  published  +----+
               +------+------+
                      |
                      v
               +------+------+
               |  archived   |
               +------+------+
                      |
                      v
                  (回到 draft)
```

### C. HTTP 状态码对照

| HTTP 状态码 | 场景                     |
| ----------- | ------------------------ |
| 200         | 请求成功                 |
| 201         | 资源创建成功             |
| 400         | 请求参数错误             |
| 401         | 未认证 / Token 无效      |
| 403         | 权限不足                 |
| 404         | 资源不存在               |
| 409         | 资源冲突（如 Slug 重复） |
| 422         | 业务逻辑错误             |
| 429         | 请求频率超限             |
| 500         | 服务端内部错误           |

### D. 内容存储与 Git 同步

内容正文以 `.md` 文件形式存储在服务端。未来计划支持绑定创作者的 Git 仓库，实现内容的自动双向同步：

- 创作者可在本地 Git 仓库中编辑 Markdown 文件，推送后自动同步至 CMS
- CMS 后台编辑器中的修改也会自动提交至绑定的 Git 仓库
- 支持通过 Webhook 触发同步，确保内容实时一致

> **注意:** Git 同步功能目前处于规划阶段，后续版本将提供相关 API 接口。
