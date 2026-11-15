# 面试知识笔记 / Interview Notes

> 本项目开发过程中沉淀的知识点。每条尽量包含：**概念 → 本项目怎么用 → 面试怎么答**。
> 面试前按主题复习，不要死记，理解后用自己的话讲出来。

---

## 1. 分层架构

**概念**：`router → controller → service → repository → model`，依赖单向向下。

**本项目怎么用**
- controller 只做参数绑定与响应组装；
- service 承载业务规则（查重、哈希、归属校验）；
- repository 定义接口 + GORM 实现，通过 `NewXxxRepository(db)` 注入依赖；
- dto 承载 API 形状，model 只带 gorm 标签。

**面试怎么答**
> 「我按 controller/service/repository 分层。好处是职责单一：业务逻辑能脱离 HTTP 和数据库做单元测试，换存储只改 repository，业务规则集中不会在多处复制。repository 定义成接口，service 依赖接口，测试时可以用 mock 替换。」

---

## 2. DTO 与 Model 分离

**概念**：数据库模型 ≠ API 数据结构。

**为什么**
- 避免把数据库字段（如 `deleted_at`、`password`）泄露给 API；
- 请求/响应字段可以独立演进，加字段不影响表结构；
- 校验规则（`binding`）属于 API 边界，不属于数据库。

**面试怎么答**
> 「我把 API 的请求响应定义成 DTO，model 只负责数据库映射。这样不会把密码哈希这类字段返回给前端，也避免了数据库结构变化直接冲击 API 契约。」

---

## 3. JWT 认证

**概念**：无状态令牌，服务端不存 session，token 自身携带用户标识与过期时间，用密钥签名防篡改。

**本项目怎么用**
- HS256 签名，payload 含 `username` 与 `exp`（72 小时）；
- 密钥从环境变量读取；
- 中间件解析后把 username 放进 gin.Context。

**面试怎么答**
> 「用 JWT 是因为前后端分离、需要水平扩展，无状态最合适。它的代价是签发后无法主动吊销，如果需要登出/封禁，我会用 Redis 存黑名单或改用短期 token + refresh token。」

---

## 4. 密码存储：bcrypt

**概念**：bcrypt 是**加盐 + 慢哈希**，每次哈希结果不同，专门抵抗彩虹表和暴力破解。

**为什么不用 MD5/SHA256**
它们太快，攻击者可以每秒尝试几十亿次；bcrypt 的 cost 参数（本项目 12）可以故意拖慢计算。

**面试怎么答**
> 「密码用 bcrypt 存哈希，cost=12。它自带随机盐，同一个密码每次哈希结果都不同；而且计算慢，能显著提高离线爆破成本。」

---

## 5. 分页：页码 vs 游标

| 维度 | 页码分页 | 游标分页 |
|------|---------|---------|
| 跳页 | 支持 | 不支持 |
| 总数 | 有 | 无 |
| 深翻页性能 | OFFSET 越深越慢 | 稳定 |
| 数据漂移 | 有（翻页期间新增/删除导致重复或遗漏） | 无 |
| 典型场景 | 后台列表、搜索结果 | 无限滚动 feed、时间线 |

**本项目怎么用**：文章列表用页码分页（`page`/`page_size`，`page_size` 上限 100）；游标分页留给未来的关注流。

**面试怎么答**
> 「博客列表我用页码分页，因为需要跳页和总数。但页码分页有两个问题：OFFSET 越大越慢，以及翻页期间数据变动会造成重复或遗漏。如果是无限滚动的关注流，我会改用游标分页。」

---

## 6. 多对多与 GORM 中间表

**概念**：关系型数据库无法直接表达多对多，需要中间表。

**本项目怎么用**：`Article` 与 `Tag` 用 `gorm:"many2many:article_tags"`，GORM 自动建 `article_tags(article_id, tag_id)` 联合主键表。

**面试怎么答**
> 「文章和标签是多对多，用中间表 article_tags 存关联，GORM 的 many2many 标签自动维护。查询文章时用 Preload 预加载标签，避免 N+1 查询。」

---

## 7. SQL 注入与参数化查询

**概念**：把用户输入直接拼进 SQL 会被注入。

**本项目怎么用**：所有查询都用占位符 `Where("username = ?", username)`，由驱动负责转义。

**面试怎么答**
> 「所有 SQL 都走参数化查询，用占位符而不是字符串拼接，从根上避免注入。」

---

## 8. 统一响应与错误码

**概念**：全站统一 `{code, message, data}`。

**本项目怎么用**：`dto.OK()` / `dto.Fail()`；code 前三位对应 HTTP 状态码（40000/40100/40400/40900/50000）。

**面试怎么答**
> 「统一响应结构让前端处理逻辑一致：先判断 code 再取 data。错误码前三位映射 HTTP 状态码，排查问题时一眼能定位类别。」

---

## 9. 配置管理与密钥安全

**概念**：敏感信息只走环境变量，仓库只放模板。

**本项目怎么用**：`config.yml` 存非敏感项；`DB_PASSWORD`/`JWT_SECRET`/`REDIS_PASSWORD` 走 `.env`；启动时校验 `JWT_SECRET` 非空。

**面试怎么答**
> 「敏感配置通过环境变量注入，本地用 .env（已 gitignore），仓库只提交 .env.example。如果密钥曾进过 git 历史，必须视为泄露并轮换，而不是只删掉文件。」

---

## 10. Redis 的定位（阶段 2 会用到）

**概念**：Redis 是内存缓存/计数器，不是主存储。

**原则**：只有「丢了能重建」的数据才放 Redis；权威数据落 MySQL。

**典型用法**：点赞计数用 `INCR/DECR`（原子操作，天然并发安全）；热点文章缓存；JWT 黑名单。

**面试怎么答**
> 「Redis 我用来做点赞计数和热点缓存，主数据仍在 MySQL。点赞这种高频写用 Redis 原子增减，避免每点一次赞就 update 一次数据库。」

---

## 11. 数据库事务（Transaction）

**概念**：事务是一组「要么全成功、要么全回滚」的操作，保证 ACID 里的原子性（Atomicity）。

**本项目怎么用**
文章和标签是多对多，创建文章时要同时写 `articles` 表和 `article_tags` 中间表。如果文章写成功、中间表失败，就会留下一条没有标签的「半成品」文章。所以用 GORM 的 `db.Transaction`：

```go
return r.db.Transaction(func(tx *gorm.DB) error {
    if err := tx.Omit("Tags", "Author").Create(article).Error; err != nil {
        return err   // 返回 error → 自动 ROLLBACK
    }
    return tx.Model(article).Association("Tags").Replace(tags)
})
```

**三条必须记住的规则**

1. **事务内只能用 `tx`，不能用 `db`**。用 `db` 会从连接池另取一个连接，不在事务里，回滚不到它。这是最常见的错误。
2. **返回 error 自动回滚，返回 nil 自动提交**。不需要手动 `Rollback()`/`Commit()`，GORM 会处理（内部用 defer + recover 保证 panic 时也回滚）。
3. **事务要尽量短**。事务期间持有行锁/间隙锁，里面不要做 HTTP 请求、发消息、大循环这类慢操作，否则会拖长锁等待时间，高并发下直接拖垮数据库。

**面试怎么答**
> 「我在文章与标签的写入上用了事务，因为它们是两次写操作，必须保证原子性。GORM 的 `Transaction` 方法通过回调的返回值决定提交还是回滚，事务内所有操作必须用 `tx` 而不是 `db`，否则会脱离事务。另外我会让事务尽量短——里面不做网络调用，避免长时间持锁。」

**可能的追问：事务隔离级别？**
MySQL InnoDB 默认 REPEATABLE READ。本项目没有显式设置。如果出现「同一事务内两次读到不同结果」才需要考虑，普通 CRUD 用默认值即可。

---

## 12. 越权访问（IDOR）与归属校验

**概念**：IDOR（Insecure Direct Object Reference，不安全的直接对象引用）指**接口只校验了「是否登录」，没校验「是否有权操作这个对象」**。攻击者改一下 URL 里的 ID 就能操作别人的数据。

**本项目怎么用**
`PUT /api/articles/:id` 和 `DELETE /api/articles/:id` 都必须校验当前登录用户是否为文章作者：

```go
func (s *articleService) assertOwner(username string, authorID uint) error {
    user, err := s.userRepo.FindByUsername(username)
    if err != nil {
        return err
    }
    if user.ID != authorID {
        return ErrForbidden   // → 403
    }
    return nil
}
```

**另一个关键点：身份不能从请求体取**

```go
username := ctx.GetString("username")   // ✅ 来自已验证的 token
// 而不是 req.AuthorID                    // ❌ 客户端可以随便填
```

如果让客户端传 `user_id`，攻击者就能以任意用户的名义发文——这是比 IDOR 更严重的身份伪造。

**面试怎么答**
> 「所有涉及资源修改的接口我都做了归属校验：先从 token 拿到身份，再查资源的所有者，两者不匹配返回 403。身份绝不从请求体读取，因为那是客户端可控的。这类漏洞叫 IDOR，属于 OWASP Top 10 的访问控制失效。另外我注意到 403 和 404 的差异会泄露资源是否存在，这是体验与安全的权衡，敏感场景下我会统一返回 404。」

---

## 13. GORM 的隐藏行为与陷阱

ORM 的便利性背后有几个容易踩的坑，都是本项目实际遇到的。

**陷阱 1：未指定类型的 string → `longtext`**

```go
// ❌ 迁移直接失败：Error 1170 (BLOB/TEXT column used in key specification)
Name string `gorm:"uniqueIndex;not null"`

// ✅ 显式声明
Name string `gorm:"type:varchar(32);uniqueIndex;not null"`
```

GORM 为了兼容任意长度，把未指定类型的 string 映射成 `longtext`，而 MySQL 不允许对 `longtext` 整列建索引。

**陷阱 2：`Create`/`Save` 会级联保存关联对象**

```go
// article.Author 被 Preload 填充过，Save 可能对 users 表发 UPDATE
tx.Save(article)

// ✅ 创建时 Omit，更新时 Select
tx.Omit("Tags", "Author").Create(article)
tx.Model(article).Select("title", "content", "preview").Updates(article)
```

**陷阱 3：`Save` 是全字段更新**

`Save` 会更新所有字段，包括 `likes`、`user_id`、`created_at`。如果某天忘了保留这些值，数据就被清空。用 `Select` 显式列出可编辑字段，让更新范围在代码里可见。

**陷阱 4：`Preload` 与 N+1**

```go
// ❌ N+1：每篇文章查一次标签，10 篇 = 11 次 SQL
for _, a := range articles { db.Where("article_id = ?", a.ID).Find(&a.Tags) }

// ✅ Preload：整页只多一次 SQL（WHERE article_id IN (1,2,...,10)）
db.Preload("Tags").Find(&articles)
```

**面试怎么答**
> 「用 ORM 要注意它的默认行为。我遇到过 GORM 把未指定类型的 string 建成 `longtext`，导致唯一索引建不了；也遇到过 `Save` 级联保存关联对象、误改其他表。所以我的原则是：需要索引/排序的字段显式声明类型和长度；更新时用 `Select` 显式声明字段而不是 `Save`；关联查询用 `Preload` 避免 N+1。」

---

## 14. 分页参数的安全设计

**概念**：分页参数是**用户完全可控**的输入，必须假设它会被恶意使用。

**风险**
`GET /api/articles?page_size=1000000` 是一行 URL 就能发起的**资源耗尽攻击**：数据库要扫全表、应用要分配巨大内存、响应体可能几百 MB。

**本项目的做法：归一化而非报错**

```go
if query.Page < 1 { query.Page = 1 }                    // 没传/非法 → 默认
if query.PageSize < 1 { query.PageSize = 10 }
if query.PageSize > 100 { query.PageSize = 100 }        // 超限 → 截断
```

**为什么截断优于返回 400**
- 返回 400 会打断正常用户（前端某处把 page_size 乘大了就整页白屏）
- 截断既保护服务端又不影响体验
- 安全策略应该「默认安全」，而不是「要求调用方配合」

**校验与归一化必须分工**
| 层 | 职责 |
|----|------|
| dto binding | 只拦格式非法（负数、非数字）→ 400 |
| service | 业务归一化（默认值、截断） |

两处都写会产生语义冲突——binding 的 `max=100` 会让 service 的截断代码变成**死代码**。

**`omitempty` 的陷阱**
`binding:"omitempty,min=1"` 中，`omitempty` 的语义是「**零值就跳过所有校验**」。而 `0` 是 `int` 的零值，所以 `page_size=0` 被当成「没传」直接放行。需要区分「没传」和「传了零值」时，用指针 `*int`（`nil` 表示没传）。

**面试怎么答**
> 「分页参数我会做上限截断而不是直接报错，因为 page_size 传超大会造成数据库全表扫描和内存暴涨，是很容易被利用的资源耗尽点。截断比报错更友好也更安全。另外我把格式校验放在 DTO 层、归一化放在 service 层，避免同一个规则写两处导致其中一处成为死代码。」

---

## 15. 待补充（随开发进度更新）

- 单元测试与 mock（阶段 4）
- Docker 多阶段构建（阶段 4）
- Redis 点赞计数的并发一致性（阶段 2）
- 索引与慢查询优化（阶段 3）
- 乐观锁 / 分布式锁的适用场景（阶段 2 点赞时）
