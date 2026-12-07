# 架构设计

> 本文档描述项目的分层架构、目录结构、数据库设计、API 设计与错误码规范。
> 需求与技术栈见 [requirements.md](requirements.md)；开发过程见 [development-journal.md](development-journal.md)。

## 1. 设计原则

- **单一职责**：每层只做一件事。
- **依赖单向**：controller → service → repository → model，不反向依赖。
- **面向接口**：service 依赖 repository 的接口，便于 mock 测试与替换实现。
- **可测试性优先**：业务逻辑集中在 service，不依赖 HTTP 与具体存储。
- **边界校验**：参数在 controller（DTO）层就校验完，非法请求不进入业务与数据库。

## 2. 分层架构

```
router → controller → service → repository → model
                     ↑
                    dto（请求/响应结构，贯穿 controller 与 service）
```

| 层 | 职责 | 不该做什么 |
|----|------|-----------|
| router | 注册路由、挂中间件 | 写业务逻辑 |
| controller | 解析/校验参数、调用 service、组装响应 | 写业务逻辑、直接碰 DB |
| service | 业务逻辑（如点赞原子性、归属校验） | 关心 HTTP、直接写 SQL |
| repository | DB/Redis 读写 | 关心业务规则 |
| model | 数据库结构定义（只带 gorm 标签） | 任何逻辑、API 形状 |
| dto | API 的请求/响应结构（带 json/binding 标签） | 数据库逻辑 |

### 2.1 数据流示例：注册

```
controller: ShouldBindJSON(dto.RegisterRequest) → 校验失败直接 400
  → service: 查重 → 哈希密码 → 生成 JWT
    → repository: Insert user
  ← service 返回 token
← controller: dto.OK(dto.AuthResponse{Token})
```

### 2.2 数据流示例：点赞（阶段 2）

```
controller: 取当前用户(username) + 文章 ID
  → service: 判断是否已赞 → Redis 原子增减 → 异步/同步回写 DB
    → repository: Redis INCR/DECR、DB update
```

## 3. 目录结构（目标态）

```
exchangeapp/
├── CLAUDE.md        # AI/协作者的上下文入口
├── main.go
├── config/          # 配置加载（config.go, db.go, redis.go, config.yml）
├── global/          # 全局依赖（Db, RedisDB）
├── router/          # 路由注册
├── middleware/      # 中间件（JWT 鉴权）
├── controllers/     # HTTP 层：绑定参数、调用 service、返回响应
├── services/        # 业务逻辑层（阶段 1 新增）
├── repositories/    # 数据访问层：接口 + GORM 实现
├── models/          # 数据库模型（User, Article, Tag, ExchangeRate）
├── dto/             # 请求/响应结构（response, auth, article）
├── utils/           # 工具（JWT、密码哈希）
└── docs/            # 项目文档
```

## 4. 数据库设计

### 4.1 ER 关系

```
User 1 ──< Article        （作者关系，阶段 1 接入）
Article >──< Tag           （多对多，中间表 article_tags）
Article 1 ──< Comment      （阶段 2）
User >──< User             （关注关系，阶段 2）
User >──< Article          （收藏关系，阶段 2）
User 1 ──< Like            （点赞关系，阶段 2）
```

### 4.2 表结构（阶段 1 实现，已对齐实际建表结果）

> **重要**：GORM 对**未指定 `type` 的 string 字段**在 MySQL 下默认映射为 `longtext`，而 MySQL 不允许对 `longtext` 整列建索引（Error 1170）。
> 因此所有需要索引/唯一约束/排序的字段都**显式声明了类型与长度**。详见 [troubleshooting.md #8](troubleshooting.md)。

**users**

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | bigint unsigned | PK, auto | 主键 |
| created_at / updated_at / deleted_at | datetime(3) | 索引 | GORM 内嵌字段（软删除） |
| username | varchar(32) | uniqueIndex, not null | 登录名，与 `dto` 的 `max=32` 对齐 |
| password | varchar(255) | not null | bcrypt 哈希（固定 60 字符，留余量给 argon2） |

**articles**

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | bigint unsigned | PK, auto | 主键 |
| title | varchar(200) | not null, index | 标题（可排序、可前缀检索） |
| content | text | not null | 正文（确实需要长文本） |
| preview | varchar(500) | | 摘要，列表页展示 |
| likes | bigint | default 0 | 点赞数（阶段 2 接入 Redis 计数） |
| user_id | bigint unsigned | index, not null, FK→users.id | 作者 |

**tags**

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | bigint unsigned | PK, auto | 主键 |
| name | varchar(32) | uniqueIndex, not null | 标签名（**必须显式声明**，否则 longtext 建索引失败） |

**article_tags**（GORM 自动生成的中间表）

| 字段 | 类型 | 说明 |
|------|------|------|
| article_id | bigint unsigned | 文章 ID（联合主键） |
| tag_id | bigint unsigned | 标签 ID（联合主键） |

**exchange_rates**

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | bigint unsigned | PK, auto | 主键 |
| from_currency | varchar(8) | not null, 联合唯一索引 priority:1 | ISO 4217 货币码 |
| to_currency | varchar(8) | not null, 联合唯一索引 priority:2 | 同上 |
| rate | **decimal(20,8)** | not null | 汇率（精确十进制，**不用 double**） |
| date | datetime(3) | not null, 联合唯一索引 priority:3 | **汇率生效日**（非拉取时刻） |

> **为什么 rate 用 decimal 而非 double**：`float64` 是二进制浮点，`0.1+0.2 != 0.3`，金额换算会累积误差。`decimal(20,8)` = 20 位总长、8 位小数，足够覆盖任何真实汇率。详见 [troubleshooting.md #31](troubleshooting.md)。
>
> **为什么 date 参与唯一索引**：定时任务每小时拉取，但外部数据每天更新一次。`(from_currency, to_currency, date)` 唯一索引让重复插入被数据库原子拒绝。**date 必须存「汇率生效日」而非拉取时刻**——存拉取时刻的话每次秒数都不同，唯一索引永不冲突，去重失效。
>
> **为什么不用 GORM 默认类型**：`decimal.Decimal` 是自定义类型，GORM 无法推断 SQL 类型，必须显式声明 `type:decimal(20,8)`（参考 [troubleshooting.md #8](troubleshooting.md)）。

### 4.3 索引策略

- `users.username` 唯一索引：登录查询高频，且需保证唯一。
- `articles.user_id` 普通索引：查「某作者的文章」（个人主页、我的文章）。
- `articles.title` 索引：支持按标题前缀检索与排序。
- `article_tags(article_id, tag_id)` 联合主键：中间表天然去重。
- `exchange_rates(from_currency, to_currency, date)` 联合唯一索引：既做去重约束，又服务换算查询（前两列精确匹配 + 第三列有序，无需 filesort）。
- 关键词搜索 `title/content LIKE '%kw%'` **无法用索引**（前导通配符导致索引失效），数据量大时考虑全文索引或 ES（记录为已知限制）。

## 5. API 设计

### 5.1 约定

- 基础路径：`/api`
- 认证：`Authorization: Bearer <token>`
- 成功响应：`{ "code": 0, "message": "success", "data": ... }`
- 失败响应：`{ "code": <业务码>, "message": "..." }`
- 列表响应：`data: { list, total, page, page_size }`

### 5.2 接口清单

| 方法 | 路径 | 鉴权 | 说明 | 阶段 |
|------|------|------|------|------|
| POST | /api/auth/register | 否 | 注册 | 1 |
| POST | /api/auth/login | 否 | 登录 | 1 |
| GET | /api/auth/me | 是 | 当前用户信息 | 1 |
| POST | /api/articles | 是 | 创建文章 | 1 |
| GET | /api/articles | 否 | 文章列表（分页/搜索/标签） | 1 |
| GET | /api/articles/:id | 否 | 文章详情 | 1 |
| PUT | /api/articles/:id | 是 | 更新文章（仅作者） | 1 |
| DELETE | /api/articles/:id | 是 | 删除文章（仅作者） | 1 |
| POST | /api/articles/:id/like | 是 | 点赞（幂等） | 2 ✅ |
| DELETE | /api/articles/:id/like | 是 | 取消点赞（幂等） | 2 ✅ |
| GET | /api/articles/:id/like | 是 | 查询点赞状态 | 2 ✅ |
| GET | /api/articles/:id/comments | 否 | 评论列表 | 2 ✅ |
| POST | /api/articles/:id/comments | 是 | 发表评论/回复 | 2 ✅ |
| DELETE | /api/comments/:id | 是 | 删除评论（仅作者） | 2 ✅ |
| POST | /api/users/:id/follow | 是 | 关注（幂等） | 2 ✅ |
| DELETE | /api/users/:id/follow | 是 | 取消关注（幂等） | 2 ✅ |
| GET | /api/users/:id/following | 否 | 关注列表 | 2 ✅ |
| GET | /api/users/:id/followers | 否 | 粉丝列表 | 2 ✅ |
| GET | /api/users/:id | 可选 | 用户主页 | 2 ✅ |
| GET | /api/users/me | 是 | 我的完整资料（含统计） | 5 ✅ |
| PUT | /api/users/me | 是 | 修改用户名与简介 | 5 ✅ |
| GET | /api/users/me/articles | 是 | 我发布的文章 | 5 ✅ |
| GET | /api/users/me/likes | 是 | 我点赞过的文章 | 5 ✅ |
| GET | /api/users/me/comments | 是 | 我评论过的文章 | 5 ✅ |
| GET | /api/notifications | 是 | 我的通知（含未读数） | 5 ✅ |
| GET | /api/notifications/unread-count | 是 | 未读通知数 | 5 ✅ |
| PUT | /api/notifications/:id/read | 是 | 标记单条已读 | 5 ✅ |
| PUT | /api/notifications/read-all | 是 | 全部标记已读 | 5 ✅ |
| POST | /api/articles/:id/favorite | 是 | 收藏（幂等） | 2 ✅ |
| DELETE | /api/articles/:id/favorite | 是 | 取消收藏（幂等） | 2 ✅ |
| GET | /api/articles/:id/favorite | 是 | 查询收藏状态 | 2 ✅ |
| GET | /api/users/me/favorites | 是 | 我的收藏 | 2 ✅ |
| GET | /api/exchange-rates | 否 | 汇率列表（分页 + 币种筛选） | 3 ✅ |
| GET | /api/exchange-rates/convert | 否 | 货币换算 | 3 ✅ |
| POST | /api/exchange-rates | 是 | 手工录入汇率（兜底） | 3 ✅ |

### 5.3 列表查询参数（阶段 1）

`GET /api/articles?page=1&page_size=10&keyword=go&tag=gin`

| 参数 | 默认 | 约束 | 说明 |
|------|------|------|------|
| page | 1 | ≥1 | 页码；`0` 或未传均归一化为 1 |
| page_size | 10 | 1~100 | 每页条数；超 100 **截断**为 100，负数返回 400 |
| keyword | 空 | | 标题/内容模糊搜索 |
| tag | 空 | | 按标签名筛选 |

> **校验分工**（重要）：DTO 的 `binding` 只拦**格式非法**（负数 → 400）；默认值与截断属于**业务归一化**，在 service 层完成。
> 两处都写会产生语义冲突：binding 的 `max=100` 会让 service 的截断代码成为死代码。
> 另外不要用 `omitempty`——它会把 `0` 当作「未传」而跳过校验（见 troubleshooting #9）。

### 5.4 阶段 1 接口示例

**注册**

```http
POST /api/auth/register
Content-Type: application/json

{"username": "alice", "password": "secret123"}
```

```json
201 Created
{"code":0,"message":"success","data":{"token":"Bearer eyJhbGciOi..."}}
```

失败：用户名已存在 → `409` `{"code":40900,"message":"用户名已存在"}`

**登录** —— 成功 200 同上；失败统一返回 `401` `{"code":40100,"message":"用户名或密码错误"}`
（用户不存在与密码错误返回**同一文案**，防止用户名枚举）

**创建文章**（需鉴权）

```http
POST /api/articles
Authorization: Bearer <token>
Content-Type: application/json

{
  "title": "Go 并发入门",
  "content": "goroutine 与 channel 的基本用法",
  "preview": "并发基础",
  "tags": ["Go", "并发"]
}
```

```json
201 Created
{
  "code": 0, "message": "success",
  "data": {
    "id": 1,
    "title": "Go 并发入门",
    "content": "goroutine 与 channel 的基本用法",
    "preview": "并发基础",
    "likes": 0,
    "tags": ["Go", "并发"],
    "author_id": 1,
    "author_name": "alice",
    "created_at": "2026-11-15T20:21:06.366+08:00",
    "updated_at": "2026-11-15T20:21:06.367+08:00"
  }
}
```

> `tags` 传重复名称会自动去重；不存在的标签自动创建（find-or-create）。
> 文章与标签的写入在同一事务内完成，任一步失败全部回滚。

**文章列表**

```json
200 OK
{
  "code": 0, "message": "success",
  "data": {
    "list": [
      {
        "id": 1,
        "title": "Go 并发入门",
        "preview": "并发基础",
        "likes": 0,
        "tags": ["Go", "并发"],
        "author_name": "alice",
        "created_at": "2026-11-15T20:21:06.366+08:00"
      }
    ],
    "total": 1, "page": 1, "page_size": 10
  }
}
```

> 列表项是 `ArticleSummary`（**不含 content 全文**），减少传输量；详情接口才返回全文。
> 无数据时 `list` 为 `[]` 而非 `null`，前端可直接遍历。

**更新 / 删除** —— 均需鉴权且**仅作者本人**，否则 `403` `{"code":40300,"message":"无权操作该资源"}`

**错误响应汇总（阶段 1 实测）**

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 用户名已存在 | 409 | 40900 | 用户名已存在 |
| 用户名或密码错误 | 401 | 40100 | 用户名或密码错误 |
| 缺少认证信息 | 401 | 40100 | 缺少认证信息 |
| token 无效/过期 | 401 | 40100 | 认证信息无效或已过期 |
| 修改他人文章 | 403 | 40300 | 无权操作该资源 |
| 文章不存在 | 404 | 40400 | 文章不存在 |
| 非法文章 ID（如 `abc`） | 400 | 40000 | 无效的文章 ID |
| 缺必填字段 | 400 | 40000 | Key: '...' Error:Field validation ... |
| 未预期错误 | 500 | 50000 | 服务器内部错误（详情只进日志） |

### 5.5 点赞接口（阶段 2）

**设计为 RESTful 三件套而非 toggle**

```
POST   /api/articles/:id/like   点赞（幂等：重复调用结果仍是「已点赞」）
DELETE /api/articles/:id/like   取消（幂等：重复调用结果仍是「未点赞」）
GET    /api/articles/:id/like   查询当前用户是否已赞
```

> **为什么不用 `POST /like` 做 toggle**：toggle 非幂等，用户双击或网络重试时最终状态取决于请求次数的奇偶性。三件套无论重复多少次结果一致。详见 [troubleshooting.md #16](troubleshooting.md)。

**响应**

```json
200 OK
{"code":0,"message":"success","data":{"liked":true,"likes":2}}
```

同时返回「是否已赞」和「最新总数」，前端拿到响应就能更新 UI，不用再发一次查询。

**数据分层**

| 数据 | 存放 | 角色 | 丢了怎么办 |
|------|------|------|-----------|
| 谁赞了哪篇 | MySQL `likes` 表 | **权威** | 不可重建 |
| 点赞总数 | MySQL `articles.likes` 列 | **冗余计数**（同事务更新） | 可从 `likes` 表 COUNT 重建 |
| 点赞总数 | Redis `article:like_count:{id}` | **读缓存** | 从 `articles.likes` 重建 |

**读写路径**

```
写：事务(插入 likes 记录 + articles.likes 加一) → 成功后 DEL 缓存键
读：GET Redis → 命中返回
              → miss → 读 articles.likes → 回填（TTL 5min + 0~60s 抖动）
              → Redis 故障 → 降级直接读 MySQL
```

**likes 表结构**

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | bigint unsigned | PK, auto | 主键 |
| user_id | bigint unsigned | 联合唯一索引 priority:1 | 点赞用户 |
| article_id | bigint unsigned | 联合唯一索引 priority:2, index | 被赞文章 |
| created_at | datetime(3) | index | 用于「我赞过的文章」按时间排序 |

> **不使用 `gorm.Model`**：它自带 `deleted_at` 软删除，而软删除会让 `(user_id, article_id)` 唯一索引失效——取消点赞后无法再次点赞，因为索引仍认为记录存在。点赞是「取消即删除」语义，硬删除才对。
>
> **联合唯一索引是防重复的唯一可靠手段**：应用层「先查再插」在并发下必然失效（两个请求同时查到「没点过」，然后都插入）。只有数据库的唯一索引能在原子层面裁决。实测 20 个并发请求点赞同一文章，`likes` 表只有 1 行。

### 5.6 评论接口（阶段 2）

**两级楼中楼结构**

```
comments 表
  id=1  parent_id=NULL  →  顶级评论（楼）
  id=2  parent_id=1     →  回复
  id=3  parent_id=2     →  ❌ 拒绝（400），只允许两级
```

**接口**

| 方法 | 路径 | 鉴权 | 说明 |
|------|------|------|------|
| GET | /api/articles/:id/comments | 否 | 评论列表（游客可浏览讨论） |
| POST | /api/articles/:id/comments | 是 | 发表评论（带 `parent_id` 即为回复） |
| DELETE | /api/comments/:id | 是 | 删除评论（仅作者） |

**创建请求**

```json
// 顶级评论
{"content": "这是顶级评论"}

// 回复
{"content": "这是回复", "parent_id": 1}
```

**列表响应**

```json
{
  "code": 0, "message": "success",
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
            "id": 2, "content": "这是回复", "deleted": false,
            "author_id": 2, "author_name": "bob",
            "parent_id": 1, "created_at": "2026-11-15T22:45:57.858+08:00"
          }
        ]
      }
    ],
    "total": 1, "page": 1, "page_size": 10
  }
}
```

**删除后的占位**

```json
{
  "list": [{
    "id": 1, "content": "", "deleted": true,
    "author_name": "alice",
    "replies": [{"id": 2, "content": "这是回复", "deleted": false}]
  }],
  "total": 0
}
```

> **注意 `total: 0` 但列表有 1 条**——这是设计意图：`total` 只统计未删除的顶级评论，但列表要返回已删除的占位以维持对话完整（否则回复会变成孤儿）。

**comments 表结构**

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | bigint unsigned | PK, auto | 主键 |
| article_id | bigint unsigned | 联合索引 `idx_article_parent` priority:1 | 所属文章 |
| user_id | bigint unsigned | index | 评论者 |
| content | varchar(500) | not null | 内容 |
| parent_id | bigint unsigned | 联合索引 priority:2 + **单独 index**，可 NULL | NULL=顶级评论 |
| created_at / updated_at / deleted_at | datetime(3) | | 软删除 |

> **`parent_id` 为什么单独建索引**：查回复是 `WHERE parent_id IN (?)`，跳过了联合索引左列 `article_id`，违反最左前缀原则用不上 `idx_article_parent`。
>
> **`parent_id` 为什么用 `*uint`**：`nil` 表示「无父级」，与 SQL 的 `NULL` 语义一致；用 `0` 会与「父评论 ID 为 0」混淆，且无法区分「没传」和「传了 0」。

**查询固定 3 次 SQL**

```
1. COUNT 顶级评论总数（默认作用域，不含已删除）
2. 查一页顶级评论（Unscoped，含已删除占位）
3. WHERE parent_id IN (?,?,...) 批量查这一页所有回复（Unscoped）
```

无论多少评论，查询次数恒定。回复用 map 按 `parent_id` 分组，避免 O(n²) 双重循环。

**回复时的四道校验**

| # | 校验 | 失败返回 |
|---|------|---------|
| 1 | 文章必须存在 | 404 文章不存在 |
| 2 | 父评论必须存在且未删除 | 404 评论不存在 |
| 3 | 父评论必须属于同一篇文章 | 400 父评论不属于该文章 |
| 4 | 父评论自身必须是顶级评论 | 400 最多支持两级回复 |

> 第 3 条防的是客户端伪造 `parent_id` 跨文章挂载——否则回复会挂到另一篇文章的评论下，在本文章列表中永久不可见。

### 5.7 收藏接口（阶段 2）

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | /api/articles/:id/favorite | 收藏（幂等） |
| DELETE | /api/articles/:id/favorite | 取消收藏（幂等） |
| GET | /api/articles/:id/favorite | 查询是否已收藏 |
| GET | /api/users/me/favorites | 我的收藏列表（分页） |

**响应**

```json
// 收藏/取消/状态
{"code":0,"message":"success","data":{"favorited":true}}

// 我的收藏列表
{
  "code": 0, "message": "success",
  "data": {
    "list": [{
      "id": 3, "title": "article three", "preview": "", "likes": 0,
      "tags": [], "author_name": "alice",
      "created_at": "2026-11-15T22:46:35.193+08:00",
      "favorited_at": "2026-11-16T11:52:51.371+08:00"
    }],
    "total": 1, "page": 1, "page_size": 10
  }
}
```

**favorites 表结构**

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | bigint unsigned | PK, auto | 主键 |
| user_id | bigint unsigned | 联合唯一索引 priority:1 | 收藏者 |
| article_id | bigint unsigned | 联合唯一索引 priority:2, index | 被收藏文章 |
| created_at | datetime(3) | index | 收藏时间（也是列表排序依据） |

**与点赞模块的设计对照**

| 维度 | 点赞 | 收藏 |
|------|------|------|
| 公开展示计数 | ✅ 文章上显示 | ❌ 不显示 |
| Redis 缓存 | ✅ 有 | ❌ **无** |
| 冗余计数字段 | ✅ `articles.likes` | ❌ 无 |
| 访问模式 | 高频读 | 低频 |

> **收藏为什么不用缓存**：收藏数不公开展示，唯一查询是「我的收藏列表」——低频且必须 JOIN 文章表拿详情。加缓存只有复杂度没有收益。判断依据是**访问模式**，不是「用了 Redis 显得高级」。

**列表查询的三个要点**

```sql
SELECT articles.*, favorites.created_at AS favorited_at
FROM favorites
JOIN articles ON articles.id = favorites.article_id AND articles.deleted_at IS NULL
WHERE favorites.user_id = ?
ORDER BY favorites.created_at DESC
LIMIT 10 OFFSET 0
```

1. **JOIN 一次查完**：分页、排序、关联在同一条 SQL 语义内。两步查询（先查 ID 再查文章）无法正确分页。
2. **按 `favorites.created_at` 排序**：用户想看「最近收藏的」而非「最近发布的」。
3. **JOIN 带 `articles.deleted_at IS NULL`**：文章软删除后从列表消失，但收藏记录保留（文章恢复后关系自动恢复）。

**`Scan` 后需手动补关联**

GORM 的 `Preload` 只对 `Find`/`First` 生效，对 `Scan` **无效**。所以收藏列表分两步：

```
1. JOIN 查出一页文章（含 favorited_at）
2. WHERE id IN (?) 批量补标签与作者（Find + Preload，这次生效）
```

> **注意**：`IN` 查询不保证返回顺序，必须用 map 按 ID 索引后还原原始顺序，否则「按收藏时间倒序」失效。

**路径用 `me` 而非 `:id`**

`GET /api/users/me/favorites` 而不是 `/users/:id/favorites`：`me` 由服务端从 token 解析，客户端无从指定查谁，**从设计上消除越权面**，比依赖 `id == 当前用户` 的校验更可靠（校验会漏写，结构不会）。

### 5.8 关注接口（阶段 2）

| 方法 | 路径 | 鉴权 | 说明 |
|------|------|------|------|
| POST | /api/users/:id/follow | 是 | 关注（幂等） |
| DELETE | /api/users/:id/follow | 是 | 取消关注（幂等） |
| GET | /api/users/:id/following | 否 | 关注列表（公开） |
| GET | /api/users/:id/followers | 否 | 粉丝列表（公开） |
| GET | /api/users/:id | 可选 | 用户主页 |

**权限划分的理由**

| 接口 | 鉴权 | 理由 |
|------|------|------|
| 关注/取关 | 需登录 | 必须有「我」这个主体 |
| 关注/粉丝列表 | 公开 | 社交产品的核心是让人看到连接关系 |
| 用户主页 | **可选鉴权** | 公开数据，但登录后额外返回 `is_following` |

**follows 表结构（自关联）**

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | bigint unsigned | PK, auto | 主键 |
| follower_id | bigint unsigned | 联合唯一索引 `uk_follow` priority:1 | 关注者（主动方） |
| following_id | bigint unsigned | 联合唯一索引 priority:2 + **单独 index** | 被关注者（被动方） |
| created_at | datetime(3) | index | 关注时间 |

> **为什么不用 GORM 的 `many2many` 自关联**：
> 1. 生成的中间表两个外键列都叫 `user_id`，需额外配置；
> 2. 无法表达**方向性**——`A 关注 B` 与 `B 关注 A` 是两条独立记录，不是同一条关系的两面；
> 3. 无法携带关注时间等属性。
>
> **`following_id` 为什么单独建索引**：查粉丝是 `WHERE following_id = ?`，跳过联合索引左列 `follower_id`，违反最左前缀。

**主页响应**

```json
// 已登录且已关注
{"code":0,"message":"success","data":{
  "id":2,"username":"bob",
  "following_count":1,"follower_count":1,
  "is_following":true
}}

// 未登录（同一用户）
{"code":0,"message":"success","data":{
  "id":2,"username":"bob",
  "following_count":1,"follower_count":0,
  "is_following":false
}}
```

**OptionalAuthMiddleware**

主页用可选鉴权而非强制鉴权：

```go
api.GET("/users/:id", middleware.OptionalAuthMiddleware(), followController.Profile)
```

| token 情况 | 行为 |
|-----------|------|
| 无 token | 放行，`is_following` 恒为 false |
| 有效 token | 解析身份，返回真实的 `is_following` |
| **无效/过期 token** | **放行**（降级为未登录），不返回 401 |

> **为什么**：公开内容的访问不应因为「附带凭证过期」而被阻断。用户只是浏览主页，不该被强制跳登录页。
>
> **安全警告**：`OptionalAuthMiddleware` **只能用于公开数据接口**。写接口用错它就是越权漏洞（攻击者不带 token 也能通过）。

**关注/粉丝列表的对称查询**

两个方向的 SQL 完全对称，只有两列互换：

```sql
-- 关注列表：JOIN 被关注者，过滤关注者
JOIN users ON users.id = follows.following_id AND users.deleted_at IS NULL
WHERE follows.follower_id = ?

-- 粉丝列表：JOIN 关注者，过滤被关注者
JOIN users ON users.id = follows.follower_id AND users.deleted_at IS NULL
WHERE follows.following_id = ?
```

抽成参数化函数 `listByDirection(joinCol, filterCol, ...)`，避免两份几乎相同的 SQL 出现「改一忘一」。

**业务校验**

| 规则 | 返回 | 理由 |
|------|------|------|
| 不能关注自己 | 400 | 请求本身不合法（换任何身份都不行），不是权限问题 |
| 目标用户必须存在 | 404 | 否则留下指向不存在用户的关注记录 |
| 重复关注 | 200（幂等） | 与点赞、收藏一致 |
| 列表查询目标用户不存在 | 404 | 否则空列表无法区分「用户不存在」与「没关注任何人」 |

### 5.9 汇率接口（阶段 3）

| 方法 | 路径 | 鉴权 | 说明 |
|------|------|------|------|
| GET | /api/exchange-rates | 否 | 汇率列表（分页 + 币种筛选） |
| GET | /api/exchange-rates/convert | 否 | 货币换算 |
| POST | /api/exchange-rates | 是 | 手工录入（外部 API 不可用时的兜底） |

**路径风格**：`/exchange-rates`（kebab-case）而非 `/exchangeRates`，与 `/articles`、`/users` 一致。

**数据流**

```
定时任务（每小时）
    ↓ GET api.frankfurter.dev/v1/latest?from=USD
外部汇率 API（欧洲央行数据，无需 key、无配额）
    ↓ json.RawMessage → decimal.NewFromString
MySQL exchange_rates（DECIMAL(20,8) + 联合唯一索引去重）
    ↓ 查询时回填
Redis exchange:rate:{from}:{to}（TTL 10min + 0~60s 抖动）
    ↓
客户端查询（不碰外部 API）
```

> **外部依赖在写入侧而非读取侧**：第三方挂了只是数据不新鲜，用户查询完全不受影响。如果放读取侧实时调用，第三方一挂接口就 500，且每个用户请求都消耗配额。

**换算示例**

```http
GET /api/exchange-rates/convert?from=USD&to=CNY&amount=100
```

```json
{"code":0,"message":"success","data":{
  "from_currency":"USD","to_currency":"CNY",
  "amount":"100","rate":"6.6719","result":"667.19",
  "rate_date":"2026-11-13T08:00:00+08:00"
}}
```

**精度处理（三层绕开 float64）**

| 层 | 做法 | 原因 |
|----|------|------|
| DTO | `Rate string` / `Amount string` | `encoding/json` 解析 JSON 数字默认用 float64，用 string 接收才不经过 float |
| Service | `decimal.NewFromString` | 不经过 float64，十进制精度完整保留 |
| Model | `DECIMAL(20,8)` | 数据库层面就是精确十进制 |

> **外部 API 同理**：`rates` 用 `map[string]json.RawMessage` 接收而非 `map[string]float64`，否则精度在解析阶段就丢失。

**缓存设计**

| 项 | 值 |
|----|-----|
| key | `exchange:rate:{from}:{to}` |
| value | `"6.6719\|1794528000"`（汇率 + 生效日 unix 时间戳） |
| TTL | 10min + 0~60s 随机抖动 |

> **为什么缓存复合值**：换算响应需要返回 `rate_date`。只缓存数值的话，命中缓存后还得查库拿日期——缓存就失去意义了。
>
> **为什么 TTL 比点赞长**：汇率由定时任务每小时更新，数据变化慢；点赞数随时在变。

**错误响应**

| 场景 | HTTP | code | message |
|------|------|------|---------|
| 币种对不存在 | 404 | 40400 | 该币种对的汇率不存在 |
| 金额格式非法或为负 | 400 | 40000 | 金额格式非法或为负数 |
| 汇率格式非法或非正 | 400 | 40000 | 汇率格式非法或必须为正数 |
| 源目标币种相同 | 400 | 40000 | 源币种与目标币种不能相同 |

**定时任务**

| 项 | 设计 |
|----|------|
| 触发 | 启动时立即一次 + 每小时一次（`time.Ticker`） |
| 失败处理 | 只记日志，不 panic、不中断循环 |
| 去重 | 联合唯一索引 `(from_currency, to_currency, date)` |
| HTTP 超时 | 30s |
| 响应体上限 | 1MB（`io.LimitReader`） |

> **为什么用 Ticker 而非 Sleep**：Sleep 会让间隔随单次执行耗时漂移（拉取用了 3 秒，实际间隔变成 1h+3s），Ticker 保持固定节奏。
>
> **为什么 Date 存生效日而非拉取时刻**：存拉取时刻的话每次秒数都不同，唯一索引永不冲突，去重完全失效。

## 6. 错误码规范

| code | HTTP | 含义 |
|------|------|------|
| 0 | 200/201 | 成功 |
| 40000 | 400 | 参数错误 |
| 40100 | 401 | 未登录 / token 无效 |
| 40300 | 403 | 无权限（如修改他人文章） |
| 40400 | 404 | 资源不存在 |
| 40900 | 409 | 冲突（如用户名已存在） |
| 50000 | 500 | 服务器内部错误 |

> 约定：`code` 的前三位对应 HTTP 状态码，便于前后端排查。业务错误统一由 service 返回 `error`，controller 负责映射为 code。

## 7. 鉴权流程

```
1. 注册/登录 → service 生成 JWT（HS256，payload: username + exp）
2. 客户端后续请求带 Authorization: Bearer <token>
3. AuthMiddleware 解析 token → 校验签名与过期 → ctx.Set("username", username)
4. controller/service 从 ctx 取 username，用于归属校验
```

已知限制：JWT 签发后**无法主动吊销**，需要登出/封禁能力时应引入 Redis 黑名单（记录到未来改进项）。

## 8. 关键决策

- **为什么引入 service 层**：业务规则集中、可 mock 测试、存储替换只改 repository。
- **Redis 定位**：缓存与计数，不作为主存储；数据可重建的才放 Redis。
- **DTO 与 model 分离**：避免把数据库结构直接暴露给 API，请求/响应字段可独立演进。
- **middleware 单数命名**：Go 惯例用单数包名，从 `middlewares/` 统一为 `middleware/`。
- **页码分页**：博客列表需跳页与总数；游标分页留给未来的关注流。
- **事务边界放在 repository**：`CreateWithTags` / `UpdateWithTags` 内部用 `db.Transaction` 包住「写文章 + 写中间表」。service 只决定「写什么」，不关心「怎么保证原子性」。同时把裸 `Create` / `Update` 从接口删除，防止有人绕过事务直接调。
- **仓库层翻译 ORM 错误**：`repositories.ErrNotFound` / `ErrDuplicateKey` 让 service 不必 `import gorm`。换 ORM 时只改仓库实现，业务层零改动（依赖倒置的实际收益）。
- **错误映射集中在 controller**：service 返回语义化 error（`ErrForbidden`），controller 的 `respondError` 翻译成 HTTP 状态 + 业务码。service 不依赖 `net/http`，未来加 gRPC/CLI 不用改业务层。
- **500 只返回泛化文案**：真实错误写日志。`err.Error()` 可能暴露表名、字段名、SQL 片段，是攻击者侦察的信息源。
- **超限分页参数截断而非报错**：`page_size=99999` 是一行 URL 就能发起的资源耗尽攻击；截断既保护服务端又不打断正常用户。
- **路由拆两个 Group**：Gin 中间件按注册顺序生效，`api.Use()` 只影响之后注册的路由。用结构（两个 Group）表达意图，比依赖顺序可靠。
- **GORM 字段显式声明类型**：未指定 `type` 的 string 在 MySQL 下映射 `longtext`，无法建索引（Error 1170）。

## 9. 实现与设计的对应关系

| 层 | 文件 | 职责 |
|----|------|------|
| model | `user`、`article`、`tag`、`like`、`comment`、`favorite`、`follow`、`notification`、`exchange_rate` | 只有 gorm 标签，显式声明类型 |
| dto | `response`、`code`、`auth`、`article`、`like`、`comment`、`favorite`、`follow`、`notification`、`profile`、`exchange_rate` | API 形状 + binding 校验 + 错误码常量 |
| repository | `user`、`article`、`tag`、`like`、`comment`、`favorite`、`follow`、`notification`、`exchange_rate`、`errors` | 接口 + GORM 实现，翻译 ORM 错误 |
| service | `auth`、`article`、`like`、`comment`、`favorite`、`follow`、`profile`、`notification`、`exchange_rate` | 业务规则：事务、归属校验、分页归一化、缓存策略、精确计算、model→DTO |
| controller | `auth`、`article`、`like`、`comment`、`favorite`、`follow`、`profile`、`notification`、`exchange_rate`、`page`、`health`、`error_handler` | 参数绑定、调用 service、错误映射 |
| middleware | `auth_middlewares`（强制/可选鉴权）、`rate_limit`（Redis 限流）、`body_limit`（请求体上限）、`metrics`（Prometheus） | 横切关注点 |
| fetcher | `exchange_rate_fetcher` | 定时拉取外部数据，失败不影响主服务 |
| web | `templates/index.html`、`static/app.{css,js}`、`embed.go` | 前端页面与资源，`go:embed` 打包 |
| router | `router.go` | **唯一依赖装配点**：repo → service → controller |

**依赖流向**：`router → controller → service → repository → model`，单向向下，无反向依赖。

**依赖注入**：repository 通过 `NewXxxRepository(db *gorm.DB)` 接收连接；service 依赖 repository **接口**；controller 依赖 service **接口**。因此单测时可逐层替换为 mock，不需要真实数据库。

**路由分组（安全相关）**：

| Group | 中间件 | 路由 |
|-------|--------|------|
| `/` | 无 | `/healthz`、`/metrics`、`/swagger/*`、`/static/*`、前端首页 |
| `/api` | 请求体限制 | 注册/登录、文章读、评论读、关注列表、用户主页、汇率读写 |
| `/api` + AuthMiddleware | JWT 校验 | 文章写、点赞、评论写、收藏、关注/取关、个人中心、通知、汇率录入 |
| `/api` + OptionalAuthMiddleware | 可选 JWT | `GET /users/:id`（主页，未登录也能看） |
| `/api/auth` + RateLimit(10/分) | 认证接口严格限流 | 注册、登录 |
| 写操作 + RateLimit(60/分) | 防脚本刷内容 | 创建/更新/删除文章 |

验证方法：启动日志里公开路由显示 `(3 handlers)`，带中间件的显示 `(4 handlers)`——多出的那个就是中间件。

## 10. 测试架构

### 10.1 分层策略

```
        /\
       /  \      E2E（手动 curl，67 个用例，阶段 1~3 完成）
      /____\
     /      \    集成测试（47 个，真实 MySQL，130 秒）
    /________\
   /          \  单元测试（65 个，mock + miniredis，3 秒）
  /____________\
```

| 层 | 测试方式 | 数量 | 耗时 | 验证什么 |
|----|---------|------|------|---------|
| service | mock | 65 | 3 秒 | 业务规则：归属校验、幂等、分页归一化、精度 |
| repository | 真实 MySQL | 47 | 130 秒 | SQL 正确性：唯一索引、事务、JOIN、DECIMAL |

### 10.2 文件组织

Go 强制测试文件与代码同目录：

```
services/
├── auth_service.go
├── auth_service_test.go        ← 与代码同目录
├── article_service_test.go
├── like_service_test.go
├── comment_service_test.go
├── follow_service_test.go
├── exchange_rate_service_test.go
└── mocks_test.go               ← 共享的 mock（不进生产构建）

repositories/
├── setup_test.go               ← 集成测试基础设施
├── like_repo_test.go
├── comment_repo_test.go
├── favorite_repo_test.go
├── exchange_rate_repo_test.go
├── article_repo_test.go
└── follow_repo_test.go
```

**全部使用外部测试包**（`package services_test` / `package repositories_test`）：

- 只能访问导出标识符 → 强制验证「公开 API 是否够用」
- 避免测试耦合内部实现 → 重构不会让测试全挂

### 10.3 依赖处理

| 依赖 | 测试方案 | 理由 |
|------|---------|------|
| MySQL | 独立库 `blogdb_test` + 真实连接 | 核心测试点依赖 MySQL 特有行为（唯一索引错误码、`GREATEST`、`DECIMAL`），SQLite 测不出 |
| Redis | miniredis（纯 Go 内存实现） | `likeService` 依赖具体 `*redis.Client` 而非接口，为测试改造生产代码属过度设计；miniredis 还能 `Close()` 模拟故障 |
| Repository | 手写 mock | 接口方法少（3~7 个），手写比 mockgen 更直观且可定制行为 |

**集成测试的开关**：

```go
dsn := os.Getenv("TEST_DB_DSN")
if dsn == "" {
    t.Skip("TEST_DB_DSN 未设置，跳过集成测试")
}
```

无数据库环境下 `go test ./...` 不会失败，只是跳过集成测试。

**运行方式**：

```bash
# 只跑单元测试（快，无需数据库）
go test ./services/

# 跑全部（含集成测试）
TEST_DB_DSN="root:密码@tcp(127.0.0.1:3306)/blogdb_test?charset=utf8mb4&parseTime=True&loc=Local" \
  go test ./...
```

### 10.4 关键测试点索引

| 测试 | 验证的设计 |
|------|-----------|
| `TestLikeRepo_ConcurrentLikes` | 20 并发点赞仅 1 次成功（唯一索引原子裁决） |
| `TestLike_RedisDownDegrades` | Redis 故障时降级读库 |
| `TestCommentRepo_ListTopLevel_ExcludesDeletedFromTotal` | 软删除双作用域（列表含占位、计数不含） |
| `TestFavoriteRepo_ListByUser_OrderedByFavoritedAt` | 按收藏时间而非发布时间排序 |
| `TestArticleRepo_UpdateWithTags_DoesNotTouchLikes` | `Select` 限定字段，不清零点赞数 |
| `TestConvert_PrecisionIsExact` | 7 种精度场景，结果精确到 2 位小数 |
| `TestExchangeRateRepo_DecimalPrecision` | `DECIMAL(20,8)` 存入读出完全相等 |
| `TestFollowRepo_DirectionIsAsymmetric` | 关注有方向，A→B ≠ B→A |
| `TestLogin_SameErrorForBothCases` | 防用户名枚举 |

### 10.5 测试数据原则

- **必须能让「正确实现」与「错误实现」产生不同结果**（如排序测试刻意构造相反顺序）
- **mock 必须忠实模拟真实实现**（查询作用域、关联加载、错误翻译）
- **断言副作用**（越权时不写库、Redis 故障仍可用），而非只断言返回值
- **测试前后各清一次表**（`TRUNCATE` 重置自增 ID），避免异常中断的脏数据

## 11. 前端托管

### 11.1 为什么用 Go 的 html/template + embed

项目附带一个前端页面，选择用 Go 标准库托管而非独立的前端工程：

| 方案 | 优点 | 缺点 |
|------|------|------|
| **html/template + embed**（采用） | 单二进制部署、天然同源无 CORS、模板可注入服务端配置 | 无组件化、无 HMR |
| React/Vue 独立工程 | 组件化、生态丰富 | 需要独立构建与部署、需处理 CORS |
| 纯静态 HTML 文件 | 最简单 | 无法打包进二进制、需手动分发 |

**本项目的定位是「后端工程化实践」**，前端只是演示载体。用标准库能体现「一个二进制就是完整应用」的部署优势，也不需要引入 Node 工具链。

### 11.2 目录结构

```
web/
├── embed.go              # go:embed 打包 + 模板解析
├── templates/
│   └── index.html        # 页面骨架（Go 模板）
└── static/
    ├── app.css           # 样式
    └── app.js            # 前端逻辑（调 API、hash 路由）
```

**为什么 `embed.go` 必须放在 `web/` 目录**：`go:embed` 只能嵌入当前包目录及其子目录，不能用 `../` 跳出。

### 11.3 服务方式

| 路径 | 处理方式 |
|------|---------|
| `GET /` | `PageController.Index` 用 `html/template` 渲染 `index.html` |
| `GET /static/*` | `gin.StaticFS` + `web.StaticFS`（`fs.Sub` 剥离前缀） |
| `GET /api/*` | 原有 API 路由 |
| `GET /swagger/*` | Swagger UI |

**同源部署的直接收益**：前端 `fetch('/api/articles')` 用相对路径即可，不存在跨域问题，也不需要配置 CORS 中间件。

### 11.4 前端架构

单页应用，用 **hash 路由**（`#/`、`#/article/1`、`#/write`）：

- hash 变化不会触发服务端请求，所有页面都落到同一个 HTML 外壳
- 不需要服务端配置 history fallback

**数据流**：

```
页面加载 → app.js 解析 location.hash → 渲染对应视图
         → fetch('/api/...') 拉数据 → 填充 DOM
```

**优雅降级**：如果 API 不可达，自动切换到内置的演示数据（`MOCK` 对象），页面不会白屏。这使前端可以脱离后端单独演示。

### 11.5 已知限制

| 限制 | 说明 |
|------|------|
| 无构建步骤 | 没有压缩、没有 Tree-shaking，`app.js` 约 57KB |
| 无组件化 | 视图用模板字符串拼接，复杂页面维护成本高 |
| 标签栏依赖当前页 | 后端未提供 `/tags` 接口，标签栏只能从当前页文章提取（已做缓存避免翻页时跳动） |

## 12. 楼中楼评论与通知系统（阶段 5）

### 12.1 评论楼层结构

```
1F  id=1  parent_id=NULL  reply_to_id=NULL   ← 楼主
    id=2  parent_id=1     reply_to_id=1      ← bob 回复楼主
    id=3  parent_id=1     reply_to_id=2      ← alice 回复 bob（同一楼内）
    id=4  parent_id=1     reply_to_id=3      ← 继续在同一楼内互评
```

**两个字段的分工**

| 字段 | 含义 | 谁决定 |
|------|------|--------|
| `parent_id` | 属于哪一楼 | **服务端推导** |
| `reply_to_id` | 回复楼里哪一条 | 客户端指定 |

**服务端的楼层推导逻辑**

```go
floorID := target.ID
if target.ParentID != nil {
    floorID = *target.ParentID   // 回复的是回复 → 取它所属的楼层
}
comment.ParentID = &floorID
```

**关键性质**：无论回复楼里第几层，`parent_id` 永远指向同一个顶级评论。**「楼里不能再起楼」是结构上的保证，不靠校验拦截。**

**API 用法**

```json
// 新开一楼
{"content": "这是第一楼"}

// 回复楼内任意一条（楼主或楼里的回复）
{"content": "我同意", "reply_to_id": 2}
```

客户端**只需传 `reply_to_id`**，服务端自动推导 `parent_id`。

**列表查询仍是 3 次 SQL**

```
1. COUNT 顶级评论总数（不含已删除）
2. 查一页顶级评论（Unscoped，含占位）
3. WHERE parent_id IN (?) 批量查这一页所有回复
   + Preload("Author") + Preload("ReplyTo.Author")
```

### 12.2 通知系统

**数据模型**

| 字段 | 类型 | 说明 |
|------|------|------|
| id | bigint unsigned | PK |
| recipient_id | bigint unsigned | 收件人（索引 priority:1） |
| is_read | bool | 是否已读（索引 priority:2） |
| created_at | datetime(3) | 创建时间（索引 priority:2，配合 recipient_id） |
| actor_id | bigint unsigned | 触发者 |
| type | varchar(16) | comment / reply / like / follow |
| article_id | bigint unsigned | 关联文章（可空） |
| comment_id | bigint unsigned | 关联评论（可空） |

**两个联合索引覆盖两个高频查询**

| 索引 | 服务的查询 |
|------|-----------|
| `(recipient_id, is_read)` | 未读数 COUNT |
| `(recipient_id, created_at)` | 通知列表 + 排序 |

**触发时机**

| 动作 | 通知类型 | 收件人 |
|------|---------|--------|
| 评论文章 | `comment` | 文章作者 |
| 回复评论 | `reply` | 被回复者 |
| 点赞文章 | `like` | 文章作者（待接入） |
| 关注 | `follow` | 被关注者（待接入） |

**推送方式：轮询**

```
前端 setInterval(30s) → GET /notifications/unread-count → 更新红点
```

选择轮询而非 SSE/WebSocket 的理由：无状态、多实例天然正确、前端代码三行。通知不是强实时需求，30 秒延迟可接受。

**失败处理原则**

```go
// 核心路径：失败要报错
if err := commentRepo.Create(comment); err != nil { return nil, err }

// 附加路径：异步 + 失败只记日志
go func() {
    if err := notifyRepo.Create(n); err != nil {
        log.Printf("[warn] create notification failed: %v", err)
    }
}()
```

通知是附加价值，**不能因为通知写失败让「评论成功」变成失败**。

### 12.3 个人中心

**六个页签的数据来源**

| 页签 | 接口 | 排序 |
|------|------|------|
| 我的文章 | `GET /users/me/articles` | 发布时间倒序 |
| 我的点赞 | `GET /users/me/likes` | **点赞时间**倒序 |
| 我的评论 | `GET /users/me/comments` | 最近评论时间倒序（按文章去重） |
| 我的收藏 | `GET /users/me/favorites` | 收藏时间倒序 |
| 我的关注 | `GET /users/me/following` | 关注时间倒序 |
| 我的粉丝 | `GET /users/me/followers` | 关注时间倒序 |

**改名的影响**

改名后，历史文章与评论**自动显示新名字**——因为作者名是查询时 `Preload("Author")` 关联出来的，不是冗余存储在文章/评论表里。**无需任何数据迁移。**

这是「不冗余存 author_name」这个早期决策的回报。

**更新资料的字段限制**

```go
db.Model(&User{}).Where("id = ?", id).Select("username", "bio").Updates(...)
```

用 `Select` 显式限定，而不是 `Save` 整个对象——`Save` 会写回所有字段包括 `password`，若调用方传的对象不含密码，密码会被覆盖成空值导致用户无法登录。

## 13. 可观测性（监控）

详细操作见 [monitoring.md](monitoring.md)。架构要点：

| 层 | 实现 | 数据来源 |
|----|------|---------|
| 存活 | `/healthz` 分级检查 | 数据库 Ping → 503；Redis Ping → 仅标记 degraded |
| 日志 | 标准库 log + 自定义轮转 | `logs/app.log`，10MB×5，含访问日志与错误日志 |
| 指标 | Prometheus client | `/metrics` 暴露 Counter / Histogram / Gauge 三类 |
| 告警 | Prometheus rule_files | 10 条规则，分可用性/错误率/延迟/资源四类 |

**指标设计要点**：

| 指标 | 类型 | 标签 | 用途 |
|------|------|------|------|
| `http_requests_total` | Counter | method, path, status | QPS、错误率 |
| `http_request_duration_seconds` | Histogram | method, path | P50/P95/P99 |
| `http_requests_in_flight` | Gauge | — | 请求堆积判断 |

**标签基数控制**：`path` 用 `ctx.FullPath()`（`/articles/:id`）而非 `URL.Path`（`/articles/123`）——后者会让每个文章 ID 产生独立时间序列，几千篇文章就把 Prometheus 内存打爆。这是 Prometheus 使用中最常见的错误。

**采集排除**：`/metrics` 与 `/healthz` 不计入业务指标，避免监控抓取和健康探测污染 QPS。

**内存约束**：2G 服务器上监控栈约 220MB（Prometheus 200M + node_exporter 20M），保留 7 天数据。不装 Grafana 是因为它额外 250MB+，会挤占本已紧张的余量——用 Prometheus 自带 UI 或 Grafana Cloud 免费版替代。
