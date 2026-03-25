# CMS 测试计划

> 版本: v1.0
> 更新日期: 2026-03-22
> 适用范围: 单租户 CMS 系统后端 API 接口测试 + 前端功能测试

---

## 环境准备

```bash
# 基础变量
BASE_URL=http://localhost:8080/api/v1

# 第一步：注册测试用户并获取普通用户 TOKEN
REGISTER_RESP=$(curl -s -X POST $BASE_URL/auth/register \
  -H "Content-Type: application/json" \
  -d '{"username":"testuser","email":"test@example.com","password":"Test1234!"}')
echo $REGISTER_RESP

TOKEN=$(echo $REGISTER_RESP | jq -r '.data.access_token')
REFRESH_TOKEN=$(echo $REGISTER_RESP | jq -r '.data.refresh_token')

# 第二步：使用管理员账号登录获取 ADMIN_TOKEN（需提前在数据库中创建管理员账号）
ADMIN_RESP=$(curl -s -X POST $BASE_URL/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"admin@example.com","password":"Admin1234!"}')
echo $ADMIN_RESP

ADMIN_TOKEN=$(echo $ADMIN_RESP | jq -r '.data.access_token')

# 通用变量占位（在后续测试中会动态赋值）
CONTENT_ID=""
CONTENT_SLUG=""
CATEGORY_ID=""
TAG_ID=""
COMMENT_ID=""
MEDIA_UUID=""
PRODUCT_ID=""
ORDER_ID=""
USER_ID=""
```

> **依赖工具:** `curl`, `jq`
> **注意:** 以下测试用例按模块编排，部分用例有前置依赖，请按顺序执行或根据注释自行调整。

---

# 第一部分：后端接口测试（curl 测试用例）

---

## 1. 认证模块 (Auth)

### 1.1 注册

```bash
# 正常注册
# 预期: HTTP 201, code=0, data 包含 user/access_token/refresh_token
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/auth/register \
  -H "Content-Type: application/json" \
  -d '{"username":"testuser","email":"test@example.com","password":"Test1234!"}'
# 预期响应:
# {"code":0,"message":"success","data":{"user":{"id":...,"username":"testuser","email":"test@example.com","role":"member","status":"active"},"access_token":"...","refresh_token":"...","expires_in":3600}}
```

### 1.2 登录

```bash
# 正常登录并保存 TOKEN
LOGIN_RESP=$(curl -s -X POST $BASE_URL/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"test@example.com","password":"Test1234!"}')
echo $LOGIN_RESP

TOKEN=$(echo $LOGIN_RESP | jq -r '.data.access_token')
REFRESH_TOKEN=$(echo $LOGIN_RESP | jq -r '.data.refresh_token')

# 预期: HTTP 200, code=0, data 包含 access_token/refresh_token/expires_in
```

### 1.3 刷新令牌

```bash
# 使用 refresh_token 换取新的 access_token
# 前置: 需要先执行 1.2 获取 REFRESH_TOKEN
# 预期: HTTP 200, code=0, data 包含新的 access_token/refresh_token
REFRESH_RESP=$(curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/auth/refresh \
  -H "Content-Type: application/json" \
  -d "{\"refresh_token\":\"$REFRESH_TOKEN\"}")
echo $REFRESH_RESP

# 注意: 旧的 refresh_token 在使用后立即失效（令牌轮换机制）
TOKEN=$(echo $REFRESH_RESP | jq -r '.data.access_token')
REFRESH_TOKEN=$(echo $REFRESH_RESP | jq -r '.data.refresh_token')
```

### 1.4 登出

```bash
# 登出并作废 refresh_token
# 前置: 需要先执行 1.2 获取 TOKEN 和 REFRESH_TOKEN
# 预期: HTTP 200, code=0, data=null
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/auth/logout \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d "{\"refresh_token\":\"$REFRESH_TOKEN\"}"
```

### 1.5 错误场景

```bash
# 1.5.1 重复注册（邮箱已存在）
# 前置: 需要先执行 1.1
# 预期: HTTP 409, code=40901, message="邮箱已被注册"
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/auth/register \
  -H "Content-Type: application/json" \
  -d '{"username":"testuser2","email":"test@example.com","password":"Test1234!"}'

# 1.5.2 密码错误
# 预期: HTTP 401, code=40101, message="邮箱或密码错误"
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"test@example.com","password":"WrongPassword"}'

# 1.5.3 参数校验失败（密码过短）
# 预期: HTTP 400, code=40001, errors 包含 password 校验信息
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/auth/register \
  -H "Content-Type: application/json" \
  -d '{"username":"ab","email":"bad","password":"123"}'

# 1.5.4 刷新已失效的 token
# 预期: HTTP 401, code=40103, message="Token 无效或已过期"
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/auth/refresh \
  -H "Content-Type: application/json" \
  -d '{"refresh_token":"invalid_expired_token"}'

# 1.5.5 账户锁定（连续 5 次错误密码后触发）
# 预期: HTTP 429, code=42901
for i in {1..6}; do
  curl -s -X POST $BASE_URL/auth/login \
    -H "Content-Type: application/json" \
    -d '{"email":"test@example.com","password":"WrongPassword"}'
done
# 第 6 次应返回: {"code":42901,"message":"登录尝试过于频繁，账户已锁定 15 分钟"}
```

---

## 2. 用户模块 (Users)

### 2.1 获取当前用户

```bash
# 前置: 需要先执行 1.2 获取 TOKEN
# 预期: HTTP 200, code=0, data 包含当前用户信息
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET $BASE_URL/users/me \
  -H "Authorization: Bearer $TOKEN"
# 预期响应:
# {"code":0,"message":"success","data":{"id":...,"username":"testuser","email":"test@example.com","display_name":"","avatar_url":"","role":"member","status":"active",...}}
```

### 2.2 更新个人资料

```bash
# 前置: 需要先执行 1.2 获取 TOKEN
# 预期: HTTP 200, code=0, data 包含更新后的用户信息
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT $BASE_URL/users/me \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"display_name":"测试用户","avatar_url":"https://cdn.example.com/avatars/test.jpg"}'
# 预期响应:
# {"code":0,"message":"success","data":{"id":...,"display_name":"测试用户","avatar_url":"https://cdn.example.com/avatars/test.jpg",...}}
```

### 2.3 用户列表（管理员）

```bash
# 前置: 需要 ADMIN_TOKEN（admin 角色）
# 预期: HTTP 200, code=0, data 为用户数组，meta 包含分页信息
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/users?page=1&per_page=10&status=active" \
  -H "Authorization: Bearer $ADMIN_TOKEN"

# 带关键词搜索
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/users?keyword=test&role=member" \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 2.4 用户详情

```bash
# 前置: 需要 ADMIN_TOKEN，USER_ID 从 2.3 结果中获取
USER_ID=1
# 预期: HTTP 200, code=0, data 包含用户完整信息
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET $BASE_URL/users/$USER_ID \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 2.5 修改用户状态

```bash
# 前置: 需要 ADMIN_TOKEN，USER_ID 为目标用户
# 预期: HTTP 200, code=0
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT $BASE_URL/users/$USER_ID/status \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"status":"disabled"}'

# 恢复为 active
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT $BASE_URL/users/$USER_ID/status \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"status":"active"}'
```

### 2.6 修改用户角色

```bash
# 前置: 需要 super_admin 权限的 TOKEN
# 预期: HTTP 200, code=0, data 包含更新后的角色列表
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT $BASE_URL/users/$USER_ID/roles \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"roles":["editor","author"]}'
```

### 2.7 权限测试：非管理员访问管理接口

```bash
# 使用普通用户 TOKEN 访问用户列表
# 预期: HTTP 403, code=40301, message="权限不足"
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET "$BASE_URL/users?page=1" \
  -H "Authorization: Bearer $TOKEN"

# 使用普通用户 TOKEN 修改他人状态
# 预期: HTTP 403, code=40301
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT $BASE_URL/users/999/status \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"status":"disabled"}'
```

---

## 3. 内容模块 (Contents)

### 3.1 创建内容

```bash
# 前置: 需要 ADMIN_TOKEN（author+ 权限）
# 预期: HTTP 201, code=0, data 包含新创建的内容，status 为 "draft"
CREATE_RESP=$(curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/admin/contents \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{
    "title":"测试文章标题",
    "slug":"test-article-slug",
    "type":"article",
    "render_mode":"markdown",
    "language":"zh-CN",
    "visibility":"public",
    "category_ids":[],
    "tag_ids":[],
    "seo_meta":{
      "title":"测试文章 SEO 标题",
      "description":"测试文章描述",
      "keywords":["test","article"]
    }
  }')
echo $CREATE_RESP

CONTENT_ID=$(echo $CREATE_RESP | jq -r '.data.id')
CONTENT_SLUG=$(echo $CREATE_RESP | jq -r '.data.slug')
```

### 3.2 内容列表（管理端，带过滤）

```bash
# 前置: 需要 ADMIN_TOKEN（editor+ 权限）
# 预期: HTTP 200, code=0, data 为内容数组，meta 包含分页
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/admin/contents?page=1&per_page=10" \
  -H "Authorization: Bearer $ADMIN_TOKEN"

# 按状态过滤
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/admin/contents?status=draft&type=article" \
  -H "Authorization: Bearer $ADMIN_TOKEN"

# 按关键词搜索
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/admin/contents?keyword=测试" \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 3.3 获取内容详情

```bash
# 前置: 需要 ADMIN_TOKEN，CONTENT_ID 从 3.1 获取
# 预期: HTTP 200, code=0, data 包含内容完整信息
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/admin/contents/$CONTENT_ID \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 3.4 更新内容

```bash
# 前置: 需要 ADMIN_TOKEN，CONTENT_ID 从 3.1 获取
# 预期: HTTP 200, code=0, data 包含更新后的内容，version 递增
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/contents/$CONTENT_ID \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{
    "title":"测试文章标题（修订版）",
    "seo_meta":{
      "title":"测试文章 SEO 标题（修订版）",
      "description":"更新后的描述"
    }
  }'
```

### 3.5 更新内容状态（状态流转测试）

```bash
# 状态机: draft -> reviewing -> published -> archived -> draft
# 前置: 需要 ADMIN_TOKEN，CONTENT_ID 从 3.1 获取，当前状态为 draft

# 3.5.1 draft -> reviewing（合法）
# 预期: HTTP 200, code=0
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/contents/$CONTENT_ID/status \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"status":"reviewing"}'

# 3.5.2 reviewing -> published（合法）
# 预期: HTTP 200, code=0, data 包含 published_at
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/contents/$CONTENT_ID/status \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"status":"published"}'

# 3.5.3 published -> archived（合法）
# 预期: HTTP 200, code=0
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/contents/$CONTENT_ID/status \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"status":"archived"}'

# 3.5.4 archived -> draft（合法）
# 预期: HTTP 200, code=0
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/contents/$CONTENT_ID/status \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"status":"draft"}'

# 3.5.5 draft -> published（非法，跳过 reviewing）
# 预期: HTTP 422, code=42201, message 包含 "状态流转非法"
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/contents/$CONTENT_ID/status \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"status":"published"}'

# 3.5.6 draft -> archived（非法）
# 预期: HTTP 422, code=42201
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/contents/$CONTENT_ID/status \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"status":"archived"}'
```

### 3.6 删除内容

```bash
# 前置: 需要 ADMIN_TOKEN（admin+ 权限），先创建一条待删除的内容
DELETE_RESP=$(curl -s -X POST $BASE_URL/admin/contents \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"title":"待删除文章","slug":"to-be-deleted","type":"article"}')
DELETE_CONTENT_ID=$(echo $DELETE_RESP | jq -r '.data.id')

# 预期: HTTP 200, code=0, data=null
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X DELETE \
  $BASE_URL/admin/contents/$DELETE_CONTENT_ID \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 3.7 版本列表

```bash
# 前置: 需要 ADMIN_TOKEN，CONTENT_ID 从 3.1 获取（需有多个版本）
# 预期: HTTP 200, code=0, data 为版本数组
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/admin/contents/$CONTENT_ID/versions \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 3.8 版本回滚

```bash
# 前置: 需要 ADMIN_TOKEN，CONTENT_ID 从 3.1 获取，目标版本号从 3.7 获取
# 预期: HTTP 200, code=0, data 包含回滚后的内容，version 递增
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST \
  $BASE_URL/admin/contents/$CONTENT_ID/rollback \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"version":1}'
```

### 3.9 公开内容列表

```bash
# 无需鉴权，仅返回 published 状态的内容
# 预期: HTTP 200, code=0, data 为内容数组
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/contents?page=1&per_page=10"

# 按分类过滤
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/contents?category_slug=tech&type=article"

# 按标签过滤
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/contents?tag_slug=golang"
```

### 3.10 公开内容详情

```bash
# 前置: 需要一个已 published 的内容的 slug
# 预期: HTTP 200, code=0, data 包含内容详情及 markdown
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/contents/$CONTENT_SLUG

# 访问不存在的内容
# 预期: HTTP 404, code=40401
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/contents/non-existent-slug
```

---

## 4. Markdown 模块

### 4.1 保存 Markdown

```bash
# 前置: 需要 ADMIN_TOKEN，CONTENT_ID 从 3.1 获取
# 预期: HTTP 200, code=0, data 包含 version 和 content_hash
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/contents/$CONTENT_ID/markdown \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{
    "content":"# 测试文章\n\n这是正文内容。\n\n## 第二章\n\n更多内容...\n\n<!-- paid -->\n## 付费章节\n\n这是付费内容。\n<!-- /paid -->",
    "auto_save":false
  }'
```

### 4.2 获取 Markdown

```bash
# 前置: 需要 ADMIN_TOKEN，CONTENT_ID 从 3.1 获取
# 预期: HTTP 200, code=0, data.content 包含完整 Markdown 正文
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/admin/contents/$CONTENT_ID/markdown \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 4.3 上传图片

```bash
# 前置: 需要 ADMIN_TOKEN，CONTENT_ID 从 3.1 获取，需要一个测试图片文件
# 预期: HTTP 200, code=0, data 包含 url/width/height/size/mime_type
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST \
  $BASE_URL/admin/contents/$CONTENT_ID/markdown/upload-image \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -F "file=@/path/to/test-image.png"
```

### 4.4 公开获取 Markdown（含付费标签过滤）

```bash
# 前置: 需要一个已 published 且包含 <!-- paid --> 标签的内容
# 未登录用户访问 - 付费内容被替换为提示
# 预期: HTTP 200, code=0, data.has_paid_content=true, markdown 中付费部分被替换
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/contents/$CONTENT_SLUG/markdown

# 已登录但无订阅用户访问
# 预期: HTTP 200, data.access.has_recurring=false, 付费部分仍被替换
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/contents/$CONTENT_SLUG/markdown \
  -H "Authorization: Bearer $TOKEN"
```

---

## 5. 分类模块 (Categories)

### 5.1 公开分类列表

```bash
# 无需鉴权
# 预期: HTTP 200, code=0, data 为分类数组（含树形结构）
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET $BASE_URL/categories
```

### 5.2 创建分类

```bash
# 前置: 需要 ADMIN_TOKEN（admin+ 权限）
# 预期: HTTP 201, code=0, data 包含新分类信息
CREATE_CAT_RESP=$(curl -s -X POST $BASE_URL/admin/categories \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"name":"技术","slug":"tech","description":"技术相关文章","sort_order":0}')
echo $CREATE_CAT_RESP

CATEGORY_ID=$(echo $CREATE_CAT_RESP | jq -r '.data.id')
```

### 5.3 创建子分类

```bash
# 前置: 需要 ADMIN_TOKEN，CATEGORY_ID 从 5.2 获取
# 预期: HTTP 201, code=0, data.parent_id 等于 CATEGORY_ID
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/admin/categories \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d "{\"name\":\"前端开发\",\"slug\":\"frontend\",\"description\":\"前端相关内容\",\"parent_id\":$CATEGORY_ID,\"sort_order\":1}"
```

### 5.4 更新分类

```bash
# 前置: 需要 ADMIN_TOKEN，CATEGORY_ID 从 5.2 获取
# 预期: HTTP 200, code=0
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/categories/$CATEGORY_ID \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"name":"技术文章","slug":"tech"}'
```

### 5.5 删除分类

```bash
# 前置: 需要 ADMIN_TOKEN，先创建一个待删除的分类
DEL_CAT_RESP=$(curl -s -X POST $BASE_URL/admin/categories \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"name":"待删除分类","slug":"to-delete-cat"}')
DEL_CAT_ID=$(echo $DEL_CAT_RESP | jq -r '.data.id')

# 预期: HTTP 200, code=0, data=null
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X DELETE \
  $BASE_URL/admin/categories/$DEL_CAT_ID \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

---

## 6. 标签模块 (Tags)

### 6.1 公开标签列表

```bash
# 无需鉴权
# 预期: HTTP 200, code=0, data 为标签数组
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET $BASE_URL/tags
```

### 6.2 创建标签

```bash
# 前置: 需要 ADMIN_TOKEN（editor+ 权限）
# 预期: HTTP 201, code=0, data 包含新标签信息
CREATE_TAG_RESP=$(curl -s -X POST $BASE_URL/admin/tags \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"name":"Golang","slug":"golang"}')
echo $CREATE_TAG_RESP

TAG_ID=$(echo $CREATE_TAG_RESP | jq -r '.data.id')
```

### 6.3 更新标签

```bash
# 前置: 需要 ADMIN_TOKEN，TAG_ID 从 6.2 获取
# 预期: HTTP 200, code=0
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/tags/$TAG_ID \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"name":"Go语言","slug":"golang"}'
```

### 6.4 删除标签

```bash
# 前置: 需要 ADMIN_TOKEN，先创建一个待删除标签
DEL_TAG_RESP=$(curl -s -X POST $BASE_URL/admin/tags \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"name":"待删除标签","slug":"to-delete-tag"}')
DEL_TAG_ID=$(echo $DEL_TAG_RESP | jq -r '.data.id')

# 预期: HTTP 200, code=0, data=null
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X DELETE \
  $BASE_URL/admin/tags/$DEL_TAG_ID \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

---

## 7. 评论模块 (Comments)

### 7.1 获取评论列表

```bash
# 公开接口，仅返回 approved 状态的评论
# 前置: 需要一个已发布内容的 CONTENT_SLUG
# 预期: HTTP 200, code=0, data 为评论数组
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/contents/$CONTENT_SLUG/comments?page=1&per_page=20"
```

### 7.2 发表评论（已登录用户）

```bash
# 前置: 需要 TOKEN（member+ 权限），CONTENT_SLUG
# 预期: HTTP 201, code=0, data.status="pending"
COMMENT_RESP=$(curl -s -X POST $BASE_URL/contents/$CONTENT_SLUG/comments \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"body":"这篇文章写得很好！"}')
echo $COMMENT_RESP

COMMENT_ID=$(echo $COMMENT_RESP | jq -r '.data.id')
```

### 7.3 发表评论（游客）

```bash
# 无需鉴权，但需提供 guest_name 和 guest_email
# 预期: HTTP 201, code=0, data.guest_name="匿名访客"
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST \
  $BASE_URL/contents/$CONTENT_SLUG/comments \
  -H "Content-Type: application/json" \
  -d '{
    "body":"作为游客留言测试",
    "guest_name":"匿名访客",
    "guest_email":"guest@example.com"
  }'
```

### 7.4 审核评论（通过/拒绝）

```bash
# 前置: 需要 ADMIN_TOKEN（editor+ 权限），COMMENT_ID 从 7.2 获取

# 7.4.1 审核通过
# 预期: HTTP 200, code=0, data.status="approved"
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/comments/$COMMENT_ID/status \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"status":"approved"}'

# 7.4.2 审核拒绝（需先创建另一条评论）
# 预期: HTTP 200, code=0, data.status="rejected"
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/comments/$COMMENT_ID/status \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"status":"rejected"}'

# 后台评论列表（按状态过滤）
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/admin/comments?status=pending&page=1&per_page=10" \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 7.5 删除评论

```bash
# 前置: 需要 ADMIN_TOKEN（editor+ 权限），COMMENT_ID
# 预期: HTTP 200, code=0, data=null
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X DELETE \
  $BASE_URL/admin/comments/$COMMENT_ID \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

---

## 8. 互动模块 (Reactions)

### 8.1 点赞

```bash
# 前置: 需要 TOKEN（member+ 权限），CONTENT_SLUG 为已发布内容
# 预期: HTTP 200, code=0, data.type="like", data.reaction_count.like 递增
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST \
  $BASE_URL/contents/$CONTENT_SLUG/reactions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"type":"like"}'
```

### 8.2 取消点赞（重复请求同类型）

```bash
# 再次发送相同类型请求，切换为取消
# 预期: HTTP 200, code=0, data.toggled=true, like 数减少
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST \
  $BASE_URL/contents/$CONTENT_SLUG/reactions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"type":"like"}'

# 或使用 DELETE 方式取消
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X DELETE \
  $BASE_URL/contents/$CONTENT_SLUG/reactions \
  -H "Authorization: Bearer $TOKEN"
```

### 8.3 切换互动类型

```bash
# 先点赞
curl -s -X POST $BASE_URL/contents/$CONTENT_SLUG/reactions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"type":"like"}'

# 再切换为踩（自动取消赞，添加踩）
# 预期: HTTP 200, code=0, data.type="dislike"
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST \
  $BASE_URL/contents/$CONTENT_SLUG/reactions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"type":"dislike"}'
```

### 8.4 获取我的互动状态

```bash
# 前置: 需要 TOKEN，CONTENT_SLUG
# 预期: HTTP 200, code=0, data.type 为 "like" | "dislike" | null
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/contents/$CONTENT_SLUG/reactions/me \
  -H "Authorization: Bearer $TOKEN"
```

---

## 9. 媒体模块 (Media)

### 9.1 上传文件

```bash
# 前置: 需要 ADMIN_TOKEN（author+ 权限），需要一个测试文件
# 预期: HTTP 201, code=0, data 包含 id/filename/mime_type/url 等
UPLOAD_RESP=$(curl -s -X POST $BASE_URL/media \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -F "file=@/path/to/test-image.png" \
  -F "alt_text=测试图片")
echo $UPLOAD_RESP

MEDIA_UUID=$(echo $UPLOAD_RESP | jq -r '.data.uuid')
MEDIA_ID=$(echo $UPLOAD_RESP | jq -r '.data.id')
```

### 9.2 媒体列表

```bash
# 前置: 需要 ADMIN_TOKEN
# 预期: HTTP 200, code=0, data 为媒体文件数组
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/media?page=1&per_page=10" \
  -H "Authorization: Bearer $ADMIN_TOKEN"

# 按 MIME 类型过滤
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/media?mime_type=image" \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 9.3 媒体详情

```bash
# 前置: 需要 ADMIN_TOKEN，MEDIA_UUID 从 9.1 获取
# 预期: HTTP 200, code=0, data 包含文件完整信息
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/media/$MEDIA_UUID \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 9.4 删除媒体

```bash
# 前置: 需要 ADMIN_TOKEN，先上传一个待删除的文件
DEL_MEDIA_RESP=$(curl -s -X POST $BASE_URL/media \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -F "file=@/path/to/test-delete.png")
DEL_MEDIA_UUID=$(echo $DEL_MEDIA_RESP | jq -r '.data.uuid')

# 预期: HTTP 200, code=0, data=null
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X DELETE \
  $BASE_URL/media/$DEL_MEDIA_UUID \
  -H "Authorization: Bearer $ADMIN_TOKEN"

# 删除不存在的媒体
# 预期: HTTP 404, code=40402
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X DELETE \
  $BASE_URL/media/non-existent-uuid \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 9.5 访问受限文件

```bash
# 访问关联到付费内容的媒体文件（无订阅用户）
# 预期: HTTP 422, code=42202
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/media/$MEDIA_ID/file \
  -H "Authorization: Bearer $TOKEN"

# 无需鉴权的公开媒体文件
# 预期: HTTP 200, Content-Type 为对应 MIME 类型（返回二进制流）
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -o /dev/null -X GET \
  $BASE_URL/media/$MEDIA_ID/file
```

---

## 10. 订阅产品 (Products)

### 10.1 公开产品列表

```bash
# 无需鉴权
# 预期: HTTP 200, code=0, data 为产品数组
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET $BASE_URL/subscription-products
```

### 10.2 创建产品（管理端）

```bash
# 前置: 需要 ADMIN_TOKEN
# 预期: HTTP 201, code=0
PRODUCT_RESP=$(curl -s -X POST $BASE_URL/admin/subscription-products \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{
    "name":"月度会员",
    "description":"按月订阅，无限畅读所有付费内容",
    "type":"recurring",
    "price":2900,
    "currency":"CNY",
    "duration_days":30,
    "billing_cycle":"monthly",
    "tier":"premium",
    "status":"active"
  }')
echo $PRODUCT_RESP

PRODUCT_ID=$(echo $PRODUCT_RESP | jq -r '.data.id')
```

### 10.3 更新产品

```bash
# 前置: 需要 ADMIN_TOKEN，PRODUCT_ID 从 10.2 获取
# 预期: HTTP 200, code=0
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/subscription-products/$PRODUCT_ID \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{
    "name":"月度会员（促销价）",
    "price":1900,
    "description":"限时优惠，按月订阅"
  }'
```

### 10.4 更新产品状态

```bash
# 前置: 需要 ADMIN_TOKEN，PRODUCT_ID 从 10.2 获取
# 预期: HTTP 200, code=0
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/subscription-products/$PRODUCT_ID/status \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"status":"inactive"}'

# 恢复为 active
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/subscription-products/$PRODUCT_ID/status \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"status":"active"}'
```

---

## 11. 订单与支付 (Orders)

### 11.1 创建订单

```bash
# 前置: 需要 TOKEN（已登录用户），PRODUCT_ID 从 10.2 获取
# 预期: HTTP 201, code=0, data 包含 id/order_no/amount
ORDER_RESP=$(curl -s -X POST $BASE_URL/orders \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d "{\"product_id\":$PRODUCT_ID,\"payment_channel\":\"wechat\"}")
echo $ORDER_RESP

ORDER_ID=$(echo $ORDER_RESP | jq -r '.data.id')
ORDER_NO=$(echo $ORDER_RESP | jq -r '.data.order_no')
```

### 11.2 支付 Webhook（含签名验证）

```bash
# 模拟支付回调（实际场景中由支付渠道发起，需包含正确签名）
# 前置: 需要配置 Webhook 签名密钥
# 注意: 签名算法需参照支付渠道文档，以下仅为结构示例
# 预期: HTTP 200（签名验证通过则处理支付结果）
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST \
  $BASE_URL/webhooks/payment \
  -H "Content-Type: application/json" \
  -H "X-Webhook-Signature: sha256=YOUR_COMPUTED_SIGNATURE" \
  -d "{
    \"event\":\"payment.success\",
    \"order_no\":\"$ORDER_NO\",
    \"amount\":2900,
    \"paid_at\":\"2026-03-22T10:00:00Z\",
    \"transaction_id\":\"txn_mock_123456\"
  }"

# 签名错误的 Webhook
# 预期: HTTP 401 或 403
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST \
  $BASE_URL/webhooks/payment \
  -H "Content-Type: application/json" \
  -H "X-Webhook-Signature: sha256=invalid_signature" \
  -d '{"event":"payment.success","order_no":"FAKE","amount":100}'
```

### 11.3 我的订阅状态

```bash
# 前置: 需要 TOKEN
# 预期: HTTP 200, code=0, data 为订阅数组
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/subscriptions/me \
  -H "Authorization: Bearer $TOKEN"
```

### 11.4 我的访问权限

```bash
# 前置: 需要 TOKEN
# 预期: HTTP 200, code=0, data 包含 is_logged_in/has_recurring/tier 等
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/subscriptions/me/access \
  -H "Authorization: Bearer $TOKEN"
# 预期响应:
# {"code":0,"message":"success","data":{"is_logged_in":true,"has_recurring":false,"has_one_time":false,"tier":"","remaining_days":0}}
```

### 11.5 订单列表（管理端）

```bash
# 前置: 需要 ADMIN_TOKEN
# 预期: HTTP 200, code=0, data 为订单数组
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/admin/orders?page=1&per_page=10" \
  -H "Authorization: Bearer $ADMIN_TOKEN"

# 获取单个订单详情
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/admin/orders/$ORDER_ID \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

---

## 12. 站点配置 (Site Config)

### 12.1 获取配置列表

```bash
# 前置: 需要 ADMIN_TOKEN（super_admin 权限）
# 预期: HTTP 200, code=0, data 为配置项数组
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET $BASE_URL/admin/configs \
  -H "Authorization: Bearer $ADMIN_TOKEN"
# 预期响应:
# {"code":0,"message":"success","data":[{"key":"site_name","value":"My CMS","type":"string","description":"站点名称"},...]
```

### 12.2 更新配置

```bash
# 前置: 需要 ADMIN_TOKEN
# 预期: HTTP 200, code=0
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/configs/site_name \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"value":"我的 CMS 站点"}'
```

### 12.3 非 super_admin 访问测试

```bash
# 使用普通用户 TOKEN 访问配置接口
# 预期: HTTP 403, code=40301
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET $BASE_URL/admin/configs \
  -H "Authorization: Bearer $TOKEN"

# 使用普通 admin 修改配置（若需要 super_admin）
# 预期: HTTP 403, code=40301
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT $BASE_URL/admin/configs/site_name \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"value":"Hacked"}'
```

---

## 13. 审计日志 (Audit Logs)

### 13.1 审计日志列表

```bash
# 前置: 需要 ADMIN_TOKEN
# 预期: HTTP 200, code=0, data 为审计日志数组
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/admin/audit-logs?page=1&per_page=10" \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 13.2 按 action 过滤

```bash
# 预期: HTTP 200, code=0, data 中每条记录 action 匹配筛选值
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/admin/audit-logs?action=create&page=1&per_page=10" \
  -H "Authorization: Bearer $ADMIN_TOKEN"

curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/admin/audit-logs?action=update&page=1" \
  -H "Authorization: Bearer $ADMIN_TOKEN"

curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/admin/audit-logs?action=delete&page=1" \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 13.3 按 resource_type 过滤

```bash
# 预期: HTTP 200, code=0, data 中每条记录 resource_type 匹配
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/admin/audit-logs?resource_type=content&page=1" \
  -H "Authorization: Bearer $ADMIN_TOKEN"

curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  "$BASE_URL/admin/audit-logs?resource_type=user&page=1" \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

---

## 14. 主题管理 (Themes)

### 14.1 主题列表

```bash
# 前置: 需要 ADMIN_TOKEN
# 预期: HTTP 200, code=0, data 为主题数组，包含 is_active 标记
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET $BASE_URL/admin/themes \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 14.2 切换主题

```bash
# 前置: 需要 ADMIN_TOKEN，theme 名称从 14.1 获取
# 预期: HTTP 200, code=0
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT $BASE_URL/admin/themes/active \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"theme":"default"}'
```

### 14.3 获取模板文件

```bash
# 前置: 需要 ADMIN_TOKEN
# 获取模板目录树
# 预期: HTTP 200, code=0, data 为树形文件结构
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET $BASE_URL/admin/templates/ \
  -H "Authorization: Bearer $ADMIN_TOKEN"

# 获取特定模板文件内容
# 预期: HTTP 200, code=0, data 包含 content 和 language
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/admin/templates/layouts/base.html \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 14.4 保存模板文件

```bash
# 前置: 需要 ADMIN_TOKEN
# 预期: HTTP 200, code=0
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/templates/layouts/base.html \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"content":"<!DOCTYPE html><html><head><title>{{.Title}}</title></head><body>{{.Content}}</body></html>"}'
```

---

## 15. 静态构建 (Build)

### 15.1 触发全量构建

```bash
# 前置: 需要 ADMIN_TOKEN
# 预期: HTTP 200, code=0, data 包含 build_id 和 status
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/internal/build \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"full_rebuild":true,"content_ids":[]}'
```

### 15.2 触发增量构建

```bash
# 前置: 需要 ADMIN_TOKEN，CONTENT_ID 为要构建的特定内容
# 预期: HTTP 200, code=0, data 包含 build_id
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/internal/build \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d "{\"full_rebuild\":false,\"content_ids\":[$CONTENT_ID]}"
```

### 15.3 清除缓存

```bash
# 全量清除
# 前置: 需要 ADMIN_TOKEN
# 预期: HTTP 200, code=0
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/internal/cache-purge \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"keys":[],"purge_all":true}'

# 按 key 清除
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/internal/cache-purge \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"keys":["content:42","content:43"],"purge_all":false}'
```

---

## 16. 错误场景汇总

### 16.1 未认证访问

```bash
# 访问需要认证的接口但不提供 Token
# 预期: HTTP 401, code=40101, message="Token 缺失"
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET $BASE_URL/users/me

curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET $BASE_URL/admin/contents

curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/admin/contents \
  -H "Content-Type: application/json" \
  -d '{"title":"test","slug":"test","type":"article"}'
```

### 16.2 无权限访问

```bash
# 使用普通用户 Token 访问管理员接口
# 预期: HTTP 403, code=40301, message="权限不足"

# 普通用户访问用户管理
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET "$BASE_URL/users?page=1" \
  -H "Authorization: Bearer $TOKEN"

# 普通用户访问审计日志
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET "$BASE_URL/admin/audit-logs" \
  -H "Authorization: Bearer $TOKEN"

# 普通用户访问站点配置
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET "$BASE_URL/admin/configs" \
  -H "Authorization: Bearer $TOKEN"

# 普通用户删除内容
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X DELETE "$BASE_URL/admin/contents/1" \
  -H "Authorization: Bearer $TOKEN"
```

### 16.3 无效参数

```bash
# 缺少必填字段
# 预期: HTTP 400, code=40001, errors 包含具体字段校验信息
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/admin/contents \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{}'

# 无效的 JSON 格式
# 预期: HTTP 400
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/auth/login \
  -H "Content-Type: application/json" \
  -d 'not-valid-json'

# Slug 已存在
# 预期: HTTP 409, code=40901
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X POST $BASE_URL/admin/contents \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"title":"重复slug测试","slug":"test-article-slug","type":"article"}'
```

### 16.4 资源不存在

```bash
# 访问不存在的内容
# 预期: HTTP 404, code=40401
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/admin/contents/999999 \
  -H "Authorization: Bearer $ADMIN_TOKEN"

curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/contents/non-existent-slug-12345

# 访问不存在的媒体
# 预期: HTTP 404, code=40402
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/media/non-existent-uuid \
  -H "Authorization: Bearer $ADMIN_TOKEN"

# 访问不存在的用户
# 预期: HTTP 404
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X GET \
  $BASE_URL/users/999999 \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

### 16.5 状态流转非法

```bash
# draft 直接 -> published（跳过 reviewing）
# 前置: 创建一条 draft 状态内容
ILLEGAL_RESP=$(curl -s -X POST $BASE_URL/admin/contents \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"title":"非法状态测试","slug":"illegal-status-test","type":"article"}')
ILLEGAL_ID=$(echo $ILLEGAL_RESP | jq -r '.data.id')

# 预期: HTTP 422, code=42201
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/contents/$ILLEGAL_ID/status \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"status":"published"}'

# draft 直接 -> archived（非法）
# 预期: HTTP 422, code=42201
curl -s -w "\nHTTP_STATUS: %{http_code}\n" -X PUT \
  $BASE_URL/admin/contents/$ILLEGAL_ID/status \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"status":"archived"}'

# 清理
curl -s -X DELETE $BASE_URL/admin/contents/$ILLEGAL_ID \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

---

# 第二部分：前端测试计划

---

## 1. 页面渲染测试（手动测试 checklist）

### 1.1 首页 Feed (`/`)

- **路由:** `/`
- **前置条件:** 无（公开页面）
- **检查项:**
  - [ ] 页面正常加载，无白屏或报错
  - [ ] 文章列表正确显示，每篇文章包含标题、摘要、封面图、作者头像/名称
  - [ ] 分类和标签筛选器正常工作
  - [ ] 分页组件显示且点击后加载下一页数据
  - [ ] 点击文章卡片跳转到文章详情页
  - [ ] 点赞/评论数正确显示
  - [ ] 未登录时不显示个人相关操作入口

### 1.2 文章详情 (`/[slug]`)

- **路由:** `/[slug]`（如 `/golang-performance-guide`）
- **前置条件:** 需要有已发布的文章
- **检查项:**
  - [ ] 标题、作者信息、发布时间正确显示
  - [ ] Markdown 正文正确渲染（标题、代码块、图片、引用等）
  - [ ] 付费内容区域对未订阅用户显示提示信息而非原文
  - [ ] 分类和标签标签正确显示且可点击
  - [ ] 评论区正常加载，显示已审核通过的评论
  - [ ] 已登录用户可提交评论
  - [ ] 未登录用户可使用游客身份提交评论（需填写昵称和邮箱）
  - [ ] 点赞/踩按钮正常工作（需登录）
  - [ ] SEO meta 标签正确注入（title, description, keywords）
  - [ ] 不存在的 slug 显示 404 页面

### 1.3 登录页 (`/login`)

- **路由:** `/login`
- **前置条件:** 未登录状态
- **检查项:**
  - [ ] 登录表单包含邮箱和密码字段
  - [ ] 表单客户端校验（邮箱格式、密码非空）
  - [ ] 正确的邮箱密码可成功登录并跳转
  - [ ] 错误密码时显示错误提示
  - [ ] 已登录用户访问该页面自动跳转到首页或个人中心
  - [ ] 注册链接可跳转到注册页

### 1.4 注册页 (`/register`)

- **路由:** `/register`
- **前置条件:** 未登录状态
- **检查项:**
  - [ ] 注册表单包含用户名、邮箱、密码字段
  - [ ] 客户端校验（用户名 3-64 字符，密码 8-72 字符，邮箱格式）
  - [ ] 注册成功后自动登录并跳转
  - [ ] 重复邮箱注册显示错误提示
  - [ ] 登录链接可跳转到登录页

### 1.5 个人资料页 (`/profile`)

- **路由:** `/profile`
- **前置条件:** 已登录
- **检查项:**
  - [ ] 显示当前用户信息（用户名、邮箱、显示名称、头像）
  - [ ] 可编辑显示名称和头像 URL
  - [ ] 修改后保存成功，页面信息更新
  - [ ] 未登录访问重定向到登录页

### 1.6 定价页 (`/pricing`)

- **路由:** `/pricing`
- **前置条件:** 无（公开页面）
- **检查项:**
  - [ ] 正确显示所有 active 状态的订阅产品
  - [ ] 每个产品卡片显示名称、描述、价格、周期等信息
  - [ ] 点击购买按钮（已登录用户）可创建订单
  - [ ] 未登录用户点击购买按钮提示登录

### 1.7 管理后台首页 (`/admin`)

- **路由:** `/admin`
- **前置条件:** 已登录，角色为 editor/admin/super_admin
- **检查项:**
  - [ ] Dashboard 统计数据正确显示（用户数、内容数、评论数、订单数）
  - [ ] 最近内容列表正常显示
  - [ ] 最近评论列表正常显示
  - [ ] 非管理角色用户访问被拦截或重定向

### 1.8 内容管理 (`/admin/contents`)

- **路由:** `/admin/contents`
- **前置条件:** 已登录，editor+ 角色
- **检查项:**
  - [ ] 内容列表正确显示，包含标题、状态、作者、发布时间
  - [ ] 状态筛选器正常工作（draft/reviewing/published/archived）
  - [ ] 类型筛选器正常工作
  - [ ] 关键词搜索正常
  - [ ] 分页功能正常
  - [ ] 每行操作按钮（编辑、删除、状态变更）可用

### 1.9 新建内容 (`/admin/contents/new`)

- **路由:** `/admin/contents/new`
- **前置条件:** 已登录，author+ 角色
- **检查项:**
  - [ ] 表单包含标题、slug、类型、语言、分类、标签等字段
  - [ ] 分类和标签下拉框正确加载选项
  - [ ] 可见性选择器（public/member_only/paid）正常
  - [ ] 提交后创建成功并跳转到编辑页
  - [ ] slug 冲突时显示错误提示

### 1.10 编辑内容 (`/admin/contents/[id]/edit`)

- **路由:** `/admin/contents/[id]/edit`
- **前置条件:** 已登录，内容作者或 editor+ 角色
- **检查项:**
  - [ ] 表单正确回填已有数据
  - [ ] Markdown 编辑器正常加载内容
  - [ ] 编辑器工具栏功能正常（加粗、斜体、标题、代码、链接、图片等）
  - [ ] 图片上传功能正常
  - [ ] 自动保存功能正常
  - [ ] 手动保存按钮正常
  - [ ] 版本历史可查看
  - [ ] 版本回滚功能正常
  - [ ] 预览功能正常（可切换角色预览）
  - [ ] 状态变更按钮在合法流转下可用

### 1.11 用户管理 (`/admin/users`)

- **路由:** `/admin/users`
- **前置条件:** 已登录，admin 角色
- **检查项:**
  - [ ] 用户列表正确显示，包含用户名、邮箱、角色、状态
  - [ ] 可按状态和角色筛选
  - [ ] 关键词搜索正常
  - [ ] 可修改用户状态（active/disabled/banned）
  - [ ] 可修改用户角色（super_admin 权限）
  - [ ] 分页功能正常

### 1.12 评论管理 (`/admin/comments`)

- **路由:** `/admin/comments`
- **前置条件:** 已登录，editor+ 角色
- **检查项:**
  - [ ] 评论列表显示评论内容、来源文章、作者、状态
  - [ ] 可按状态筛选（pending/approved/rejected）
  - [ ] 审核通过/拒绝操作正常
  - [ ] 删除评论功能正常
  - [ ] 分页功能正常

### 1.13 媒体管理 (`/admin/media`)

- **路由:** `/admin/media`
- **前置条件:** 已登录，author+ 角色
- **检查项:**
  - [ ] 媒体列表以网格或列表形式展示
  - [ ] 文件上传功能正常（支持拖拽或选择文件）
  - [ ] 可按 MIME 类型筛选
  - [ ] 图片缩略图正确显示
  - [ ] 点击可查看详情（文件名、大小、尺寸、上传者等）
  - [ ] 删除功能正常
  - [ ] 分页功能正常

### 1.14 订阅产品管理 (`/admin/products`)

- **路由:** `/admin/products`
- **前置条件:** 已登录，admin 角色
- **检查项:**
  - [ ] 产品列表正确显示（名称、价格、类型、状态）
  - [ ] 创建新产品表单正常
  - [ ] 编辑产品功能正常
  - [ ] 产品状态切换功能正常
  - [ ] 删除产品功能正常

### 1.15 订单管理 (`/admin/orders`)

- **路由:** `/admin/orders`
- **前置条件:** 已登录，admin 角色
- **检查项:**
  - [ ] 订单列表正确显示（订单号、用户、产品、金额、状态、时间）
  - [ ] 可查看订单详情
  - [ ] 分页功能正常
  - [ ] 订单状态标签颜色区分（pending/paid/failed/cancelled/refunded）

### 1.16 分类管理 (`/admin/categories`)

- **路由:** `/admin/categories`
- **前置条件:** 已登录，admin+ 角色
- **检查项:**
  - [ ] 分类树形结构正确显示
  - [ ] 创建分类表单正常
  - [ ] 创建子分类时父分类正确关联
  - [ ] 编辑分类功能正常
  - [ ] 删除分类功能正常
  - [ ] 排序功能正常

### 1.17 标签管理 (`/admin/tags`)

- **路由:** `/admin/tags`
- **前置条件:** 已登录，editor+ 角色
- **检查项:**
  - [ ] 标签列表正确显示（名称、slug、文章数）
  - [ ] 创建标签表单正常
  - [ ] 编辑标签功能正常
  - [ ] 删除标签功能正常

### 1.18 站点配置 (`/admin/configs`)

- **路由:** `/admin/configs`
- **前置条件:** 已登录，super_admin 角色
- **检查项:**
  - [ ] 配置项列表正确显示（key、value、type、description）
  - [ ] 可编辑配置值
  - [ ] 修改后保存成功
  - [ ] 不同类型配置（string/int/bool/json）使用对应的输入组件

### 1.19 审计日志 (`/admin/audit-logs`)

- **路由:** `/admin/audit-logs`
- **前置条件:** 已登录，admin 角色
- **检查项:**
  - [ ] 审计日志列表正确显示（操作人、操作、资源类型、资源ID、时间）
  - [ ] 可按 action 过滤
  - [ ] 可按 resource_type 过滤
  - [ ] 分页功能正常
  - [ ] 展开可查看变更详情（old_value / new_value）

### 1.20 主题管理 (`/admin/themes`)

- **路由:** `/admin/themes`
- **前置条件:** 已登录，admin 角色
- **检查项:**
  - [ ] 主题列表正确显示（名称、版本、作者、截图、是否激活）
  - [ ] 切换主题功能正常
  - [ ] 当前激活主题有明显标识

### 1.21 模板管理 (`/admin/templates`)

- **路由:** `/admin/templates`
- **前置条件:** 已登录，admin 角色
- **检查项:**
  - [ ] 模板文件树正确显示
  - [ ] 点击文件在编辑器中打开
  - [ ] 代码编辑器语法高亮正常
  - [ ] 保存模板文件功能正常

### 1.22 静态构建 (`/admin/build`)

- **路由:** `/admin/build`
- **前置条件:** 已登录，admin 角色
- **检查项:**
  - [ ] 全量构建按钮可点击并触发构建
  - [ ] 增量构建功能正常
  - [ ] 清除缓存功能正常
  - [ ] 构建状态实时更新（queued/building/success/failed）
  - [ ] 构建历史记录正常显示

---

## 2. 交互测试 checklist

### 2.1 表单提交

- [ ] 登录表单：邮箱+密码提交，成功后跳转并保存 token 到 localStorage
- [ ] 注册表单：用户名+邮箱+密码提交，成功后自动登录
- [ ] 创建内容：所有必填字段校验，提交后正确创建
- [ ] 评论提交：已登录用户直接提交，游客需填写昵称和邮箱
- [ ] 创建分类/标签：名称和 slug 必填校验
- [ ] 创建产品：价格格式校验，类型选择联动
- [ ] 站点配置更新：不同 type 的输入组件行为正确
- [ ] 所有表单提交时显示 loading 状态，防止重复提交

### 2.2 状态流转（内容状态机）

- [ ] draft -> reviewing：提审按钮可用
- [ ] reviewing -> published：发布按钮可用
- [ ] reviewing -> draft：退回按钮可用
- [ ] published -> archived：归档按钮可用
- [ ] published -> draft：取消发布按钮可用
- [ ] archived -> draft：恢复按钮可用
- [ ] 非法流转时按钮不可用或提示错误
- [ ] 状态变更后列表和详情页数据同步更新

### 2.3 分页、过滤、搜索

- [ ] 内容列表分页：页码切换、每页条数切换
- [ ] 内容列表过滤：按状态、类型、分类过滤后数据正确
- [ ] 用户列表搜索：按关键词搜索用户名或邮箱
- [ ] 评论列表过滤：按状态过滤
- [ ] 审计日志过滤：按 action 和 resource_type 过滤
- [ ] 媒体列表过滤：按 MIME 类型过滤
- [ ] 分页参数在 URL 中正确同步
- [ ] 过滤条件重置功能正常

### 2.4 文件上传

- [ ] 媒体管理页上传图片/文件：选择文件后显示上传进度
- [ ] Markdown 编辑器内上传图片：工具栏按钮或拖拽
- [ ] 上传成功后自动插入图片链接到编辑器
- [ ] 上传失败时显示错误提示
- [ ] 文件大小限制校验
- [ ] 文件类型限制校验

### 2.5 Markdown 编辑器

- [ ] 工具栏按钮：加粗(Ctrl+B)、斜体(Ctrl+I)、标题(H1-H6)、代码块、引用、链接、图片
- [ ] 快捷键支持
- [ ] 实时预览切换（编辑/预览/分屏）
- [ ] 付费内容标签 `<!-- paid -->` / `<!-- /paid -->` 正确高亮或标识
- [ ] 图片粘贴自动上传
- [ ] 长文本编辑性能正常（无明显卡顿）

### 2.6 响应式设计

- [ ] 桌面端（>= 1280px）：完整布局，侧边栏展开
- [ ] 平板端（768px - 1279px）：侧边栏可收起，内容自适应
- [ ] 移动端（< 768px）：汉堡菜单，表单全宽，卡片堆叠
- [ ] 管理后台在移动端可用但可能提示建议使用桌面端
- [ ] 图片自适应容器宽度

### 2.7 错误状态

- [ ] 网络断开时显示连接错误提示
- [ ] API 返回 401 时自动尝试刷新 token，失败后跳转登录页
- [ ] API 返回 403 时显示权限不足提示
- [ ] API 返回 404 时显示 404 页面
- [ ] API 返回 422 时显示具体业务错误信息
- [ ] API 返回 429 时显示限流提示
- [ ] API 返回 500 时显示服务器错误提示

### 2.8 Loading 状态

- [ ] 页面初始加载时显示 loading 骨架屏或加载动画
- [ ] 表单提交时按钮显示 loading 状态并禁用
- [ ] 列表翻页时显示加载指示器
- [ ] 文件上传时显示进度条或百分比
- [ ] 构建任务触发后显示进行中状态

---

## 3. 组件测试建议

以下关键组件建议使用 **Vitest + React Testing Library** 编写单元测试。

### 3.1 ArticleCard

```
文件位置: 内容卡片组件
测试框架: Vitest + @testing-library/react

测试用例:
- 应正确渲染文章标题、摘要和封面图
- 当 excerpt 为空时应使用占位文本或不显示
- 当 cover_image_url 为空时应显示默认占位图
- 应正确显示作者头像和名称
- 应正确显示点赞数和评论数
- 应正确显示分类和标签标签
- 点击卡片应触发导航到 /[slug]
- 应正确格式化发布时间（如 "3 天前"）
```

### 3.2 MarkdownRenderer（付费内容检测）

```
文件位置: Markdown 渲染组件
测试框架: Vitest + @testing-library/react

测试用例:
- 应正确渲染 Markdown 基本元素（标题、段落、列表、代码块）
- 应正确渲染图片并设置 alt 文本
- 应正确渲染代码块并应用语法高亮
- 当 has_paid_content=true 时应显示付费提示区域
- 付费提示区域应包含订阅引导链接
- 当用户有订阅权限时应渲染完整内容
- 应正确处理 XSS（不渲染危险的 HTML 标签）
```

### 3.3 Avatar（回退到首字母缩写）

```
文件位置: 头像组件
测试框架: Vitest + @testing-library/react

测试用例:
- 当 avatar_url 存在时应渲染 <img> 标签
- 当 avatar_url 为空时应渲染首字母缩写（fallback initials）
- 首字母应取 display_name 的第一个字符
- 当 display_name 也为空时应取 username 的第一个字符
- 图片加载失败时应回退到首字母缩写
- 应支持不同尺寸（sm/md/lg）
```

### 3.4 PricingCard

```
文件位置: 定价卡片组件
测试框架: Vitest + @testing-library/react

测试用例:
- 应正确显示产品名称、描述、价格
- 价格应按货币格式化（如 ¥29.00）
- recurring 类型应显示计费周期（如 "/月"）
- one_time 类型应显示 "一次性购买"
- 当前已订阅的产品应显示 "已订阅" 标识
- inactive 状态的产品不应显示
- 点击购买按钮应调用 createOrder 方法
- 未登录时点击购买应提示登录
```

### 3.5 ProtectedRoute（路由守卫 / 重定向行为）

```
文件位置: 路由保护组件
测试框架: Vitest + @testing-library/react + next/router mock

测试用例:
- 未登录用户访问受保护页面应重定向到 /login
- 重定向时应在 URL 中携带 returnUrl 参数
- 已登录但角色不足的用户应显示 403 页面或重定向
- 已登录且有权限的用户应正常渲染子组件
- token 过期后应尝试自动刷新
- 刷新失败后应重定向到 /login 并清除 localStorage 中的 token
- 加载用户信息期间应显示 loading 状态
```

---

## 附录：错误码速查表

| 错误码 | 含义                          | 常见触发场景                     |
| ------ | ----------------------------- | -------------------------------- |
| 40001  | 参数格式无效                  | 缺少必填字段、格式不正确         |
| 40101  | Token 缺失                   | 未提供 Authorization header      |
| 40102  | Token 过期                   | access_token 已过期              |
| 40103  | Token 无效                   | refresh_token 已失效             |
| 40301  | 权限不足                     | 角色权限不满足接口要求           |
| 40401  | 内容不存在                   | 访问已删除或不存在的内容         |
| 40402  | 媒体不存在                   | 访问已删除或不存在的媒体文件     |
| 40901  | Slug 已存在                  | 创建内容或分类时 slug 冲突       |
| 42201  | 内容状态流转非法             | 不合法的状态变更请求             |
| 42202  | 订阅未生效，无权访问付费内容 | 未订阅用户访问 paid 内容         |
| 42203  | Markdown 付费内容访问权限不足| 未订阅用户请求付费 Markdown      |
| 42901  | 限流触发                     | 登录失败次数过多                 |
| 50001  | 内部服务错误                 | 服务端未知异常                   |
| 50002  | 文件存储失败                 | 文件上传时存储服务异常           |
| 50003  | 数据库操作失败               | 数据库连接或查询异常             |
