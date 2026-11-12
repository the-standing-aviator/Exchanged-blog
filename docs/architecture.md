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

### 4.2 表结构（阶段 1 范围）

**users**

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | bigint unsigned | PK, auto | 主键 |
| created_at / updated_at / deleted_at | datetime | 索引 | GORM 内嵌字段 |
| username | varchar(191) | unique, not null | 登录名 |
| password | varchar(191) | not null | bcrypt 哈希（绝不存明文） |

**articles**

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | bigint unsigned | PK, auto | 主键 |
| title | varchar(191) | not null | 标题 |
| content | text | not null | 正文（用 text 而非 varchar(191)） |
| preview | varchar(191) | | 摘要 |
| likes | int | default 0 | 点赞数（阶段 2 接入 Redis 计数） |
| user_id | bigint unsigned | index | 作者（阶段 1 接入） |

**tags**

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | bigint unsigned | PK, auto | 主键 |
| name | varchar(191) | unique, not null | 标签名 |

**article_tags**（GORM 自动生成的中间表）

| 字段 | 类型 | 说明 |
|------|------|------|
| article_id | bigint unsigned | 文章 ID（联合主键） |
| tag_id | bigint unsigned | 标签 ID（联合主键） |

**exchange_rates**

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | bigint unsigned | PK, auto | 主键 |
| from_currency / to_currency | varchar | not null | 币种 |
| rate | double | not null | 汇率 |
| date | datetime | | 记录时间 |

### 4.3 索引策略

- `users.username` 唯一索引：登录查询高频，且需保证唯一。
- `articles.user_id` 普通索引：查「某作者的文章」。
- `articles.created_at` 索引：列表默认按时间倒序，分页排序依赖它。
- `article_tags(article_id, tag_id)` 联合主键：中间表天然去重。
- 关键词搜索 `title/content LIKE '%kw%'` **无法用索引**，数据量大时考虑全文索引或 ES（记录为已知限制）。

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
| POST | /api/articles/:id/like | 是 | 点赞/取消点赞 | 2 |
| GET | /api/articles/:id/comments | 否 | 评论列表 | 2 |
| POST | /api/articles/:id/comments | 是 | 发表评论 | 2 |
| DELETE | /api/comments/:id | 是 | 删除评论（仅作者） | 2 |
| POST | /api/users/:id/follow | 是 | 关注/取关 | 2 |
| GET | /api/users/:id/following | 否 | 关注列表 | 2 |
| GET | /api/users/:id/followers | 否 | 粉丝列表 | 2 |
| POST | /api/articles/:id/favorite | 是 | 收藏/取消收藏 | 2 |
| GET | /api/users/me/favorites | 是 | 我的收藏 | 2 |
| GET | /api/exchange-rates | 否 | 汇率列表 | 3 |
| GET | /api/exchange-rates/convert | 否 | 货币换算 | 3 |

### 5.3 列表查询参数（阶段 1）

`GET /api/articles?page=1&page_size=10&keyword=go&tag=gin`

| 参数 | 默认 | 约束 | 说明 |
|------|------|------|------|
| page | 1 | ≥1 | 页码 |
| page_size | 10 | 1~100 | 每页条数（上限防刷） |
| keyword | 空 | | 标题/内容模糊搜索 |
| tag | 空 | | 按标签名筛选 |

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
