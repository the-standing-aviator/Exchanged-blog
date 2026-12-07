# 前端对接文档 / Frontend Integration Guide

> 面向要写前端的人。本文档覆盖**全部 36 个接口**的请求格式、响应格式、错误处理和常见坑。
> 所有内容均基于实际运行的代码验证，非设计稿。

**目录**

- [0. 开始之前（必读）](#0-开始之前必读)
- [1. 通用约定](#1-通用约定)
- [2. 认证模块](#2-认证模块)
- [3. 文章模块](#3-文章模块)
- [4. 点赞模块](#4-点赞模块)
- [5. 评论模块](#5-评论模块)
- [6. 收藏模块](#6-收藏模块)
- [7. 关注模块](#7-关注模块)
- [8. 汇率模块](#8-汇率模块)
- [9. 错误码速查](#9-错误码速查)
- [10. 前端接入清单](#10-前端接入清单)
- [11. 最小可用示例](#11-最小可用示例)

---

## 0. 开始之前（必读）

### 0.1 服务地址

```
http://localhost:3000/api
```

**前端页面**：http://localhost:3000/ （后端直接托管，见坑 2）

### 0.2 ⚠️ 三个必须先知道的坑

**坑 1：token 本身已包含 `"Bearer "` 前缀**

登录返回的 token 长这样：

```json
{"code":0,"message":"success","data":{"token":"Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."}}
```

注意 `Bearer ` 是 token 字符串的一部分。**请求时原样放进 `Authorization` 头**：

```js
// ✅ 正确
headers: { Authorization: token }

// ❌ 错误：会返回 401（变成 "Bearer Bearer eyJ..."）
headers: { Authorization: `Bearer ${token}` }
```

已实测验证：加两次 `Bearer` 返回 401。

**坑 2：前端与后端同源部署，无需 CORS**

前端已由后端直接托管（Go `html/template` + `go:embed`）：

```
GET /          → 前端页面
GET /static/*  → CSS / JS
GET /api/*     → API
```

启动后端后直接访问 **http://localhost:3000/** 即可，不存在跨域问题。

如果你要另写一个独立前端（React/Vue 跑在别的端口），才需要处理 CORS：

| 方式 | 做法 |
|------|------|
| **开发代理**（推荐） | Vite: `server.proxy`；Webpack: `devServer.proxy` |
| 同源部署 | 把构建产物放到后端的静态目录 |

Vite 配置示例：

```js
// vite.config.js
export default {
  server: {
    proxy: {
      '/api': {
        target: 'http://localhost:3000',
        changeOrigin: true,
      },
    },
  },
}
```

**坑 3：分页参数超限是「截断」不是「报错」**

```
GET /api/articles?page_size=99999
→ 200，但实际 page_size 是 100
```

前端如果依赖返回的 `page_size` 计算总页数，要用**响应里的值**而不是自己传的值。

---

## 1. 通用约定

### 1.1 统一响应格式

**所有接口**（成功和失败）都返回这个结构：

```json
{
  "code": 0,
  "message": "success",
  "data": { }
}
```

| 字段 | 说明 |
|------|------|
| `code` | `0` = 成功；非 0 = 业务错误码 |
| `message` | 成功时为 `"success"`，失败时为错误描述 |
| `data` | 成功时携带的数据；**失败时该字段不存在** |

### 1.2 判定成功的方式

```js
const res = await fetch('/api/articles')
const body = await res.json()

if (body.code === 0) {
  // 成功，用 body.data
} else {
  // 失败，用 body.message 提示用户，body.code 做分支
}
```

**不要只看 HTTP 状态码**。虽然两者对齐，但业务错误的精确信息在 `code` 里。

### 1.3 HTTP 状态码与业务码的对应

| HTTP | code | 含义 | 前端典型处理 |
|------|------|------|-------------|
| 200 / 201 | 0 | 成功 | 正常渲染 |
| 400 | 40000 | 请求参数不合法 | 显示 `message`，通常是表单错误 |
| 401 | 40100 | 未登录 / token 无效或过期 | 清除本地 token，跳登录页 |
| 403 | 40300 | 已登录但无权限 | 提示「无权操作」 |
| 404 | 40400 | 资源不存在 | 显示空状态或 404 页 |
| 409 | 40900 | 资源冲突（如用户名已存在） | 提示用户换一个 |
| 500 | 50000 | 服务器内部错误 | 提示「服务异常，请重试」 |

### 1.4 认证

需要登录的接口，在请求头带上 token：

```js
headers: {
  'Content-Type': 'application/json',
  'Authorization': token,   // token 原样，不要加 Bearer
}
```

### 1.5 分页

所有列表接口统一用**页码分页**：

| 参数 | 类型 | 默认 | 说明 |
|------|------|------|------|
| `page` | int | 1 | 页码，从 1 开始 |
| `page_size` | int | 10 | 每页条数，**上限 100，超出截断** |

响应统一为：

```json
{
  "list": [],
  "total": 42,
  "page": 1,
  "page_size": 10
}
```

**计算总页数**：

```js
const totalPages = Math.ceil(data.total / data.page_size)
```

用 `data.page_size`（服务端可能截断过），不要用你自己传的值。

### 1.6 时间格式

所有时间字段是 **RFC 3339** 格式，带时区：

```
"2026-11-18T08:00:00+08:00"
```

JS 直接 `new Date(str)` 即可解析。

### 1.7 空列表 vs null

列表接口在无数据时返回 `[]`，**不会返回 `null`**：

```json
{"list": [], "total": 0}
```

数组字段（如 `tags`）无值时也是 `[]`。可以直接 `.map()` / `.length`，不用判空。

---

## 2. 认证模块

### 2.1 注册

```
POST /api/auth/register
```

**鉴权**：不需要

**请求体**：

```json
{
  "username": "alice",
  "password": "secret123"
}
```

| 字段 | 类型 | 约束 |
|------|------|------|
| `username` | string | 必填，3~32 字符 |
| `password` | string | 必填，6~64 字符 |

**成功响应** `201 Created`：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "token": "Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."
  }
}
```

> 注册成功**直接返回 token**，不需要再调一次登录。

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 用户名太短/太长 | 400 | 40000 | `Key: 'RegisterRequest.Username' Error:...` |
| 密码太短 | 400 | 40000 | `Key: 'RegisterRequest.Password' Error:...` |
| 用户名已存在 | 409 | 40900 | `用户名已存在` |

### 2.2 登录

```
POST /api/auth/login
```

**鉴权**：不需要

**请求体**：

```json
{
  "username": "alice",
  "password": "secret123"
}
```

**成功响应** `200 OK`：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "token": "Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."
  }
}
```

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 用户名或密码错误 | 401 | 40100 | `用户名或密码错误` |

> **注意**：用户不存在和密码错误返回**完全相同**的错误。这是刻意的安全设计（防用户名枚举），前端不要试图区分。

### 2.3 获取当前用户

```
GET /api/auth/me
```

**鉴权**：需要

**成功响应** `200 OK`：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "username": "alice"
  }
}
```

**用途**：页面刷新后校验本地存的 token 是否还有效。返回 401 就说明 token 过期了。

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 没带 token | 401 | 40100 | `缺少认证信息` |
| token 无效或过期 | 401 | 40100 | `认证信息无效或已过期` |

---

## 3. 文章模块

### 3.1 文章列表

```
GET /api/articles
```

**鉴权**：不需要（游客可浏览）

**查询参数**：

| 参数 | 类型 | 默认 | 说明 |
|------|------|------|------|
| `page` | int | 1 | 页码 |
| `page_size` | int | 10 | 每页条数，上限 100 |
| `keyword` | string | 空 | 搜索标题**或**内容（模糊匹配，不区分大小写） |
| `tag` | string | 空 | 按标签名精确筛选 |

**示例**：

```
GET /api/articles?page=1&page_size=10&keyword=Go&tag=并发
```

**成功响应** `200 OK`：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "list": [
      {
        "id": 2,
        "title": "Go 并发入门",
        "preview": "并发基础",
        "likes": 1,
        "tags": ["Go", "并发"],
        "author_name": "alice",
        "created_at": "2026-11-15T21:56:11.534+08:00"
      }
    ],
    "total": 1,
    "page": 1,
    "page_size": 10
  }
}
```

**列表项字段**（`ArticleSummary`）：

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | int | 文章 ID |
| `title` | string | 标题 |
| `preview` | string | 摘要（可能为空字符串） |
| `likes` | int | 点赞数 |
| `tags` | string[] | 标签名列表，无标签时是 `[]` |
| `author_name` | string | 作者用户名 |
| `created_at` | string | 创建时间 |

> **注意**：列表项**不含 `content` 正文**。要看正文请调详情接口。

**排序**：按创建时间倒序（最新的在前）。

**已知限制**：`keyword` 用 `LIKE '%kw%'` 实现，数据量大时性能会下降。搜索 `"Go"` 会匹配到 `"goroutine"`（子串匹配）。

### 3.2 文章详情

```
GET /api/articles/:id
```

**鉴权**：不需要

**成功响应** `200 OK`：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 2,
    "title": "Go 并发入门",
    "content": "goroutine 与 channel 的基本用法",
    "preview": "并发基础",
    "likes": 1,
    "tags": ["Go", "并发"],
    "author_id": 1,
    "author_name": "alice",
    "created_at": "2026-11-15T21:56:11.534+08:00",
    "updated_at": "2026-11-15T21:56:11.535+08:00"
  }
}
```

**比列表项多出的字段**：`content`（正文）、`author_id`、`updated_at`。

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| ID 不是数字或是 0 | 400 | 40000 | `无效的文章 ID` |
| 文章不存在（或已删除） | 404 | 40400 | `文章不存在` |

### 3.3 创建文章

```
POST /api/articles
```

**鉴权**：需要

**请求体**：

```json
{
  "title": "Go 并发入门",
  "content": "goroutine 与 channel 的基本用法",
  "preview": "并发基础",
  "tags": ["Go", "并发"]
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `title` | string | ✅ | 标题 |
| `content` | string | ✅ | 正文 |
| `preview` | string | ❌ | 摘要，可省略 |
| `tags` | string[] | ❌ | 标签名列表，可省略 |

**标签行为**：
- 重复的标签名会自动去重（传 `["Go", "Go"]` 只会创建 1 个）
- 不存在的标签会自动创建
- 标签与文章在**同一事务**内写入，要么都成功要么都失败

**成功响应** `201 Created`：返回完整的 `ArticleResponse`（同详情接口）。

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 缺 title 或 content | 400 | 40000 | `Key: 'CreateArticleRequest.Content' Error:...` |
| 未登录 | 401 | 40100 | `缺少认证信息` |

### 3.4 更新文章

```
PUT /api/articles/:id
```

**鉴权**：需要，**且必须是文章作者**

**请求体**：

```json
{
  "title": "新标题",
  "content": "新内容",
  "preview": "新摘要",
  "tags": ["Go"]
}
```

> ⚠️ **这是 PUT（整体替换）语义**：没传的字段会被清空。
> 如果只想改标题，也必须把 `content` 一起传，否则正文会被清空。
> `tags` 传 `[]` 会清空所有标签。

**成功响应** `200 OK`：返回更新后的 `ArticleResponse`。

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 文章不存在 | 404 | 40400 | `文章不存在` |
| **不是作者** | 403 | 40300 | `无权操作该资源` |
| 未登录 | 401 | 40100 | `缺少认证信息` |

> 前端应判断 `data.author_id === 当前用户ID` 来决定是否显示「编辑」按钮。
> 但**服务端才是真正的防线**，前端隐藏按钮只是体验优化。

### 3.5 删除文章

```
DELETE /api/articles/:id
```

**鉴权**：需要，**且必须是文章作者**

**成功响应** `200 OK`：

```json
{"code": 0, "message": "success"}
```

> 注意：删除成功时**没有 `data` 字段**。

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 文章不存在 | 404 | 40400 | `文章不存在` |
| 不是作者 | 403 | 40300 | `无权操作该资源` |

**删除后行为**：软删除。文章从所有列表中消失，`GET /articles/:id` 返回 404。但数据库里记录还在（可恢复）。

---

## 4. 点赞模块

**设计特点**：RESTful 三件套而非 toggle。**幂等**——重复点赞/取消都返回成功。

### 4.1 点赞

```
POST /api/articles/:id/like
```

**鉴权**：需要

**请求体**：无

**成功响应** `200 OK`：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "liked": true,
    "likes": 5
  }
}
```

| 字段 | 说明 |
|------|------|
| `liked` | 当前状态：`true` = 已点赞 |
| `likes` | 文章最新的点赞总数 |

> **同时返回状态和总数**，前端拿到响应直接更新 UI，不用再查一次。

**重复点赞**：返回同样的 `{"liked": true, "likes": 5}`，计数不会变成 6。

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 文章不存在 | 404 | 40400 | `文章不存在` |
| 未登录 | 401 | 40100 | `缺少认证信息` |

### 4.2 取消点赞

```
DELETE /api/articles/:id/like
```

**鉴权**：需要

**成功响应** `200 OK`：

```json
{"code":0,"message":"success","data":{"liked":false,"likes":4}}
```

**重复取消**：幂等，返回 `liked: false`，计数不会变负数。

### 4.3 查询点赞状态

```
GET /api/articles/:id/like
```

**鉴权**：需要（因为要返回「**我**是否点过赞」）

**成功响应** `200 OK`：

```json
{"code":0,"message":"success","data":{"liked":true,"likes":5}}
```

> 文章详情接口也返回 `likes`（总数），但**不含 `liked`**（我是否点过）。
> 所以渲染文章详情页时，如果需要显示点赞按钮的激活态，要额外调这个接口。

---

## 5. 评论模块

**结构**：两级楼中楼。

```
评论 #1（顶级，parent_id = null）
  ├─ 回复 #2（parent_id = 1）
  └─ 回复 #3（parent_id = 1）

评论 #4（顶级）
```

**限制**：只能两级。回复一条回复会返回 400。

### 5.1 评论列表

```
GET /api/articles/:id/comments
```

**鉴权**：不需要（游客可读）

**查询参数**：

| 参数 | 类型 | 默认 | 说明 |
|------|------|------|------|
| `page` | int | 1 | 页码（针对**顶级评论**分页） |
| `page_size` | int | 10 | 每页顶级评论数，上限 100 |

**成功响应** `200 OK`：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "list": [
      {
        "id": 1,
        "content": "这是顶级评论",
        "deleted": false,
        "author_id": 1,
        "author_name": "alice",
        "parent_id": null,
        "created_at": "2026-11-15T22:45:57.778+08:00",
        "replies": [
          {
            "id": 2,
            "content": "这是回复",
            "deleted": false,
            "author_id": 2,
            "author_name": "bob",
            "parent_id": 1,
            "created_at": "2026-11-15T22:45:57.858+08:00"
          }
        ]
      }
    ],
    "total": 1,
    "page": 1,
    "page_size": 10
  }
}
```

**字段说明**：

| 字段 | 说明 |
|------|------|
| `parent_id` | `null` = 顶级评论；非空 = 回复 |
| `replies` | 只有顶级评论有；回复没有这个字段 |
| `deleted` | 是否已删除 |
| `total` | **只统计未删除的顶级评论** |

### ⚠️ 5.2 已删除评论的占位处理

评论被删除后，**仍会出现在列表里**（作为占位），但：

```json
{
  "id": 1,
  "content": "",          // 内容被清空
  "deleted": true,        // 标记为已删除
  "author_name": "alice", // 作者信息保留
  "replies": [ ... ]      // 回复仍然保留
}
```

**为什么这样设计**：如果硬删除，别人的回复就变成了孤儿（指向不存在的评论）。保留占位能维持对话完整。

**前端渲染建议**：

```jsx
{item.deleted ? (
  <div className="text-gray-400 italic">
    {item.author_name} 的评论已删除
  </div>
) : (
  <div>{item.content}</div>
)}
```

**注意 `total` 与 `list.length` 可能不一致**：

```
total: 0          ← 未删除的顶级评论数
list.length: 1    ← 实际返回了 1 条（已删除的占位）
```

**这是设计意图，不是 bug**。「共 N 条评论」应该用 `total`，列表渲染用 `list`。

### 5.3 发表评论

```
POST /api/articles/:id/comments
```

**鉴权**：需要

**请求体（顶级评论）**：

```json
{
  "content": "这是顶级评论"
}
```

**请求体（回复）**：

```json
{
  "content": "这是回复",
  "parent_id": 1
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `content` | string | ✅ | 1~500 字符 |
| `parent_id` | int | ❌ | 不传 = 顶级评论；传了 = 回复该评论 |

**成功响应** `201 Created`：返回新建的评论对象（不含 `replies`）。

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| content 为空或超 500 字 | 400 | 40000 | `Key: 'CreateCommentRequest.Content' Error:...` |
| 文章不存在 | 404 | 40400 | `文章不存在` |
| 父评论不存在 | 404 | 40400 | `评论不存在` |
| **回复一条回复（三级）** | 400 | 40000 | `评论最多支持两级回复` |
| **父评论属于另一篇文章** | 400 | 40000 | `父评论不属于该文章` |
| 父评论已被删除 | 404 | 40400 | `评论不存在` |

**前端实现建议**：回复时，把父评论的 `parent_id` 设置好。但要注意——如果父评论本身是回复（`parent_id != null`），应该禁止回复按钮，或者自动改成回复它的父级（但服务端会拒绝，所以最好前端就禁用）。

### 5.4 删除评论

```
DELETE /api/comments/:id
```

**鉴权**：需要，**且必须是评论作者**

**成功响应** `200 OK`：

```json
{"code": 0, "message": "success"}
```

**幂等**：重复删除也返回 200。

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 不是作者 | 403 | 40300 | `无权操作该资源` |
| 评论不存在 | 404 | 40400 | `评论不存在` |

---

## 6. 收藏模块

**特点**：收藏是私人数据，全部接口需登录。

### 6.1 收藏文章

```
POST /api/articles/:id/favorite
```

**鉴权**：需要

**成功响应** `200 OK`：

```json
{"code":0,"message":"success","data":{"favorited":true}}
```

**幂等**：重复收藏返回同样的响应。

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 文章不存在 | 404 | 40400 | `文章不存在` |

### 6.2 取消收藏

```
DELETE /api/articles/:id/favorite
```

**鉴权**：需要

**成功响应** `200 OK`：

```json
{"code":0,"message":"success","data":{"favorited":false}}
```

**幂等**：未收藏时取消也返回 200。

### 6.3 查询收藏状态

```
GET /api/articles/:id/favorite
```

**鉴权**：需要

**成功响应** `200 OK`：

```json
{"code":0,"message":"success","data":{"favorited":true}}
```

### 6.4 我的收藏列表

```
GET /api/users/me/favorites
```

**鉴权**：需要

> 注意路径是 `me` 而不是 `:id`——服务端从 token 里取当前用户，客户端无法指定查谁的收藏。

**查询参数**：

| 参数 | 类型 | 默认 | 说明 |
|------|------|------|------|
| `page` | int | 1 | 页码 |
| `page_size` | int | 10 | 每页条数，上限 100 |

**成功响应** `200 OK`：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "list": [
      {
        "id": 3,
        "title": "article three",
        "preview": "",
        "likes": 0,
        "tags": [],
        "author_name": "alice",
        "created_at": "2026-11-15T22:46:35.193+08:00",
        "favorited_at": "2026-11-16T11:52:51.371+08:00"
      }
    ],
    "total": 1,
    "page": 1,
    "page_size": 10
  }
}
```

**比文章列表项多一个字段**：`favorited_at`（收藏时间）。

**排序**：按**收藏时间**倒序，不是文章发布时间。用户想看「最近收藏的」。

**已删除的文章不会出现**在这个列表里。

---

## 7. 关注模块

### 7.1 关注用户

```
POST /api/users/:id/follow
```

**鉴权**：需要

**成功响应** `200 OK`：

```json
{"code":0,"message":"success","data":{"following":true}}
```

**幂等**：重复关注返回同样响应。

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| **关注自己** | 400 | 40000 | `不能关注自己` |
| 目标用户不存在 | 404 | 40400 | `用户不存在` |

### 7.2 取消关注

```
DELETE /api/users/:id/follow
```

**鉴权**：需要

**成功响应** `200 OK`：

```json
{"code":0,"message":"success","data":{"following":false}}
```

**幂等**：未关注时取消也返回 200。

### 7.3 用户主页

```
GET /api/users/:id
```

**鉴权**：**可选**（未登录也能看）

**成功响应** `200 OK`：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 2,
    "username": "bob",
    "following_count": 1,
    "follower_count": 2,
    "is_following": true
  }
}
```

| 字段 | 说明 |
|------|------|
| `following_count` | 他关注了多少人 |
| `follower_count` | 多少人关注他 |
| `is_following` | **当前登录用户**是否已关注他 |

**关键行为**：

| 请求情况 | 结果 |
|---------|------|
| 未登录（无 token） | 200，`is_following` 恒为 `false` |
| 有效 token | 200，`is_following` 反映真实状态 |
| **token 无效/过期** | **200**（降级为未登录），不返回 401 |

> 这是刻意的设计：公开内容不该因为 token 过期就打不开。

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 用户不存在 | 404 | 40400 | `用户不存在` |

### 7.4 关注列表（他关注的人）

```
GET /api/users/:id/following
```

**鉴权**：不需要（公开数据）

**查询参数**：`page`、`page_size`

**成功响应** `200 OK`：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "list": [
      {
        "id": 2,
        "username": "bob",
        "followed_at": "2026-11-16T15:47:41.151+08:00"
      }
    ],
    "total": 1,
    "page": 1,
    "page_size": 10
  }
}
```

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 用户不存在 | 404 | 40400 | `用户不存在` |

> 查不存在的用户返回 404 而不是空列表——否则前端无法区分「用户不存在」和「没关注任何人」。

### 7.5 粉丝列表

```
GET /api/users/:id/followers
```

**鉴权**：不需要

**响应格式**：同关注列表。

---

## 8. 汇率模块

**数据来源**：定时任务每小时从 [frankfurter.dev](https://frankfurter.dev)（欧洲央行数据）自动拉取，无需前端触发。

### 8.1 汇率列表

```
GET /api/exchange-rates
```

**鉴权**：不需要

**查询参数**：

| 参数 | 类型 | 说明 |
|------|------|------|
| `page` | int | 页码 |
| `page_size` | int | 每页条数，上限 100 |
| `from` | string | 按源币种筛选，如 `USD` |
| `to` | string | 按目标币种筛选，如 `CNY` |

**成功响应** `200 OK`：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "list": [
      {
        "id": 175,
        "from_currency": "USD",
        "to_currency": "SGD",
        "rate": "1.2896",
        "date": "2026-11-18T08:00:00+08:00"
      }
    ],
    "total": 88,
    "page": 1,
    "page_size": 10
  }
}
```

> ⚠️ **`rate` 是字符串不是数字**！这是为了保持精度。
> 前端显示直接用；如果要计算，建议用 `decimal.js` 之类的高精度库，或者只在展示时格式化。

**排序**：按日期倒序。

### 8.2 货币换算

```
GET /api/exchange-rates/convert
```

**鉴权**：不需要

**查询参数**：

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `from` | string | ✅ | 源币种，3 位，如 `USD` |
| `to` | string | ✅ | 目标币种，3 位，如 `CNY` |
| `amount` | string | ✅ | 金额，如 `100` |

> `amount` 用**字符串**传，避免 JS 浮点数精度问题。

**示例**：

```
GET /api/exchange-rates/convert?from=USD&to=CNY&amount=100
```

**成功响应** `200 OK`：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "from_currency": "USD",
    "to_currency": "CNY",
    "amount": "100",
    "rate": "6.6672",
    "result": "666.72",
    "rate_date": "2026-11-18T08:00:00+08:00"
  }
}
```

| 字段 | 说明 |
|------|------|
| `rate` | 使用的汇率 |
| `result` | 换算结果，**保留 2 位小数** |
| `rate_date` | 该汇率的生效日期 |

**所有数值字段都是字符串**。

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 金额格式非法或为负 | 400 | 40000 | `金额格式非法或为负数` |
| 币种码不是 3 位 | 400 | 40000 | `Key: 'ConvertQuery.FromCurrency' Error:...` |
| **源币种与目标币种相同** | 400 | 40000 | `源币种与目标币种不能相同` |
| 该币种对没有汇率 | 404 | 40400 | `该币种对的汇率不存在` |

**支持的币种**（来自 frankfurter.dev，共 30 种左右）：

```
AUD BGN BRL CAD CHF CNY CZK DKK EUR GBP HKD HUF IDR ILS INR ISK
JPY KRW MXN MYR NOK NZD PHP PLN RON SEK SGD THB TRY USD ZAR
```

> 注意：只能查 `USD → 其他币种` 或 `其他币种 → USD`。例如 `EUR → CNY` 可能存在（如果数据库里有），但 `CNY → JPY` 通常不存在，因为数据源只提供以 USD 为基准的汇率。

### 8.3 手工录入汇率（可选）

```
POST /api/exchange-rates
```

**鉴权**：需要

**请求体**：

```json
{
  "from_currency": "CNY",
  "to_currency": "USD",
  "rate": "0.1498"
}
```

> `rate` 是**字符串**。

**成功响应** `201 Created`：返回录入的汇率对象。

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 汇率格式非法或非正数 | 400 | 40000 | `汇率格式非法或必须为正数` |
| 源目标币种相同 | 400 | 40000 | `源币种与目标币种不能相同` |
| 币种码不是 3 位 | 400 | 40000 | `Key: ...` |

**用途**：外部 API 不可用时的兜底手段。一般前端不需要这个功能。

---

## 9. 错误码速查

| code | HTTP | 含义 | 常见触发场景 |
|------|------|------|-------------|
| `0` | 200/201 | 成功 | — |
| `40000` | 400 | 参数不合法 | 表单校验失败、非法 ID、三级嵌套、同币种换算 |
| `40100` | 401 | 未认证 | 没带 token、token 过期、密码错误 |
| `40300` | 403 | 无权限 | 改/删别人的文章或评论 |
| `40400` | 404 | 资源不存在 | 文章/评论/用户/汇率不存在 |
| `40900` | 409 | 冲突 | 用户名已存在 |
| `50000` | 500 | 服务器错误 | 未预期异常（详情只在服务端日志） |

### 完整的错误 message 列表

| HTTP | message | 场景 |
|------|---------|------|
| 400 | `无效的文章 ID` | 路径参数不是正整数 |
| 400 | `评论最多支持两级回复` | 回复一条回复 |
| 400 | `父评论不属于该文章` | 跨文章挂载 |
| 400 | `不能关注自己` | 关注自己 |
| 400 | `金额格式非法或为负数` | 换算金额非法 |
| 400 | `汇率格式非法或必须为正数` | 录入汇率非法 |
| 400 | `源币种与目标币种不能相同` | 同币种换算 |
| 400 | `Key: 'XxxRequest.Field' Error:...` | gin 参数校验失败（含具体字段） |
| 401 | `缺少认证信息` | 没带 Authorization 头 |
| 401 | `认证信息无效或已过期` | token 解析失败 |
| 401 | `用户名或密码错误` | 登录失败 |
| 403 | `无权操作该资源` | 非作者改删 |
| 404 | `文章不存在` | — |
| 404 | `评论不存在` | — |
| 404 | `用户不存在` | — |
| 404 | `该币种对的汇率不存在` | — |
| 409 | `用户名已存在` | 注册冲突 |
| 500 | `服务器内部错误` | 未预期异常 |

---

## 10. 前端接入清单

### 10.1 建议的页面与接口对应

| 页面 | 需要的接口 |
|------|-----------|
| **登录/注册页** | `POST /auth/login`、`POST /auth/register` |
| **文章列表页** | `GET /articles`（分页/搜索/标签） |
| **文章详情页** | `GET /articles/:id`<br>`GET /articles/:id/like`（点赞状态）<br>`GET /articles/:id/favorite`（收藏状态）<br>`GET /articles/:id/comments`（评论） |
| **写文章页** | `POST /articles`（新建）、`PUT /articles/:id`（编辑） |
| **我的收藏页** | `GET /users/me/favorites` |
| **用户主页** | `GET /users/:id`<br>`GET /users/:id/following`<br>`GET /users/:id/followers` |
| **汇率工具页** | `GET /exchange-rates`、`GET /exchange-rates/convert` |

### 10.2 需要的状态管理

```
登录态
├─ token（localStorage）
└─ username（localStorage 或从 /auth/me 获取）

当前用户信息
└─ 用于判断「这篇文章/评论是不是我写的」（对比 author_id）

列表页
├─ 当前页码、每页条数
├─ 搜索关键词、标签筛选
└─ 总数（用于分页器）
```

> ⚠️ **`author_id` 只在文章详情接口返回**，列表接口只有 `author_name`。
> 如果列表页也要显示「编辑」按钮，需要用 `author_name === 当前用户名` 判断（因为后端 token 里存的是 username）。

### 10.3 交互注意点

| 操作 | 注意 |
|------|------|
| 点赞 | 幂等，可以乐观更新 UI，失败再回滚 |
| 收藏 | 同上 |
| 关注 | 同上 |
| 发评论 | 回复时检查父评论的 `parent_id` 是否为 null，非 null 则禁用回复 |
| 删除评论 | 删除后不要从列表移除，重新拉列表（会返回占位） |
| 编辑文章 | PUT 是整体替换，必须回填所有字段 |
| token 过期 | 拦截 401，清 token，跳登录页 |

### 10.4 推荐的请求封装

```js
// api.js
const BASE_URL = '/api'   // 用代理时

async function request(path, { method = 'GET', body, needAuth = false } = {}) {
  const headers = {}
  if (body) headers['Content-Type'] = 'application/json'

  if (needAuth) {
    const token = localStorage.getItem('token')
    if (!token) throw new Error('未登录')
    headers['Authorization'] = token   // ⚠️ 原样，不加 Bearer
  }

  const res = await fetch(`${BASE_URL}${path}`, {
    method,
    headers,
    body: body ? JSON.stringify(body) : undefined,
  })

  const data = await res.json()

  if (data.code === 0) return data.data

  // 统一错误处理
  if (res.status === 401) {
    localStorage.removeItem('token')
    window.location.href = '/login'
  }
  throw new Error(data.message || '请求失败')
}

// 使用
const articles = await request('/articles?page=1&page_size=10')
const token = await request('/auth/login', {
  method: 'POST',
  body: { username: 'alice', password: 'secret123' },
})
```

---

## 11. 最小可用示例

### 11.1 完整流程（原生 JS）

```html
<!DOCTYPE html>
<html>
<body>
  <div id="app"></div>
  <script>
    const API = 'http://localhost:3000/api'

    // 1. 注册并保存 token
    async function register(username, password) {
      const res = await fetch(`${API}/auth/register`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username, password }),
      })
      const body = await res.json()
      if (body.code !== 0) throw new Error(body.message)

      localStorage.setItem('token', body.data.token)   // token 已含 "Bearer "
      localStorage.setItem('username', username)
      return body.data.token
    }

    // 2. 带认证的请求
    async function authedFetch(path, options = {}) {
      const token = localStorage.getItem('token')
      return fetch(`${API}${path}`, {
        ...options,
        headers: {
          'Content-Type': 'application/json',
          'Authorization': token,   // ⚠️ 原样
          ...options.headers,
        },
      })
    }

    // 3. 发文章
    async function createArticle() {
      const res = await authedFetch('/articles', {
        method: 'POST',
        body: JSON.stringify({
          title: '我的第一篇文章',
          content: '这是正文内容',
          tags: ['测试'],
        }),
      })
      const body = await res.json()
      console.log('创建结果:', body)
      return body.data
    }

    // 4. 点赞
    async function like(articleId) {
      const res = await authedFetch(`/articles/${articleId}/like`, { method: 'POST' })
      const body = await res.json()
      console.log('点赞后:', body.data)   // { liked: true, likes: 6 }
    }

    // 5. 换算
    async function convert(from, to, amount) {
      const res = await fetch(
        `${API}/exchange-rates/convert?from=${from}&to=${to}&amount=${amount}`
      )
      const body = await res.json()
      console.log(`${amount} ${from} = ${body.data.result} ${to}`)
    }

    // 跑一遍
    (async () => {
      await register('demo_user_' + Date.now(), 'secret123')
      const article = await createArticle()
      await like(article.id)
      await convert('USD', 'CNY', '100')
    })()
  </script>
</body>
</html>
```

### 11.2 React + Vite 项目结构建议

```
src/
├── api/
│   ├── client.js        # request 封装
│   ├── auth.js
│   ├── article.js
│   ├── like.js
│   ├── comment.js
│   ├── favorite.js
│   ├── follow.js
│   └── exchange.js
├── hooks/
│   ├── useAuth.js
│   └── usePagination.js
├── pages/
│   ├── Login.jsx
│   ├── ArticleList.jsx
│   ├── ArticleDetail.jsx
│   ├── ArticleEdit.jsx
│   ├── MyFavorites.jsx
│   ├── UserProfile.jsx
│   └── ExchangeTool.jsx
└── components/
    ├── LikeButton.jsx
    ├── FavoriteButton.jsx
    ├── CommentList.jsx
    └── FollowButton.jsx
```

---

## 12. 个人中心（阶段 5 新增）

### 12.1 我的完整资料

```
GET /api/users/me
```

**鉴权**：需要

**成功响应**：

```json
{
  "code": 0, "message": "success",
  "data": {
    "id": 1,
    "username": "alice",
    "bio": "关注分布式系统与汇率市场",
    "article_count": 3,
    "following_count": 5,
    "follower_count": 12,
    "like_count": 8,
    "favorite_count": 4,
    "created_at": "2026-11-15T20:20:08.794+08:00"
  }
}
```

> `bio` 为空字符串表示没填简介，前端可显示「还没有填写个人简介」之类的占位。

### 12.2 修改用户名与简介

```
PUT /api/users/me
```

**鉴权**：需要

**请求体**：

```json
{
  "username": "alice_new",
  "bio": "新的个人简介"
}
```

| 字段 | 必填 | 约束 |
|------|------|------|
| `username` | ✅ | 3~32 字符 |
| `bio` | ❌ | 最多 200 字，传空字符串表示清空 |

> ⚠️ **这是整体提交**：`username` 必传，不能只改 bio 不传 username。

**成功响应**：返回更新后的完整资料（同 12.1）。

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 用户名太短/太长 | 400 | 40000 | `Key: 'UpdateProfileRequest.Username' Error:...` |
| **用户名已被占用** | 409 | 40900 | `该用户名已被占用，请换一个` |
| 简介超 200 字 | 400 | 40000 | `Key: 'UpdateProfileRequest.Bio' Error:...` |

> **改名后历史内容自动显示新名字**：作者名是查询时关联出来的，不是冗余存储，所以过去的文章和评论都会显示新名字，不需要迁移数据。

### 12.3 我的文章 / 点赞 / 评论

```
GET /api/users/me/articles
GET /api/users/me/likes
GET /api/users/me/comments
```

**鉴权**：需要

**查询参数**：`page`、`page_size`

**成功响应**（三个接口格式相同）：

```json
{
  "code": 0, "message": "success",
  "data": {
    "list": [
      {
        "id": 2, "title": "Go 并发入门", "preview": "并发基础",
        "likes": 5, "tags": ["Go"], "author_name": "alice",
        "created_at": "2026-11-15T21:56:11.534+08:00"
      }
    ],
    "total": 3, "page": 1, "page_size": 10
  }
}
```

**三个接口的区别只在排序和筛选**：

| 接口 | 内容 | 排序 |
|------|------|------|
| `/users/me/articles` | 我发布的 | 发布时间倒序 |
| `/users/me/likes` | 我点赞过的 | **点赞时间**倒序 |
| `/users/me/comments` | 我评论过的 | 最近评论时间倒序，**同一篇文章只出现一次** |

---

## 13. 通知（阶段 5 新增）

### 13.1 通知列表

```
GET /api/notifications
```

**鉴权**：需要

**查询参数**：

| 参数 | 类型 | 说明 |
|------|------|------|
| `page` | int | 页码，默认 1 |
| `page_size` | int | 每页条数，默认 10，上限 100 |
| `unread_only` | bool | 只看未读，传 `1` 或 `true` |

**成功响应**：

```json
{
  "code": 0, "message": "success",
  "data": {
    "list": [
      {
        "id": 12,
        "type": "reply",
        "read": false,
        "actor_name": "bob",
        "article_id": 2,
        "article_title": "Go 并发入门",
        "comment_id": 5,
        "comment_preview": "我同意，但要注意性能",
        "created_at": "2026-11-19T14:45:00+08:00"
      }
    ],
    "total": 1,
    "page": 1,
    "page_size": 10,
    "unread_count": 1
  }
}
```

**字段说明**：

| 字段 | 说明 |
|------|------|
| `type` | `comment`（文章被评论）/ `reply`（评论被回复）/ `like`（文章被点赞）/ `follow`（被关注） |
| `read` | 是否已读 |
| `actor_name` | 谁触发的 |
| `article_id` / `article_title` | 关联文章，关注类通知为 `null` |
| `comment_id` / `comment_preview` | 关联评论与摘要（截断 40 字） |
| `unread_count` | **未读总数**，前端不必再单独请求 |

**前端渲染建议**：

```js
function notifyText(n) {
  const t = n.article_title ? `《${n.article_title}》` : '';
  switch (n.type) {
    case 'comment': return `评论了你的文章${t}`;
    case 'reply':   return `回复了你的评论${t}`;
    case 'like':    return `点赞了你的文章${t}`;
    case 'follow':  return '关注了你';
  }
}
// 拼成：「bob 回复了你的评论《Go 并发入门》」
```

### 13.2 未读数（轮询用）

```
GET /api/notifications/unread-count
```

**鉴权**：需要

**成功响应**：

```json
{"code": 0, "message": "success", "data": {"count": 3}}
```

**前端轮询建议**：

```js
setInterval(async () => {
  const d = await request('/notifications/unread-count', { needAuth: true });
  if (d.count !== currentUnread) {
    currentUnread = d.count;
    updateBadge(d.count);   // 只在变化时更新 DOM
  }
}, 30000);
```

> 30 秒一次足够。通知不是强实时需求，轮询比 SSE/WebSocket 简单得多。

### 13.3 标记已读

```
PUT /api/notifications/:id/read     单条
PUT /api/notifications/read-all     全部
```

**鉴权**：需要

**成功响应**：

```json
{"code": 0, "message": "success"}
```

**失败响应**：

| 场景 | HTTP | code | message |
|------|------|------|---------|
| **标记别人的通知** | 404 | 40400 | `通知不存在` |

> 标记别人的通知返回 404 而不是 403——不暴露「这条通知存在但不属于你」这个信息。

---

## 14. 楼内互评（阶段 5 更新）

### 14.1 评论结构变了

**之前**：只能回复楼主，`parent_id` 表示回复对象。

**现在**：楼内任意一条都能回复，用 `reply_to_id`。

```json
// 新开一楼
{"content": "这是第一楼"}

// 回复楼内任意一条（楼主或楼里的回复）
{"content": "我同意", "reply_to_id": 2}
```

> 客户端**只需传 `reply_to_id`**，服务端会自动推导 `parent_id`（所在楼层）。也兼容老用法：只传 `parent_id` 表示回复楼主。

### 14.2 列表响应新增字段

```json
{
  "id": 3,
  "content": "alice replies bob",
  "author_name": "alice",
  "parent_id": 1,          // 属于第一楼
  "reply_to_id": 2,        // 回复的是 id=2 那条
  "reply_to_name": "bob",  // 显示「回复 bob」
  "created_at": "..."
}
```

**前端渲染**：

```jsx
{r.reply_to_name && r.reply_to_name !== r.author_name && (
  <span>回复 <b>{r.reply_to_name}</b></span>
)}
```

### 14.3 楼层结构示例

```
1F  alice  这是第一楼
    ├─ bob    回复 alice    我同意
    └─ alice  回复 bob      性能这块我测过
```

三条评论的 `parent_id` **都是 1**（同一楼），但 `reply_to_id` 分别是 `null`、`1`、`2`。

**「楼里不能再起楼」是结构上的保证**——无论回复第几层，`parent_id` 都指向同一个顶级评论。

### 14.4 错误响应

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 回复不存在的评论 | 404 | 40400 | `评论不存在` |
| 回复已删除的评论 | 404 | 40400 | `评论不存在` |
| 回复其他文章的评论 | 400 | 40000 | `父评论不属于该文章` |
| 只传 `parent_id` 且它本身是回复 | 400 | 40000 | `评论最多支持两级回复` |

---

## 附录：在线调试

启动后端后访问 **http://localhost:3000/swagger/index.html**

- 点右上角 **Authorize** 填入 token（**原样，不加 Bearer**）
- 就能在页面上直接测试所有接口

这是对接时最快的调试方式——先确认接口行为，再写前端代码。

---
