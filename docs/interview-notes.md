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

## 15. Redis 缓存设计（Cache-Aside）

**概念**：Cache-Aside（旁路缓存）是最常用的缓存模式——应用代码同时管数据库和缓存，缓存不参与写路径的决策。

**本项目的三个数据源分层**

| 数据 | 存放 | 角色 | 丢了怎么办 |
|------|------|------|-----------|
| 谁赞了哪篇 | MySQL `likes` 表 | **权威** | 不可重建 |
| 点赞总数 | MySQL `articles.likes` 列 | **冗余计数** | 可从 `likes` 表 COUNT 重建 |
| 点赞总数 | Redis | **读缓存** | 从 `articles.likes` 重建 |

判断标准只有一条：**这份数据丢了能不能重建？** 能重建的才放缓存。

**读写路径**

```
写：更新 MySQL（事务）→ 成功后 DEL 缓存键
读：GET Redis → 命中返回
             → miss → 读 MySQL → 回填 Redis（带 TTL）
             → Redis 故障 → 降级读 MySQL
```

**面试怎么答**
> 「我用的是 Cache-Aside 模式：先写数据库，成功后删除缓存；读的时候先查缓存，未命中再回源并回填。权威数据一定在 MySQL，Redis 只做加速层。判断哪些数据能进缓存的标准是「丢了能否重建」——点赞记录不可重建必须落库，点赞计数可以 COUNT 重算所以能放缓存。」

---

## 16. 缓存一致性的三个经典问题

这三个问题面试几乎必问，必须能脱口而出区别。

| 问题 | 一句话定义 | 本项目方案 | 成本 |
|------|-----------|-----------|------|
| **穿透** | 请求**不存在**的数据，缓存永远 miss | 缓存 `-1` 标记，TTL 60s | 极低 |
| **击穿** | 某个**热点 key 过期**瞬间大量请求 miss | **不处理**（过度设计） | — |
| **雪崩** | **大量 key 同时过期**，全部打库 | TTL 加 0~60s 随机抖动 | 极低 |

**记忆口诀**：穿透是**数据不存在**，击穿是**单个 key 过期**，雪崩是**大量 key 同时过期**。

**穿透防护**

```go
if errors.Is(dbErr, repositories.ErrNotFound) {
    s.rdb.Set(key, -1, 60*time.Second)   // 把「不存在」也缓存起来
    return 0, ErrArticleNotFound
}
```

**雪崩防护**

```go
func likeCountTTL() time.Duration {
    return 5*time.Minute + time.Duration(rand.Int63n(int64(60*time.Second)))
}
```

**为什么不处理击穿**
点赞计数不是强一致要求，热点 key 过期瞬间多打几次库完全可以承受。`singleflight` 或分布式锁会增加复杂度、引入新的故障点（锁超时、死锁），收益与成本不成正比。

**面试怎么答**
> 「穿透、击穿、雪崩是三个不同的问题。穿透是查不存在的数据，解法是缓存空值或布隆过滤器；击穿是热点 key 过期，解法是互斥锁或逻辑过期；雪崩是大量 key 同时失效，解法是 TTL 加随机值。我项目里处理了穿透和雪崩，因为成本极低；击穿我主动没做，因为点赞计数不是强一致要求，加锁属于过度设计。」

**主动说「不做什么」比堆技术更能体现判断力**——这是面试加分项。

---

## 17. 缓存更新：为什么是「删除」而不是「更新」

**问题**：写完数据库后，缓存应该 `SET` 新值还是 `DEL` 掉？

**「更新缓存」的致命问题**

```
时刻 1: 请求 A 落库成功（101），准备 SET count=101
时刻 2: 请求 B 落库成功（102），准备 SET count=102
时刻 3: B 的 SET 先执行 → Redis = 102
时刻 4: A 的 SET 后执行 → Redis = 101   ← 缓存停在旧值
```

此后 Redis 一直返回 101，数据库是 102，**没有任何机制会修正**（直到 TTL 过期）。

**「删除缓存」没有顺序问题**

无论谁先删，下次读都会从数据库（已由事务保证正确）重建。代价是下一次读会 miss 一次。

**「先删缓存再写库」也不行**

```
时刻 1: 请求 A 删除缓存
时刻 2: 请求 B 读缓存 miss → 读库（旧值）→ 准备回填
时刻 3: 请求 A 写库（新值）
时刻 4: 请求 B 回填缓存（旧值）   ← 脏数据
```

窗口比「先写库再删缓存」更大。

**标准答案**：**先更新数据库，再删除缓存**。这是业界主流（Facebook 的论文也推荐这个顺序）。

**配套细节**
- 缓存删除失败只记日志，不返回错误——业务已成功落库，不能因缓存故障让用户看到失败
- TTL 兜底——即使删除失败，缓存也会自然过期，不会永久脏下去

**面试怎么答**
> 「我用的是先写库再删缓存，不是更新缓存。因为并发下两个请求的 SET 顺序不确定，会让缓存永久停在旧值；删除则没有顺序问题，下次读自然重建。代价是多一次 miss，但正确性优先。另外缓存删除失败我只记日志不报错，因为此时业务已经成功了，缓存是加速层不是必需层。」

---

## 18. 幂等性设计

**概念**：同一个请求执行一次和执行 N 次，对系统状态的影响相同。

**判断方法**：「这个请求重复执行 10 次，结果和第 1 次一样吗？」

**本项目的例子：点赞接口从 toggle 改为 RESTful 三件套**

```
❌ toggle：POST /like
   用户双击 → 点赞 → 取消 → 最终没点上（取决于请求次数奇偶性）

✅ 三件套：
   POST   /articles/:id/like   确保「已点赞」
   DELETE /articles/:id/like   确保「未点赞」
   重复调用结果一致
```

**幂等的实现方式**
重复点赞时数据库唯一索引返回 `ErrDuplicateKey`，service 把它当作**成功**处理：

```go
case errors.Is(err, repositories.ErrDuplicateKey):
    // 幂等成功，不重复计数
    // 不让缓存失效——数据没变，没必要付一次 Redis 操作的代价
```

**关键区分**：幂等 ≠ 静默吞掉错误。重复点赞返回成功是**业务决策**（用户本来就想点赞），不是无脑忽略异常。

**为什么幂等这么重要**
- 网络超时后客户端自动重试
- 用户手抖双击
- 前端防抖逻辑失效
- 移动端弱网下请求重复发送
- 消息队列至少一次投递

**面试怎么答**
> 「涉及状态变更的接口我优先设计成幂等。比如点赞，我用 POST/DELETE/GET 三件套而不是一个 toggle 接口，因为 toggle 在用户双击或网络重试时最终状态取决于请求次数的奇偶性，不可预测。幂等靠数据库唯一索引兜底，重复请求返回 ErrDuplicateKey，我把它当成功处理而不是报错。」

---

## 19. 并发下的「丢更新」与原子自增

**概念**：多个请求同时修改同一字段时，「读-改-写」会丢失更新。

```
时刻 1: 请求 A 读到 likes = 100
时刻 2: 请求 B 读到 likes = 100
时刻 3: A 写入 101
时刻 4: B 写入 101        ← 应该是 102，A 的更新被覆盖了
```

**本项目的解法：把计算交给数据库**

```go
// ❌ 应用层读-改-写
article.Likes = article.Likes + 1
db.Save(&article)

// ✅ 数据库原子执行
db.Model(&Article{}).Where("id = ?", id).
    UpdateColumn("likes", gorm.Expr("likes + 1"))
```

`likes + 1` 由 MySQL 在执行时计算，整个 UPDATE 是原子的。

**三种并发控制手段对比**

| 方案 | 原理 | 适用场景 | 代价 |
|------|------|---------|------|
| **数据库原子操作** | `SET x = x + 1` | 简单自增/自减 | 无 |
| **乐观锁** | 版本号 `WHERE version = ?` | 冲突少、需要读-改-写 | 冲突时重试 |
| **悲观锁** | `SELECT ... FOR UPDATE` | 冲突多、临界区长 | 阻塞、死锁风险 |

**本项目的选择**
- 点赞计数 → **数据库原子操作**（最简单，无冲突成本）
- 重复点赞判定 → **唯一索引**（比锁更可靠，跨进程有效）

**面试怎么答**
> 「计数类字段我不会读出来再写回去，因为并发下会丢更新。我用 `UPDATE ... SET likes = likes + 1` 让数据库原子执行。如果是需要读出来做复杂计算再写回的场景，才需要乐观锁（版本号）或悲观锁（FOR UPDATE）。点赞的重复判定我用唯一索引而不是锁——唯一索引是数据库层面的原子约束，跨进程有效，而进程内锁在多实例部署时完全失效。」

---

## 20. 评论系统的结构设计

**概念**：评论支持回复，有三种常见结构，选择取决于产品需求。

| 方案 | 表设计 | 查询方式 | 展示 |
|------|--------|---------|------|
| **两级（楼中楼）** | `parent_id` 只能指向顶级评论 | 2 次查询 | 缩进 1 层 |
| 无限嵌套（树形） | `parent_id` 可指向任意评论 | 递归 CTE / 闭包表 | 缩进爆炸 |
| 平铺 | 无 `parent_id` | 1 次查询 | 无对话关系 |

**本项目选两级**：微博、知乎、B 站都是两级。不是技术做不到无限嵌套，而是移动端屏幕宽度不足以展示深层缩进，产品上也不需要。

**查询固定 3 次 SQL**

```sql
-- 1. 总数（不含已删除）
SELECT COUNT(*) FROM comments WHERE article_id=? AND parent_id IS NULL;

-- 2. 一页顶级评论（含已删除占位）
SELECT * FROM comments WHERE article_id=? AND parent_id IS NULL
ORDER BY created_at DESC LIMIT 10 OFFSET 0;

-- 3. 批量查回复（一次查完这页所有顶级评论的回复）
SELECT * FROM comments WHERE parent_id IN (1,2,...,10) ORDER BY created_at ASC;
```

**关键**：用 `IN ?` 批量查，不要循环查（N+1）。用 map 分组，不要双重循环（O(n²)）。

**面试怎么答**
> 「评论我做的是两级楼中楼，`parent_id` 只能指向顶级评论。查询是固定的 3 次 SQL：计数、查一页顶级评论、用 `parent_id IN` 批量查回复。没有用递归，因为两级足够，无限嵌套需要递归 CTE 或闭包表，查询复杂度和移动端展示都不划算。如果用 `IN` 批量查配合内存 map 分组，无论多少评论都是 3 次查询。」

**追问：为什么不支持三级？**
> 「产品上不需要。而且拒绝三级时我选择返回 400 而不是静默挂到祖父评论上——静默修改用户意图会让用户以为回复了 A，实际挂到了别处。」

---

## 21. 软删除的设计考量

**概念**：软删除是标记 `deleted_at` 而非真删行。但它不是「加个字段」就完事，每个查询都要重新审视作用域。

**本项目遇到的问题：列表与计数的作用域必须不同**

```go
// 计数：默认作用域，已删除不计入
db.Model(&Comment{}).Where(...).Count(&total)

// 列表：Unscoped，已删除的作为占位返回
db.Unscoped().Where(...).Find(&comments)
```

实测：删除顶级评论后 `total: 0` 但列表仍有 1 条（`deleted: true`、`content: ""`），回复依然挂在它下面。**这是设计意图，不是 bug**。

**为什么软删除**
硬删除会让别人的回复指向不存在的评论，前端渲染出现空洞。保留占位显示「该评论已删除」，对话结构完整。

**软删除的代价**
- 每个查询都要考虑「要不要看已删除的」
- 唯一索引会失效（见点赞模块：`Like` 不用 `gorm.Model` 就是这个原因）
- 数据量只增不减，需要定期归档

**面试怎么答**
> 「评论我用软删除，因为硬删除会让别人的回复变成孤儿。但软删除不是加个字段就完事——列表查询要用 `Unscoped` 返回已删除的占位，计数却要用默认作用域不把已删除算进去。这两个作用域不同是故意的，我在代码里写了注释防止后人误改。另外点赞表我反而没用软删除，因为软删除会让 `(user_id, article_id)` 唯一索引失效——取消点赞后就无法再次点赞了。」

**这个回答同时展示了：知道软删除的价值，也知道它的坑。**

---

## 22. 索引的最左前缀原则

**概念**：联合索引 `(a, b)` 的 B+ 树按 `a` 排序，`a` 相同时按 `b` 排序。

| 查询条件 | 能否用 `(a,b)` 索引 |
|---------|-------------------|
| `WHERE a = ?` | ✅ 匹配最左列 |
| `WHERE a = ? AND b = ?` | ✅ 匹配两列 |
| `WHERE b = ?` | ❌ **跳过最左列，B+ 树无序** |

**本项目的实例**

```go
ArticleID uint  `gorm:"index:idx_article_parent,priority:1"`
ParentID  *uint `gorm:"index:idx_article_parent,priority:2;index"`  // 两个索引
```

| 查询 | 用的索引 |
|------|---------|
| `WHERE article_id=? AND parent_id IS NULL` | 联合索引 |
| `WHERE parent_id IN (?)` | **单独的 ParentID 索引**（联合索引用不上） |

最初只建了联合索引，查回复时会全表扫描。

**面试怎么答**
> 「建联合索引前我会先列出所有查询，确认每个都能匹配最左前缀。比如评论表，查顶级评论是 `WHERE article_id=? AND parent_id IS NULL`，能用 `(article_id, parent_id)` 联合索引；但查回复是 `WHERE parent_id IN (?)`，跳过了左列，用不上，所以 `parent_id` 我另外单独建了索引。面试问『索引为什么没生效』，第一反应应该是检查最左前缀。」

**追问：联合索引的列顺序怎么定？**
> 「两个原则：所有查询都会用到的列放最左；区分度高的列放前面。这里 `article_id` 是所有查询的入口，所以放最左。」

---

## 23. Go 的零值陷阱与指针的用途

**问题**：Go 无法区分「字段没传」和「字段传了零值」。

```go
type Req struct {
    ParentID uint   // 没传 → 0；传了 0 → 也是 0。无法区分
}
```

**三种解法**

| 方案 | 写法 | 适用 |
|------|------|------|
| **指针** | `ParentID *uint`，`nil` 表示没传 | 需要区分时首选 |
| 哨兵值 | 用 `-1` 表示没传 | 简单但易错 |
| `omitempty` + 业务约定 | — | **有坑，见下** |

**本项目用指针**

```go
type Comment struct {
    ParentID *uint   // nil = 顶级评论
}
```

好处：
- `nil` 与 SQL 的 `NULL` 语义一致，查询写 `parent_id IS NULL`
- JSON 里顶级评论输出 `"parent_id": null`，前端不用判断特殊值
- 能区分「用户传了 `parent_id: 0`」（非法）和「没传」（顶级评论）

**`omitempty` 的坑**

```go
PageSize int `form:"page_size" binding:"omitempty,min=1"`
// page_size=0 → omitempty 认为这是零值 → 跳过所有校验 → 放行
```

`omitempty` 的语义是「**零值就跳过**」，不是「字段不存在才跳过」。这是本项目实际踩到的坑（分页参数 `page_size=0` 返回 200 而非 400）。

**面试怎么答**
> 「Go 的零值设计导致无法区分『没传』和『传了零值』。需要区分时我用指针，`nil` 表示没传。比如评论的 `parent_id`，`nil` 表示顶级评论，和 SQL 的 `NULL` 语义一致。另一个相关的坑是 validator 的 `omitempty`，它的语义是『零值就跳过所有校验』，所以 `page_size=0` 会被当成没传而放行——这个我在项目里实际踩到了，后来改成不用 `omitempty`，把默认值处理放到 service 层。」

---

## 24. 什么时候该用缓存，什么时候不该用

**本项目的对照实验**：同样是「用户对文章的操作」，点赞用了 Redis，收藏没用。

| 维度 | 点赞 | 收藏 |
|------|------|------|
| 公开展示计数 | ✅ 文章上显示「N 赞」 | ❌ 不显示 |
| 访问模式 | 高频读——每次文章列表都要读 10 个计数 | 低频——只有「我的收藏」页 |
| 数据能否重建 | ✅ 可 COUNT | ✅ 可 COUNT（但没人查） |
| 用了缓存吗 | ✅ Redis | ❌ 没有 |

**判断标准**

1. **访问频率**：高频读才值得缓存。低频查询加缓存只是增加复杂度。
2. **数据能否重建**：不能重建的（权威数据）必须落库，不能只放缓存。
3. **一致性要求**：强一致的场景（余额、库存）不适合缓存，或需要复杂的失效策略。
4. **缓存收益 vs 复杂度**：收藏加缓存要处理「取消收藏后失效」「文章删除后失效」，但收益是省下几次低频查询——**不划算**。

**面试怎么答**
> 「我的项目里点赞用了 Redis 缓存计数，收藏没用。因为点赞数要公开展示在每篇文章上，列表页一次渲染 10 篇就要读 10 个计数，是高频读；而收藏数不公开，唯一查询是『我的收藏列表』，低频且必须 join 文章表拿详情，加缓存只有复杂度没有收益。判断标准是访问模式和数据能否重建，不是『用了缓存显得高级』。」

**这个回答的价值在于展示了「知道什么时候不用」的判断力。**

---

## 25. API 路径设计：用 `me` 消除越权面

**问题**：获取「当前用户的收藏列表」，路径怎么设计？

```
方案 A: GET /api/users/:id/favorites
方案 B: GET /api/users/me/favorites
```

**方案 A 的问题**

`:id` 是客户端可控的。必须额外校验：

```go
id := ctx.Param("id")
if id != currentUserID {
    return 403
}
```

漏掉这个校验就是**越权**（IDOR）——任何人改 URL 就能看别人的收藏。而校验可能被漏写、被后人改坏。

**方案 B 的优势**

```go
username := ctx.GetString("username")   // 只能查自己，客户端无从干预
```

**从设计上让错误不可能发生**，而不是「靠校验防止错误」。

**同类做法**
- GitHub：`/user/repos`、`/user/starred`
- Twitter：`/1.1/account/settings`

**面试怎么答**
> 「需要『当前用户』的接口我用 `/users/me/xxx` 而不是 `/users/:id/xxx`。因为 `:id` 客户端可控，必须额外校验否则就是越权；用 `me` 服务端从 token 取身份，客户端没有机会指定查谁。这是『从设计上消除错误』而不是『靠校验防止错误』——校验会漏，结构不会。」

**追问：`/users/me` 和 `/users/:id` 路由会冲突吗？**
> 「Gin 里静态段优先于参数段，`me` 会正确匹配到 `/users/me` 而不是被当成 `:id`。但要注意如果加 `GET /users/:id`，得确认 `me` 不被解析成 ID。」

---

## 26. JOIN 时 `ON` 与 `WHERE` 的区别

**INNER JOIN 下等价，LEFT JOIN 下完全不同。**

```sql
-- 写在 ON：关联条件的一部分
SELECT * FROM favorites f
JOIN articles a ON a.id = f.article_id AND a.deleted_at IS NULL
WHERE f.user_id = 1;

-- 写在 WHERE：过滤条件
SELECT * FROM favorites f
JOIN articles a ON a.id = f.article_id
WHERE f.user_id = 1 AND a.deleted_at IS NULL;
```

对 INNER JOIN 来说结果一样。但换成 LEFT JOIN：

| 写法 | 结果 |
|------|------|
| `ON ... AND a.deleted_at IS NULL` | 保留 favorites 的行，articles 字段为 NULL |
| `WHERE ... AND a.deleted_at IS NULL` | **过滤掉** articles 为 NULL 的行，退化成 INNER JOIN |

**本项目的选择**：写在 `ON` 里，因为语义是「我要关联到一篇**未删除的**文章」，而不是「关联完再筛掉」。

**面试怎么答**
> 「JOIN 的 `ON` 是关联条件，`WHERE` 是过滤条件。INNER JOIN 下两者等价，但 LEFT JOIN 下 `WHERE` 里的条件会过滤掉左表没有匹配的行，把 LEFT JOIN 退化成 INNER JOIN——这是很常见的坑。我写 JOIN 时会想清楚这个条件是『怎么关联』还是『要过滤什么』。」

---

## 27. 批量查询的顺序问题（`IN` 不保证顺序）

**问题**
```go
ids := []uint{3, 1, 2}                          // 想要的顺序
articles := db.Where("id IN ?", ids).Find(&as)  // 返回顺序？
```

**答案：不保证。** SQL 标准规定没有 `ORDER BY` 就没有顺序保证。MySQL 可能按主键顺序返回 `[1,2,3]`，也可能按索引扫描顺序。

**本项目的场景**

收藏列表要「按收藏时间倒序」，第一次查询拿到了 `[文章3, 文章2]`（按收藏时间）。补关联时用 `IN (3, 2)` 查，返回可能是 `[文章2, 文章3]`。直接按下标组装，顺序就错了。

**解决：用 map 还原**

```go
byID := make(map[uint]models.Article, len(fullArticles))
for _, a := range fullArticles { byID[a.ID] = a }

for i := range articles {           // 按原始顺序遍历
    full := byID[articles[i].ID]    // 用 map 取，不依赖返回顺序
    list = append(list, ...)
}
```

**面试怎么答**
> 「`WHERE id IN (?)` 的返回顺序不可依赖，SQL 没有 `ORDER BY` 就不保证顺序。所以批量查之后我用 map 按 ID 索引，再按原始顺序组装。如果直接按下标对应，『按时间倒序』这种语义就失效了，而且这种 bug 在小数据量下可能测不出来——数据量大了索引扫描顺序变了才暴露。」

---

## 28. 自关联关系设计（关注/粉丝）

**概念**：自关联指两个外键都指向同一张表。关注关系中 `follower_id` 和 `following_id` 都指向 `users`。

**为什么不用 GORM 的 `many2many`**

| 问题 | 说明 |
|------|------|
| 列名冲突 | 生成的中间表两个外键列都叫 `user_id`，需额外配置 |
| **无法表达方向性** | `many2many` 是「无序集合」；关注是有方向的，A→B 与 B→A 是两条独立记录 |
| 无法携带属性 | 关注时间、特别关注等无处存放 |

**本项目的做法**

```go
type Follow struct {
    FollowerID  uint  // 谁关注（主动方）
    FollowingID uint  // 关注谁（被动方）
    CreatedAt   time.Time
}
```

**对称查询抽成一个函数**

```sql
-- 我关注的人：JOIN 被关注者，过滤关注者
JOIN users ON users.id = follows.following_id  WHERE follows.follower_id = ?

-- 我的粉丝：JOIN 关注者，过滤被关注者
JOIN users ON users.id = follows.follower_id   WHERE follows.following_id = ?
```

只有两列互换，写两份极易「改一忘一」。参数化：

```go
func (r *followRepository) listByDirection(joinCol, filterCol string, ...)
```

**索引注意**：`following_id` 需单独建索引——查粉丝跳过联合索引左列 `follower_id`。

**面试怎么答**
> 「关注关系我没用 GORM 的 many2many，因为它是自关联——两个外键都指向 users 表。many2many 生成的中间表两个列都叫 user_id 需要额外配置，更重要的是它表达的是无序集合，而关注是有方向的：A 关注 B 和 B 关注 A 是两条独立记录。我用显式中间表模型，语义清晰，还能携带关注时间。查询时关注列表和粉丝列表的 SQL 完全对称只有两列互换，我抽成了一个参数化函数避免重复。」

---

## 29. 可选鉴权：公开接口与登录态

**概念**：有些接口是公开的，但登录后能返回更多信息。

**本项目的例子：用户主页**

| 请求 | 返回 |
|------|------|
| `GET /users/2`（未登录） | 基本信息 + 关注/粉丝数，`is_following: false` |
| `GET /users/2`（已登录且已关注） | 同上，`is_following: true` |

**三种方案**

| 方案 | 问题 |
|------|------|
| 全部要求登录 | 未登录看不到主页，产品体验差 |
| 两个接口 | 接口冗余，客户端要判断 |
| **可选鉴权** | 无 |

**实现要点**

```go
// 与 AuthMiddleware 的唯一区别：token 无效时不 Abort
username, err := utils.ParseJWT(token, ...)
if err != nil {
    ctx.Next()      // 降级为未登录，不阻断
    return
}
```

**为什么重要**

> 用户 token 过期了，正在浏览别人主页。
> - `AuthMiddleware` → 401，主页打不开
> - `OptionalAuthMiddleware` → 200，主页能看，只是不知道有没有关注

**公开内容的访问不应该因为「附带凭证过期」而被阻断。**

**安全警告**
`OptionalAuth` **只能用于公开数据接口**。写接口用错它就是越权漏洞——因为攻击者不带 token 也能通过中间件。

**面试怎么答**
> 「我有两个鉴权中间件。`AuthMiddleware` 用于必须登录的接口，token 无效返回 401。`OptionalAuthMiddleware` 用于公开但登录后体验更好的接口，比如用户主页——token 无效时不阻断，降级为未登录。这样 token 过期的用户仍能浏览公开内容，不会被迫跳登录页。但可选鉴权只能用在公开数据上，用在写接口上就是越权漏洞。」

---

## 30. 前端校验不是安全边界

**核心原则**：前端校验是**体验优化**，服务端校验是**数据保证**。两者目的不同，不是重复劳动。

**本项目的实例：不能关注自己**

前端可以给按钮加 `disabled`，但客户端能绕过：

```bash
curl -X POST /api/users/1/follow -H "Authorization: <alice的token>"
# alice 的 ID 是 1，这就是关注自己
```

不校验的后果：**粉丝数可自刷**——数据污染，公开指标失去意义。

**所有必须服务端校验的规则**

| 规则 | 不校验的后果 |
|------|-------------|
| 不能关注自己 | 粉丝数可自刷 |
| 只能改自己的文章 | 越权（IDOR） |
| 评论只能两级 | 数据深度失控 |
| 分页大小上限 | 资源耗尽攻击 |
| 父评论必须同文章 | 跨文章脏数据 |
| 身份从 token 取不从请求体取 | 身份伪造 |

**校验顺序技巧**

```go
// 先查自己（内存比较，不查库）
if me.ID == targetID { return ... }

// 再查目标用户（需要查库）
if _, err := s.userRepo.FindByID(targetID); err != nil { ... }
```

按「成本从低到高」排列：内存判断 → 单次查询 → 多次查询 → 写操作。这类优化成本为零，但要养成习惯。

**面试怎么答**
> 「前端校验是体验，后端校验是保证。前端能给即时反馈、减少无效请求，但客户端可以绕过一切前端校验直接发请求，所以所有约束都必须在服务端重新校验。比如『不能关注自己』，前端禁用按钮只是 UX，服务端不校验的话用户能给自己刷粉丝数。另外我会把校验按成本排序，内存判断放前面，需要查库的放后面，省一次查询。」

---

## 31. 400 / 401 / 403 / 404 的语义区分

| 状态码 | 含义 | 判断方法 | 本项目例子 |
|--------|------|---------|-----------|
| **400** | 请求本身不合法 | 换任何身份都不行 | 关注自己、分页为负、父评论跨文章、三级嵌套 |
| **401** | 未认证 | 你没告诉我是谁 | 未带 token、token 无效/过期 |
| **403** | 已认证但无权限 | 换成资源所有者就能成功 | 改别人的文章、删别人的评论 |
| **404** | 资源不存在 | 这个 ID 查不到 | 文章/评论/用户不存在 |

**判断口诀**：问「换个身份做同样的请求，能成功吗？」

- 能成功 → **403**（是权限问题）
- 不能成功 → **400**（是请求本身的问题）

**一个容易搞错的例子：父评论跨文章**

```
POST /articles/A/comments  {"content": "...", "parent_id": 2}
其中 #2 是文章 B 的评论
```

- 用 404 → 客户端以为「评论被删了」
- 用 403 → 客户端以为「我没权限」
- **用 400 才对** → 父评论存在，但你给的参数组合不合法

**为什么状态码重要**
状态码是 API 契约的一部分，客户端会据此做不同处理：

| 状态码 | 客户端典型处理 |
|--------|--------------|
| 401 | 跳转登录页 |
| 403 | 提示「无权限」 |
| 400 | 显示具体错误信息 |
| 500 | 提示「服务异常，请重试」 |

用错状态码会让客户端逻辑变复杂。全部返回 500 的话，客户端只能弹「未知错误」。

**面试怎么答**
> 「401 是『你是谁我不知道』，403 是『我知道你是谁，但你不能做这个』，400 是『你的请求本身有问题』。判断方法是问自己：换个身份做同样的请求能成功吗？能就是 403，不能就是 400。比如关注自己，换任何身份都不行，所以是 400；改别人的文章，换成作者本人就能成功，所以是 403。」

---

## 32. 金额精度：为什么不能用 float64

**核心问题**：`float64` 是 IEEE 754 二进制浮点，只能精确表示分母为 2 的幂的分数。

```go
0.1 + 0.2 == 0.30000000000000004   // true
```

`0.1` 在二进制中是无限循环小数，存储时就被截断。金额换算会累积误差。

**本项目的三层防护**

| 层 | 做法 | 原因 |
|----|------|------|
| **DTO** | `Rate string` | `encoding/json` 解析 JSON 数字默认用 float64，用 string 接收才不经过 float |
| **解析** | `decimal.NewFromString` | 不经过 float64，十进制精度完整保留 |
| **存储** | `DECIMAL(20,8)` | 数据库层面就是精确十进制 |

**最容易忽略的是第一层**：哪怕后面用 decimal，只要 DTO 是 `float64`，精度在 JSON 解析那一刻就丢了。

**外部 API 同理**

```go
// ❌ 精度在解析时丢失
type Resp struct {
    Rates map[string]float64 `json:"rates"`
}

// ✅ 拿原始字节交给 decimal
type Resp struct {
    Rates map[string]json.RawMessage `json:"rates"`
}
```

**替代方案对比**

| 方案 | 优点 | 缺点 |
|------|------|------|
| `DECIMAL` + decimal 库 | 精确、可读 | 需引入依赖 |
| 整数存最小单位（分） | 精确、无依赖 | 需手动处理小数位 |
| `float64` | 简单 | **有精度问题** |

**面试怎么答**
> 「金额和汇率我不用 float64，因为它是二进制浮点，`0.1+0.2 != 0.3`，会累积误差。我用 shopspring/decimal 配合 MySQL 的 DECIMAL(20,8)。关键是精度要从输入边界就开始防——DTO 里我用 string 接收而不是 float64，因为 encoding/json 解析 JSON 数字默认用 float64，一旦用 float64 接收，精度在解析那一刻就丢了，后面再用 decimal 也救不回来。这也是金融 API 用字符串传数值的原因。」

---

## 33. 第三方 API 集成：依赖放在写入侧

**两种接法**

```
❌ 读取侧（同步）：用户请求 → 实时调外部 API → 返回
✅ 写入侧（异步）：定时任务 → 外部 API → 本地库 → 用户查询本地库
```

**读取侧的三个问题**

| 问题 | 后果 |
|------|------|
| 外部 API 挂了 | 我们的接口直接 500 |
| 外部 API 慢 | 用户请求被拖慢、可能超时 |
| 有配额限制 | 每个用户请求消耗一次配额，很快用光 |

**写入侧的优势**

| 场景 | 行为 |
|------|------|
| 外部挂了 | 拉取失败只记日志，库里有上次数据，用户照常查 |
| 外部慢 | 只影响后台任务 |
| 有配额 | 每小时调 1 次，远低于限额 |

**这是真实后端系统的典型架构**：外部依赖在写入侧（异步、可重试、可降级），不在读取侧（同步、阻塞、放大故障）。

**实现要点**

```go
func (f *Fetcher) Start() {
    go func() {
        f.FetchOnce()                    // 启动时立即拉一次，避免空表
        ticker := time.NewTicker(f.interval)
        defer ticker.Stop()
        for range ticker.C { f.FetchOnce() }
    }()
}

func (f *Fetcher) FetchOnce() {
    if err != nil {
        log.Printf("[warn] fetch failed: %v", err)
        return                        // 只记日志，不 panic、不 Fatal
    }
}
```

**四个必须做的细节**

1. **启动时立即拉一次**：否则要等一个周期才有数据
2. **`time.Ticker` 而非 `time.Sleep`**：Sleep 会让间隔随执行耗时漂移
3. **错误只记日志**：外部故障必须隔离，不能让主服务崩溃
4. **HTTP 超时必设**：`http.Client{Timeout: 30s}`，不设会永久阻塞 goroutine

**面试怎么答**
> 「第三方 API 我放在写入侧而不是读取侧。写个定时任务每小时拉一次落库，用户查询走本地库加缓存。这样第三方挂了只是数据不新鲜，用户照常能查；如果放读取侧实时调，第三方一挂我们的接口就 500，而且每个用户请求都消耗配额。另外定时任务的错误只记日志不中断，HTTP 客户端必须设超时——不设超时的 http.Get 在对方无响应时会永久阻塞 goroutine。」

---

## 34. 定时任务的幂等设计

**问题**
定时任务每小时跑一次，但外部数据每天只更新一次。不去重的话一天产生 696 条重复记录。

**解法：联合唯一索引**

```go
FromCurrency string    `gorm:"uniqueIndex:uk_pair_date,priority:1"`
ToCurrency   string    `gorm:"uniqueIndex:uk_pair_date,priority:2"`
Date         time.Time `gorm:"uniqueIndex:uk_pair_date,priority:3"`
```

插入冲突时计入「跳过」而非「错误」：

```go
if errors.Is(err, gorm.ErrDuplicatedKey) {
    skipped++        // 预期行为，不是错误
    continue
}
```

**最容易踩的坑：Date 的语义**

```go
// ❌ 存拉取时刻：每次秒数都不同，唯一索引永不冲突，去重失效
record.Date = time.Now()

// ✅ 存汇率生效日（外部返回的日期）
record.Date = date
```

**用唯一索引做幂等的前提是：重复数据的所有索引列值完全相同。** 时间戳字段要想清楚是「事件发生时间」还是「数据生效时间」。

**实测**

```
首次启动：29 new, 0 skipped
重启后：  0 new, 29 skipped   ← 总数仍是 30
```

**顺带的好处：唯一索引同时服务查询**

`(from_currency, to_currency, date)` 既做去重约束，又服务换算查询：

```sql
WHERE from_currency = ? AND to_currency = ? ORDER BY date DESC
      ↑ 索引第 1 列        ↑ 索引第 2 列          ↑ 索引第 3 列
```

前两列精确匹配 + 第三列有序，MySQL 直接从索引取数据，**无需额外 filesort**。

**面试怎么答**
> 「定时任务的幂等我用唯一索引做。比如汇率表，`(from_currency, to_currency, date)` 联合唯一，重复插入会返回唯一键冲突，我捕获后计入『跳过』而不是当错误。这里有个坑：Date 必须存『汇率生效日』而不是『拉取时刻』——存拉取时刻的话每次秒数都不同，唯一索引永远不冲突，去重就失效了。用唯一索引做幂等的前提是重复数据的所有索引列值完全相同。另外这个索引同时服务换算查询，一个索引解决两个问题。」

---

## 35. Redis 的 KEYS 与 SCAN

**问题**：批量删除带前缀的键。

```go
// ❌ KEYS：O(N) 遍历全部键，会阻塞 Redis
keys, _ := rdb.Keys("exchange:rate:*").Result()
rdb.Del(keys...)
```

**为什么危险**
Redis 是**单线程**的。`KEYS *` 在百万级键的实例上会阻塞几秒到几十秒，期间**所有其他请求排队等待**。这是生产环境的常见事故。

**正确做法：SCAN**

```go
var cursor uint64
for {
    keys, next, err := rdb.Scan(cursor, "exchange:rate:*", 100).Result()
    if err != nil { return }
    if len(keys) > 0 {
        rdb.Del(keys...)
    }
    cursor = next
    if cursor == 0 { break }
}
```

**SCAN 的特点**

| 特性 | 说明 |
|------|------|
| 增量遍历 | 每次只处理一批（COUNT 参数），不阻塞 |
| 游标式 | 返回下一个游标，0 表示遍历完成 |
| **不保证完整** | 遍历期间键被增删，可能漏掉或重复 |

最后一点很重要：SCAN 不保证快照一致性。但对于「清空缓存」这类场景，漏掉几个键是可接受的（它们会因 TTL 自然过期）。

**其他 SCAN 家族**
- `SSCAN`：遍历 Set
- `HSCAN`：遍历 Hash
- `ZSCAN`：遍历 ZSet

**面试怎么答**
> 「生产环境不用 KEYS，因为它是 O(N) 的阻塞命令——Redis 是单线程的，`KEYS *` 在键多的实例上会卡住所有请求。用 SCAN，它是游标式增量遍历，每次处理一批不阻塞。代价是 SCAN 不保证完整遍历，遍历期间键被增删可能漏掉，但对清缓存这种场景可以接受，漏掉的会因 TTL 自然过期。」

---

## 36. Go 的测试组织方式

**Go 的硬性规则：测试文件必须和被测代码同目录**

```
services/
├── auth_service.go
├── auth_service_test.go    ← 必须在同一目录
└── article_service.go
```

**原因**：`go test ./pkg` 只扫描该包目录下的 `_test.go` 文件。这是工具链约束，不是风格偏好。

**两种包名可选**

| 包名 | 名称 | 能访问 |
|------|------|--------|
| `package services` | 内部测试 | 导出 + **未导出**标识符 |
| `package services_test` | 外部测试 | **只有导出的** |

**本项目用外部测试包**（`package services_test`）：

- **强制验证公开 API 是否够用**——写不下去就说明该导出的没导出
- **避免测试耦合内部实现**——重构改字段名不会让测试全挂
- Go 标准库（`net/http`、`encoding/json`）都是这个做法

**代价**：访问不到未导出类型，所以 mock 也放在同一个测试包里（`mocks_test.go` 声明 `package services_test`）。`_test.go` 里的类型不会进入生产构建。

**什么时候用内部测试**：需要测未导出的纯函数（如 `normalizeCurrency`）时，在同目录另开 `xxx_internal_test.go`，声明 `package services`。同一目录可以共存两种测试包。

**面试怎么答**
> 「Go 的测试文件和代码同目录，因为 `go test ./pkg` 只扫描该目录的 `_test.go`。我项目里用 `package services_test` 外部测试包，只能访问导出标识符——这样能强制验证公开 API 是否够用，也避免测试耦合内部实现。需要测未导出函数时会在同目录另开内部测试包。」

---

## 37. 单元测试与集成测试的分工

**测试金字塔**

```
        /\
       /  \      E2E（少量，慢）
      /____\
     /      \    集成测试（中量，真实依赖）
    /________\
   /          \  单元测试（大量，快）
  /____________\
```

**本项目的分工**

| 层 | 方式 | 数量 | 耗时 | 验证什么 |
|----|------|------|------|---------|
| service | mock | 65 | 3 秒 | 业务规则：归属校验、幂等、分页归一化 |
| repository | 真实 MySQL | 47 | 130 秒 | SQL 正确性：唯一索引、事务、JOIN、DECIMAL |

**为什么两者都需要**

- **单元测试快**，但 mock 无法验证 SQL 写对没有（比如索引用错、JOIN 写错、`GREATEST` 拼错）
- **集成测试真实**，但慢且需要外部依赖

**如果只写单元测试**：`WHERE article_id = ?` 写成 `WHERE id = ?` 也测不出来——mock 里两个都对。

**如果只写集成测试**：跑一次要 2 分钟，开发时不会频繁跑；而且失败时难以定位是业务逻辑还是 SQL 问题。

**面试怎么答**
> 「我写了两层测试。service 层用 mock 写单元测试，75 个用例几秒跑完，验证业务规则；repository 层用真实 MySQL 写集成测试，70 个用例验证 SQL 正确性——唯一索引、事务、JOIN、软删除这些 mock 测不出来。分工的原则是：能用 mock 验证的放单元测试，必须依赖真实数据库的放集成测试。」

---

## 38. mock 的设计要点

**① 必须返回真实的哨兵错误**

```go
// ❌ 返回新错误：service 用 errors.Is 判断会失败
return nil, errors.New("not found")

// ✅ 返回真实的哨兵错误
return nil, repositories.ErrNotFound
```

**mock 的行为必须与真实实现在契约层面一致**，否则测试通过但线上失败。

**② 必须模拟真实实现的所有行为**

评论的 `ListTopLevel` 在真实实现里**刻意用了两个不同的查询作用域**：

```go
r.db.Unscoped().Where(...).Find(&comments)        // 列表含已删除
r.db.Model(&Comment{}).Where(...).Count(&total)   // 计数不含已删除
```

mock 图省事用一个循环，测试立刻失败。**这说明 mock 少模拟一个行为，就少测一个行为**。

**③ 记录调用次数，断言「不该发生的事」**

```go
assert.Zero(t, articleRepo.updateWithTagsCalls, "越权时绝不能写库")
```

**只断言返回 403 是不够的**：如果实现是「先更新再检查归属」，返回值也正确，但数据已被改坏。

**④ 提供开关模拟难以复现的场景**

```go
type mockUserRepo struct {
    forceDuplicateOnCreate bool   // 强制 Create 返回重复键
}
```

真实世界的并发竞态是概率性的，很难稳定复现。用开关精确控制失败时机。

**面试怎么答**
> 「写 mock 有几个要点：一是必须返回真实的哨兵错误，不能用 `errors.New` 造新的，否则 `errors.Is` 判断会失效；二是必须模拟真实实现的所有行为，包括查询作用域、关联加载这些细节，少模拟一个就少测一个；三是记录调用次数，能断言『不该发生的事』，比如越权时不应该写库；四是提供开关模拟并发竞态这类难以稳定复现的场景。」

---

## 39. 如何设计有区分力的测试用例

**核心原则：让「正确实现」和「错误实现」产生不同结果。**

**反例：排序测试**

要验证收藏列表「按收藏时间排序」而非「按发布时间排序」。如果测试数据里两个顺序一致：

```go
article1 := seedArticle(...)          // 早发布
article2 := seedArticle(...)          // 晚发布
repo.Create(alice, article1)          // 先收藏早发布的
repo.Create(alice, article2)          // 后收藏晚发布的

// 两种实现都得到 [article2, article1]，测试无区分力
```

**正例：刻意构造相反顺序**

```go
article1 := seedArticle(...)          // 早发布
time.Sleep(1100 * time.Millisecond)
article2 := seedArticle(...)          // 晚发布

repo.Create(alice, article2)          // 先收藏晚发布的
time.Sleep(1100 * time.Millisecond)
repo.Create(alice, article1)          // 后收藏早发布的

// 按收藏时间 → [article1, article2]
// 按发布时间 → [article2, article1]  ← 结果不同，有区分力
```

**另一个例子：关键词搜索**

搜 `"Go"` 时测试数据里有 `"goroutine"`，`LIKE '%Go%'` 会误命中（大小写不敏感 + 子串匹配）。改用互不包含的关键词。

**边界值测试**

分页上限测试不能只测 `page_size=99999`，还要测相邻的 `100` 和 `101`：

```go
{"边界值 100 不截断", 1, 100, 1, 100},
{"边界值 101 截断到 100", 1, 101, 1, 100},
```

**只测 99999 抓不到 off-by-one**：如果实现写成 `if pageSize >= maxPageSize`，99999 的用例照样通过。

**面试怎么答**
> 「设计测试用例时我会想：这个用例能不能区分正确实现和错误实现？比如测排序，如果测试数据的两个顺序一致，无论按哪个字段排都能通过，那就白测了。所以我会刻意构造相反的顺序。再比如测分页上限，只测 99999 抓不到 off-by-one 错误，要测 100 和 101 这对相邻值。」

---

## 41. 楼中楼评论：扁平化 + 引用的设计

**需求**：一个评论区可以有多个楼层，楼里不能起楼，但层与层之间可以互相回复。

**常见错误做法：用 parent_id 做无限嵌套**

```go
type Comment struct {
    ParentID *uint   // 指向父评论
}
```

问题：
- 查询要递归（MySQL 8 递归 CTE 或闭包表）
- 前端要处理无限缩进，移动端屏幕不够
- 删除中间层会产生孤儿链

**本项目的做法：两个字段分工**

| 字段 | 作用 | 谁决定 |
|------|------|--------|
| `parent_id` | 属于哪一楼 | **服务端推导** |
| `reply_to_id` | 回复楼里哪一条 | 客户端指定 |

**服务端的推导逻辑**：

```go
floorID := target.ID
if target.ParentID != nil {
    floorID = *target.ParentID   // 回复的是回复 → 取它所属的楼层
}
comment.ParentID = &floorID
```

所以无论回复楼里第几层，`parent_id` 永远指向同一个顶级评论——**楼层不会嵌套，这是结构上的保证，不是靠校验拦截。**

**实测数据**

```
1F  id=1  parent=NULL  reply_to=NULL   alice
    id=2  parent=1     reply_to=1      bob 回复 alice
    id=3  parent=1     reply_to=2      alice 回复 bob
```

所有回复都在同一楼（`parent_id=1`），`reply_to_id` 记录回复对象。

**面试怎么答**
> 「评论我做的是楼中楼，但没用无限嵌套的 parent_id，而是两个字段分工：`parent_id` 表示属于哪一楼，由服务端推导；`reply_to_id` 表示回复楼里哪一条，由客户端指定。所以无论回复楼里第几层，`parent_id` 都指向同一个顶级评论，楼层永远不会嵌套。这样查询只需要两次 SQL（查顶级评论 + 按 parent_id 批量查回复），前端也只需要渲染一层缩进。如果是无限嵌套，就得用递归 CTE 或闭包表，查询复杂度和移动端展示都是问题。」

---

## 42. GORM 自关联的外键陷阱

**问题**：给评论加「回复了哪条评论」的关联。

**错误写法**

```go
ReplyToID *uint `gorm:"index"`
ReplyTo   *User `gorm:"foreignKey:ReplyToID"`   // ❌ 类型是 User
```

GORM 按字段类型推断关联目标，建出：

```sql
FOREIGN KEY (reply_to_id) REFERENCES users(id)   -- ❌ 应该是 comments
```

插入 `reply_to_id=5` 时，MySQL 去 `users` 表找 id=5，找不到就报 `violates foreign key constraint`。

**正确写法**

```go
ReplyTo *Comment `gorm:"foreignKey:ReplyToID"`   // ✅ 指向自己这张表
```

**这个 bug 特别隐蔽**：开发时 `reply_to_id=1` 恰好对应 alice（user id 也是 1），第一次测试能成功；等评论 ID 涨到 3、5 而用户只有 1、2 时才开始报错。

**面试怎么答**
> 「用 GORM 做自关联时踩过一个坑：给评论加『回复了哪条评论』的字段，我写成了 `ReplyTo *User`，GORM 按字段类型推断，建出了 `reply_to_id REFERENCES users(id)` 的外键——但实际存的是评论 ID。插入时 MySQL 去用户表找不到对应 ID 就报外键错误。改成 `ReplyTo *Comment` 才对。教训是 ORM 的约定推断错了不会有编译错误，只在运行时炸，而且测试数据 ID 恰好对齐时会被掩盖。」

**追问：怎么发现这种问题？**
> 「看建表语句。`SHOW CREATE TABLE` 能直接看到外键指向哪张表，比读代码可靠。」

---

## 43. 通知系统：轮询 vs 实时推送

**三种方案对比**

| 方案 | 延迟 | 复杂度 | 多实例 |
|------|------|--------|--------|
| **轮询（本项目）** | ≤30 秒 | 极低 | 无问题 |
| SSE | 毫秒级 | 中（连接管理、心跳、重连） | 需 Redis Pub/Sub |
| WebSocket | 毫秒级 | 高（双向、协议升级） | 需 Redis Pub/Sub |

**本项目的选择理由**

通知不是强实时需求——用户不会盯着页面等通知。30 秒延迟完全可接受，而轮询：

- 无状态，服务重启不影响
- 多实例部署天然正确（每个实例都能查库）
- 前端代码就三行（`setInterval` + `fetch`）

**前端实现**

```js
const UNREAD_POLL_MS = 30000;
async function refreshUnread() {
    const d = await api('/notifications/unread-count', { auth: true });
    if (d.count !== store.unread) {          // 只在变化时重绘
        store.unread = d.count;
        renderMast(currentActiveKey);         // 保留导航高亮
    }
}
```

**两个细节**：
- **只在数值变化时重绘** —— 避免每 30 秒无谓重建 DOM
- **失败静默忽略** —— 未读数拉不到不该弹错误提示干扰用户

**面试怎么答**
> 「通知我用轮询，30 秒一次。因为通知不是强实时需求，用户不会盯着页面等。轮询无状态、多实例天然正确、前端代码几行就够。SSE 或 WebSocket 延迟低，但要处理连接管理、心跳、重连，多实例还要 Redis Pub/Sub，成本高很多。我的原则是：先做简单的，等真有实时性需求再升级。」

**追问：轮询会不会浪费资源？**
> 「会，但可控。未读数是一个 COUNT 查询，走 `(recipient_id, is_read)` 联合索引，成本很低。而且我只在登录状态下轮询，登出就停。如果用户量大，可以改成『有通知时才推送』——比如用长轮询（long polling），请求挂起 30 秒，有数据立即返回，没数据超时返回。」

---

## 44. 通知的失败处理：不能拖垮主流程

**问题**：用户发表评论成功后，要给他文章的作者发通知。如果通知写库失败怎么办？

**错误做法**

```go
if err := s.commentRepo.Create(comment); err != nil {
    return nil, err
}
if err := s.notifyRepo.Create(notification); err != nil {
    return nil, err   // ❌ 评论已成功，却因为通知失败返回错误
}
```

用户看到「评论失败」，但评论其实已经写进数据库了——**这是最糟的体验**。

**本项目的做法**

```go
// 1. 先写评论（核心路径，失败要报错）
if err := s.commentRepo.Create(comment); err != nil {
    return nil, err
}

// 2. 异步发通知（非核心路径，失败只记日志）
go func() {
    if err := s.notifyRepo.Create(notification); err != nil {
        log.Printf("[warn] create notification failed: %v", err)
    }
}()
```

**两个决策叠加**：

| 决策 | 理由 |
|------|------|
| **异步** | 通知晚几百毫秒无所谓，没必要让用户等 |
| **失败只记日志** | 通知是锦上添花，不能因为它失败让核心功能报错 |

**这和缓存删除失败的处理是同一个思路**：

```go
// 点赞成功后删缓存
if err := s.rdb.Del(key).Err(); err != nil {
    log.Printf("[warn] redis del failed: %v", err)   // 只记日志
}
```

**面试怎么答**
> 「通知这类附加功能，失败处理要格外小心。我的做法是异步写库 + 失败只记日志：评论先落库（核心路径，失败要报错），然后 goroutine 去写通知，写失败只打日志。因为让用户看到『评论失败』但实际评论已经存进数据库了，是最糟的体验。这个思路和缓存删除失败只记日志是一样的——非核心路径的失败不应该拖垮核心流程。」

---

## 45. 生产环境必备的六件事

**从「能跑」到「能上线」的差距**

开发环境能跑通的代码，直接部署到公网会有一堆问题。这六项是底线：

| # | 项 | 不做会怎样 |
|---|-----|-----------|
| 1 | 运行模式设为 release | debug 模式打印所有路由、性能差 |
| 2 | 优雅关闭 | 发版时正在写库的请求被硬切断 |
| 3 | 请求限流 | 登录接口被暴力破解、注册接口被刷爆 |
| 4 | 健康检查端点 | 编排系统无法判断服务是否真活着 |
| 5 | 日志落盘 | 容器重启后日志丢失，线上问题无从追查 |
| 6 | HTTP 超时 | 慢速攻击（Slowloris）耗尽连接池 |

**优雅关闭的实现**

```go
srv := &http.Server{Addr: port, Handler: r}
go srv.ListenAndServe()

quit := make(chan os.Signal, 1)
signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
<-quit

ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
defer cancel()
srv.Shutdown(ctx)   // 停止接收新请求，等待在途请求完成
```

**为什么重要**：`docker compose restart` 或发版会发 SIGTERM。不优雅关闭的话，正在写库的请求被切断，用户看到错误，严重时留下不完整数据。

**健康检查的分级设计**

| 情况 | HTTP | status | 理由 |
|------|------|--------|------|
| 全部正常 | 200 | ok | — |
| **数据库挂** | **503** | degraded | 服务真的不可用 |
| Redis 挂 | 200 | degraded | 仍可降级运行（缓存是加速层） |

**这个区分很重要**：Redis 挂了不该让负载均衡把实例摘掉，因为服务还能用。

**面试怎么答**
> 「上线前我补了六项生产化改造：release 模式、优雅关闭、限流、健康检查、日志落盘、HTTP 超时。其中健康检查我做了分级——数据库不可达返回 503，但 Redis 不可达只标记 degraded 并返回 200，因为缓存只是加速层，服务还能降级运行。优雅关闭是为了避免发版时切断在途请求。」

---

## 46. 限流：Redis 固定窗口 + 可信代理

**为什么用 Redis 而不是内存计数器**

```go
// ❌ 内存计数器
var counts = map[string]int{}   // 多实例时各算各的，实际限额放大 N 倍

// ✅ Redis INCR（原子、跨进程、跨实例）
count, _ := rdb.Incr(key).Result()
```

**固定窗口算法**

```go
count := INCR(key)
if count == 1 { EXPIRE(key, window) }   // 首次请求时设过期
if count > limit { 429 }
```

简单够用。代价是窗口边界可能有最多 2 倍瞬时突刺（比如 00:59 打满 10 次，01:00 又能打 10 次）。对「防暴力破解」这个目标完全够用。

**三个关键细节**

| 细节 | 理由 |
|------|------|
| key 用 `ctx.FullPath()` 而非 `URL.Path` | 否则 `/articles/1` 和 `/articles/2` 算不同 key，限额被绕过 |
| Redis 故障时**放行** | 限流是保护措施，不是核心功能，不能因它让服务不可用 |
| 返回 `Retry-After` 头 | HTTP 标准，客户端知道多久后重试 |

**必须配置可信代理**

这是最容易漏的一步：

```go
r.SetTrustedProxies([]string{"127.0.0.1"})
```

**不配置的话**，Gin 默认信任所有来源的 `X-Forwarded-For`：

```bash
# 攻击者每次换一个伪造 IP，限流完全失效
curl -H "X-Forwarded-For: 1.1.1.1" ...
curl -H "X-Forwarded-For: 1.1.1.2" ...
```

**原理**：只信任已知代理。请求来自 Nginx（127.0.0.1）时才采信它转发的 `X-Forwarded-For`；直连应用的请求用 TCP 源 IP。

**面试怎么答**
> 「限流我用 Redis 的固定窗口：INCR + EXPIRE，认证接口 10 次/分钟，写操作 60 次/分钟。用 Redis 而不是内存计数器，因为多实例部署时内存计数器各算各的，实际限额会被放大。有个坑要注意：限流的 key 依赖客户端 IP，而 Gin 默认信任所有代理，客户端可以伪造 X-Forwarded-For 绕过限流，所以必须配置 SetTrustedProxies 只信任自己的 Nginx。」

---

## 47. 2G 内存服务器部署三个服务

**问题**：MySQL 8 默认 buffer pool 是系统内存的 50%，2G 机器上约 1G。加上 Redis 和 app，直接 OOM。

**三层防护**

**① 容器内存硬上限**

```yaml
deploy:
  resources:
    limits:
      memory: 700M
```

超限被 cgroup 杀掉容器，由 `restart: unless-stopped` 拉起——**比拖垮整台机器好**。

**② 应用层调优**

```yaml
command:
  - --innodb-buffer-pool-size=256M
  - --performance-schema=OFF     # 省约 200MB
  - --max-connections=100
```

**`performance-schema=OFF` 是隐藏的内存大户**：默认开启，用于性能诊断，占 200MB 左右。小项目用不上。

**③ swap 兜底**

```bash
fallocate -l 2G /swapfile && mkswap /swapfile && swapon /swapfile
sysctl vm.swappiness=10
```

swap 不能替代内存（慢几个数量级），但能避免 OOM killer 直接杀进程。`swappiness=10` 让系统尽量用内存。

**内存预算**

| 服务 | 上限 |
|------|------|
| MySQL | 700M |
| Redis | 200M |
| app | 300M |
| 容器合计 | 1200M |
| 系统 + Nginx | ~800M |
| swap | 2G |

**面试怎么答**
> 「2G 内存跑 MySQL + Redis + app，必须显式限制内存，否则 MySQL 默认按系统内存的 50% 分配 buffer pool，直接 OOM。我的做法是三层：容器设内存硬上限，MySQL 关掉 performance-schema 省 200MB 并调小 buffer pool，再加 2G swap 兜底。监控上要看 docker stats 和 dmesg 里的 OOM 记录。」

---

## 48. 密钥泄露到 git 历史怎么处理

**核心原则**：一旦进过 git 历史，必须视为已泄露并**轮换**，清理历史只是减少暴露。

**四步处理**

**① 轮换密码**（唯一真正有效的措施）

```sql
ALTER USER 'root'@'localhost' IDENTIFIED BY '新密码';
```

**② 重写历史**

```bash
git filter-branch --force --tree-filter   'sed -i "s/旧密码/REDACTED/g" config/config.yml' -- --all
```

**③ 清理残留**

`filter-branch` 把旧提交存在 `refs/original/`，reflog 也在，不清理仍能搜到：

```bash
git for-each-ref --format="%(refname)" refs/original/ | xargs -r -n1 git update-ref -d
git reflog expire --expire=now --all
git gc --prune=now --aggressive
git log --all -S "旧密码"    # 应无输出
```

**④ 强推**

```bash
git push --force origin main
```

**代价**：所有 commit hash 变更，文档里的引用全部失效。

**预防**
- `.gitignore` 覆盖 `.env`
- 提交前 `git diff --cached` 检查
- 用 `gitleaks` / `git-secrets` / GitHub secret scanning 自动拦截

**面试怎么答**
> 「我在项目里踩过这个坑：数据库密码被写进配置文件提交了。处理分四步：先轮换密码（这是唯一真正有效的），再用 git filter-branch 重写历史，然后清理 refs/original 和 reflog（不清理的话 git log -S 还能搜到），最后强推。代价是所有 commit hash 变了。教训是密钥一旦进过历史就必须轮换，清理历史只是减少暴露。预防上应该用 gitleaks 这类工具在提交前拦截。」

---

## 49. 性能压测：怎么测、怎么看、怎么讲

**压测回答什么问题**

| 问题 | 指标 |
|------|------|
| 一秒能扛多少请求？ | QPS（Requests/sec） |
| 用户感受到的延迟？ | P50 / P95 / P99 |
| 压力下会不会崩？ | 错误率、超时 |
| 缓存到底有没有用？ | 对照实验的差值 |

**为什么看 P99 不看平均值**

平均值会把长尾藏起来。100 个请求里 99 个 1ms、1 个 1 秒，平均才 11ms，但那个等 1 秒的用户已经走了。**P99 才是用户抱怨的部分。**

**本项目的实测数据（本地，50 并发）**

| 接口 | QPS | P95 |
|------|-----|-----|
| 文章列表（Preload 关联） | 5,014 | 22.2ms |
| 汇率列表（无缓存） | 10,916 | 13.8ms |
| **汇率换算（命中缓存）** | **19,672** | **4.7ms** |

**缓存收益对照**：同一模块下，有缓存的接口 QPS 高 80%，P95 快 2.9 倍。

**三个容易犯的错**

| 错误 | 后果 |
|------|------|
| **压测机与被压服务同机** | 两者抢 CPU，数字严重偏低/偏高，没有参考价值 |
| **不预热直接压** | 前几百个请求要建连接、暖缓存，污染结果 |
| **只报绝对数字** | 「我的 QPS 5000」没意义，除非说明硬件、并发、接口 |

**我犯过的一个错误：缓存对照实验设计错了**

第一次想验证缓存收益，做法是「清空 Redis → 压测 → 预热 → 再压测」。结果两次差异很小，因为**清空后第一个请求就把缓存回填了，剩下 1999 个都命中缓存**——测的根本不是「无缓存」。

正确做法：**对比同模块下「有缓存」和「无缓存」的两个接口**：

```
汇率列表  GET /exchange-rates          （每次查库）
汇率换算  GET /exchange-rates/convert  （查 Redis）
```

这样才是干净的对照。

**面试怎么答**
> 「我用 hey 做过压测。本地 50 并发下，文章列表 5000 QPS、P95 22ms，汇率换算命中缓存后 19000 QPS、P95 4.7ms。最有价值的是一个对照实验：同模块下无缓存的接口 10900 QPS、有缓存的 19600 QPS，P95 从 13.8ms 降到 4.7ms，这个差值就是缓存的实际收益。不过我会主动说明这些是本地数字，会偏高——真实数据要部署后用远程压测。」

**追问：为什么 QPS 这么高？**
> 「因为这是简单查询，本地数据库也快。而且压测机和服务同机，请求不经过网络。真实服务器上 2核2G 会低不少。我报这些数字是为了做相对比较，不是性能承诺。」

**追问：怎么找瓶颈？**
> 「看延迟分布的形状。如果 P50 很低但 P99 很高，说明有偶发的慢请求，通常是数据库锁或者 GC。如果整体都慢，看 CPU 和数据库连接池。我这个项目的已知瓶颈是关键词搜索——`LIKE '%kw%'` 用不了索引，数据量大了会全表扫描。」

---

## 50. 待补充（随开发进度更新）

- 通知的单元测试（待补）
- like/follow 接入通知（待做）


- 通知的单元测试（待补）
- like/follow 接入通知（待做）


- Docker 多阶段构建（已完成，见 architecture 第 11 章）
- CI 流水线（已完成）
- 通知的单元测试（待补）
