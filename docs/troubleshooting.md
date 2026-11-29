# 问题档案 / Troubleshooting

> 记录开发中遇到的非平凡问题：**现象 → 根因 → 解决 → 教训**。
> 目的：遇到同类问题能快速定位，面试时能讲出「踩过什么坑、怎么修的」。

---

## 1. JWT 鉴权完全失效（Bearer 前缀不匹配）

**现象**
登录/注册能正常返回 token，但携带该 token 访问受保护接口（如 `POST /api/exchangeRates`）永远返回 401。

**根因**
生成 token 时拼接的是 `"Bearer" + token`（**没有空格**），而解析时按 7 个字符判断：

```go
if len(tokenString) > 7 && tokenString[:7] == "Bearer" { ... }
```

`"Bearer"` 本身只有 6 个字符，`tokenString[:7]` 永远取到 `"Bearere"`，与 `"Bearer"` 不相等 → 前缀永远剥不掉 → `jwt.Parse("BearereyJ...")` 必然失败。

**解决**
统一使用带空格的 `"Bearer "`，解析改用 `strings.HasPrefix`：

```go
const bearerPrefix = "Bearer "
if strings.HasPrefix(tokenString, bearerPrefix) {
    tokenString = tokenString[len(bearerPrefix):]
}
```

**教训**
- 字符串协议（前缀、分隔符）一定要**生成和解析用同一个常量**，不要在两处各写一遍字面量。
- 「登录成功」不等于「鉴权可用」，端到端测试必须覆盖「带 token 访问受保护接口」。

---

## 2. 敏感信息硬编码并提交进仓库

**现象**
`config.yml` 里有数据库 root 明文密码；`utils.go` 里 JWT 密钥写死为 `"secret"`；Redis 地址密码硬编码。

**根因**
初期图方便，把配置和代码混在一起。

**解决**
- `config.yml` 只保留非敏感项（host/port/连接池）。
- 密码、JWT 密钥、Redis 密码走环境变量：本地 `.env`（已被 `.gitignore` 忽略）+ `godotenv` 加载。
- 仓库只提交 `.env.example` 模板。
- 启动时若 `JWT_SECRET` 为空直接 `log.Fatal`（**快速失败**，避免用空密钥跑起来）。

**遗留风险**
旧密码已存在于 git 历史中，**必须视为已泄露**，应尽快修改数据库密码（`ALTER USER ... IDENTIFIED BY ...`），并同步更新本地 `.env`。

**教训**
- 密钥类信息**绝不进代码、绝不进仓库**，发现泄露后「删除」不够，必须**轮换**。
- 配置应分层：非敏感放文件，敏感放环境变量。

---

## 3. db.DB() 错误检查顺序错误导致潜在 panic

**现象**
数据库初始化失败时可能 panic 而非输出可读错误。

**根因**
```go
sqlDB, err := db.DB()
sqlDB.SetMaxIdleConns(...)   // err != nil 时 sqlDB 为 nil
if err != nil { ... }        // 检查太晚
```

**解决**
错误检查紧跟在产生错误的调用之后，再使用返回值。

**教训**
Go 的惯例是「**err 紧跟调用**」，不要隔几行再检查。

---

## 4. 每次请求都执行 AutoMigrate

**现象**
创建文章、注册、创建汇率的 handler 里都在调用 `global.Db.AutoMigrate(...)`。

**根因**
把「建表」这种一次性的 DDL 当成了业务逻辑的一部分。

**解决**
统一移到 `config/db.go` 启动时执行一次，`AutoMigrate` 列表包含全部模型。

**教训**
- DDL（建表/改表）与 DML（增删改查）职责不同，前者只在启动/发布时做。
- 每次请求跑 DDL 既浪费性能，也可能在高并发下引发锁竞争。

---

## 5. 依赖标记混乱（直接依赖被标成 indirect）

**现象**
`go.mod` 里 `go-redis`、`jwt`、`crypto` 等被直接 import 的包却被标记为 `// indirect`。

**根因**
长期手动改代码但未运行 `go mod tidy`。

**解决**
执行 `go mod tidy`，让 Go 重新计算依赖图。

**教训**
提交前跑一次 `go mod tidy` + `go build ./...`，保证依赖与编译状态干净。

---

## 6. Windows 下 Git 提示 LF will be replaced by CRLF

**现象**
`git add` 时大量 `warning: LF will be replaced by CRLF`。

**根因**
Windows 默认 `core.autocrlf=true`，Git 在检出/提交时转换换行符。

**解决**
无需处理（对 Go 代码无影响）。若团队协作需要统一，可加 `.gitattributes` 指定 `* text=auto eol=lf`。

**教训**
区分「警告」与「错误」；这类提示不影响功能，不必惊慌。

---

## 7. GORM 多对多模型 JSON 序列化无限递归

**现象（预防性记录）**
`Tag` 模型里有 `Articles []Article`，`Article` 里有 `Tags []Tag`，直接 JSON 序列化会无限递归。

**解决**
在反向关联字段上加 `json:"-"`，并且**API 输出统一走 DTO**，不直接序列化 model。

**教训**
双向关联的 model 不要直接暴露给 API；这也是「DTO 与 model 分离」的又一个理由。

---

## 8. GORM 未指定字段类型导致建表失败（Error 1170）

**现象**
首次启动服务，`AutoMigrate` 直接失败退出：

```
Error 1170 (42000): BLOB/TEXT column 'name' used in key specification without a key length
CREATE TABLE `tags` (... `name` longtext NOT NULL, ..., UNIQUE INDEX `idx_tags_name` (`name`))
```

**根因**
`models.Tag.Name` 只写了 `gorm:"uniqueIndex;not null"`，**没有指定 `type`**。

GORM 对未指定类型的 `string` 字段，在 MySQL 下默认映射为 **`longtext`**（为了兼容任意长度，选了最宽松的类型）。而 MySQL 规定 `TEXT`/`BLOB` 这类大字段**不能整列建索引**（只能建前缀索引 `name(64)`），因为大字段整列索引会撑爆索引页。

排查时发现这不是 `tags` 一个表的问题——查实际建表语句，`users.password`、`articles.title`、`articles.preview` 全是 `longtext`：

```sql
-- 修复前
`username` varchar(191) NOT NULL,   -- 侥幸：unique 标签让 GORM 知道要建索引，自动降级
`password` longtext NOT NULL,       -- bcrypt 哈希固定 60 字符，用 longtext 纯浪费
`title`    longtext NOT NULL,       -- 无法排序、无法前缀检索
`preview`  longtext,
```

`username` 之所以是 `varchar(191)`，是因为 `unique` 标签让 GORM 知道要建索引，才自动降级成可索引类型。**这说明 GORM 的类型推断是「按标签猜测」而非「按语义推断」**，不可依赖。

**解决**
所有 string 字段显式声明类型与长度：

```go
// models/user.go
Username string `gorm:"type:varchar(32);uniqueIndex;not null"`  // 与 dto max=32 对齐
Password string `gorm:"type:varchar(255);not null"`             // bcrypt 60 字符，留余量给 argon2

// models/article.go
Title    string `gorm:"type:varchar(200);not null;index"`
Content  string `gorm:"type:text;not null"`                     // 正文确实需要长文本
Preview  string `gorm:"type:varchar(500)"`

// models/tag.go
Name     string `gorm:"type:varchar(32);uniqueIndex;not null"`

// models/exchange_rate.go
FromCurrency string `gorm:"type:varchar(8);not null;index"`     // ISO 4217 货币码最长 3 位
```

因为字段类型变更无法被 `AutoMigrate` 自动完成（GORM 不会把 `longtext` 改成 `varchar`，属于破坏性变更），需重建库：

```sql
DROP DATABASE blogdb;
CREATE DATABASE blogdb CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
```

**教训**
- **「能编译」≠「能跑」**。这个 bug 只有在真实启动、真实连库时才暴露；`go build` 和 `go vet` 全绿也发现不了。端到端冒烟测试是必需环节。
- ORM 的「约定优于配置」是双刃剑：GORM 为了让你不写类型也能跑，选了最宽松的 `longtext`；但这个默认值在需要索引时就崩了。**所有需要索引/排序/唯一约束的字段都应显式声明类型**。
- `varchar(191)` 这个数字来自 MySQL 5.7 时代 utf8mb4 单列索引 767 字节限制（767/4≈191），是历史兼容值。自己声明类型时可以按业务实际需要给更精确的长度。
- 字段类型变更属于**破坏性 schema 变更**，生产环境必须走迁移工具（如 golang-migrate）而不是依赖 AutoMigrate。

---

## 9. 分页参数校验与归一化逻辑冲突（binding 让 service 代码成为死代码）

**现象**
端到端测试发现两个矛盾行为：

```
GET /api/articles?page_size=99999  →  HTTP 400
  {"code":40000,"message":"...failed on the 'max' tag"}

GET /api/articles?page_size=0      →  HTTP 200（本该被拦截或归一化）
```

**根因**
校验规则分散在 dto 和 service 两处，语义互相矛盾：

```go
// dto/article.go —— 修复前
PageSize int `form:"page_size" binding:"omitempty,min=1,max=100"`

// services/article_service.go
if query.PageSize > maxPageSize { query.PageSize = maxPageSize }  // 永远走不到
```

两个问题：

1. **`max=100` 让截断逻辑成为死代码**：binding 校验在 `ShouldBindQuery` 阶段就返回 400 并中止，`service.List` 里的 `if > 100 { = 100 }` 根本执行不到。同一件事写了两遍，实际只有一遍生效。
2. **`omitempty` 的语义被误解**：它的意思是「**零值就跳过所有校验**」，不是「字段不存在才跳过」。而 `0` 正是 `int` 的零值，所以 `page_size=0` 被当成「没传」直接放行。

**解决**
明确分工，一件事只在一处管：

| 层 | 职责 | 具体规则 |
|----|------|---------|
| dto binding | 只拦**格式非法**的输入 | 负数 → 400 |
| service | 负责**业务归一化** | 没传/0 → 默认 10；超上限 → 截断到 100 |

```go
// dto/article.go —— 修复后
// 注意不要用 omitempty：它会把 0 当作「没传」而跳过校验。
Page     int `form:"page" binding:"min=0"`
PageSize int `form:"page_size" binding:"min=0"`
```

```go
// services/article_service.go —— 归一化全在这里
if query.Page < 1 { query.Page = defaultPage }              // 0/负数 → 1
if query.PageSize < 1 { query.PageSize = defaultPageSize }  // 0/负数 → 10
if query.PageSize > maxPageSize { query.PageSize = maxPageSize } // 超限 → 截断 100
```

修复后行为：`?page_size=99999` → 200 且 `page_size:100`；`?page_size=0` → 200 且 `page_size:10`；`?page=-1` → 400。

**为什么「截断」优于「报错」**
`page_size=99999` 是一个**一行 URL 就能发起的资源耗尽攻击**（数据库扫全表 + 分配巨大内存）。报 400 会打断正常用户（比如前端某个循环把 page_size 乘大了），截断则既保护了服务端又不影响体验。安全策略应该「默认安全」，而不是「要求调用方配合」。

**教训**
- **同一个规则不要写两处**。校验和归一化都涉及分页参数，必须明确谁负责什么，否则会出现「代码看起来有保护、实际是死代码」的假象——这比没有保护更危险。
- 用 `omitempty` 前先问：这个字段的零值有没有业务含义？有（如 `0` 表示「用默认值」）就不能用 `omitempty`。
- Go 无法区分「字段没传」和「字段传了零值」，这是零值设计的固有限制。需要区分时用指针 `*int`（`nil` 表示没传）。

---

## 10. GORM 级联保存误改关联表（Save 与 Create 的隐藏行为）

**现象（代码审查时预防性发现）**
更新文章的代码原本写 `tx.Save(article)`，其中 `article` 是从 `FindByID` 查出来的，`Author` 字段已被 `Preload("Author")` 填充了完整的 `User` 对象。

**根因**
GORM 的 `Create` / `Save` **默认会级联保存关联对象**（FullSaveAssociations 未开启时也会对 belongs-to 关联做 upsert）。这意味着：

- `Save(article)` 可能对 `users` 表发一条 UPDATE，把内存里的 `Author` 快照写回去；
- `Save` 还是**全字段更新**，会把 `likes`、`user_id`、`created_at` 一起写回。如果 service 层某天忘了保留这些值，数据就被清空了。

**解决**
创建时 `Omit` 关联字段，更新时用 `Select` 显式声明可编辑字段：

```go
// 创建：Tags 由 Association 统一写中间表，Author 是只读关联绝不能回写
tx.Omit("Tags", "Author").Create(article)

// 更新：只更新业务允许编辑的字段
tx.Model(article).Select("title", "content", "preview").Updates(article)
```

**教训**
- **`Save` 是危险 API**：它更新全部字段，把「哪些字段允许改」这个业务决策交给了调用方自觉。改用 `Select` 显式列出字段，让更新范围在代码里可见。
- `Preload` 出来的关联对象是**可写状态**，不是只读快照。ORM 无法区分「我查出来只是想展示」和「我要把它存回去」。
- 这也是「service 层用 DTO 而不是直接操作 model」的又一个理由：DTO 里根本没有 `Author` 字段，从结构上杜绝误写。

---

## 11. Gin 路由 `api.Use()` 的顺序陷阱

**现象（代码审查时预防性发现）**
原 router 写法：

```go
api := r.Group("/api")
api.GET("/exchangeRates", controllers.GetExchangeRates)  // 公开
api.Use(middleware.AuthMiddleware())                     // 之后注册的才鉴权
api.POST("/exchangeRates", controllers.CreateExchangeRate)
```

**根因**
Gin 的中间件按**注册顺序**生效，`Use` 只影响调用之后注册的路由。当前顺序碰巧是对的，但**极其脆弱**：任何人以后在 `api.GET` 那行和 `api.Use` 之间插入一行新路由，就会莫名其妙要求登录，而且报错是 401 而非编译错误，排查成本很高。

**解决**
拆成两个独立 Group，把意图写进代码结构：

```go
api := r.Group("/api")        // 公开路由
{ ... }

authed := api.Group("")       // 需登录路由
authed.Use(middleware.AuthMiddleware())
{ ... }
```

验证方法：启动日志里公开路由显示 `(3 handlers)`，鉴权路由显示 `(4 handlers)`——多出来的那个就是 `AuthMiddleware`。

**教训**
- 隐式的顺序依赖是 bug 温床。能用**结构**表达意图（两个 Group）就不要用**顺序**表达。
- 鉴权这种安全相关的配置，应该「默认关闭、显式开启」，而不是「默认开启、靠顺序隔离」。

---

## 12. Windows 终端中文编码导致测试数据损坏（非服务端 bug）

**现象**
用 `curl -d '{"title":"Go 并发入门", ...}'` 创建文章，接口返回和数据库里都是乱码：

```
476F20EFBFBDEFBFBDEFBFBDEFBFBDEFBFBDEFBFBDEFBFBDEFBFBD
```

**根因**
`EFBFBD` 是 **U+FFFD（Unicode 替换字符）**，说明数据在到达服务端时就已经是非法 UTF-8。

链路：Git Bash 在中文 Windows 下按 **GBK** 编码处理命令行字符串 → curl 发出 GBK 字节 → 服务端按 UTF-8 解析 JSON 失败 → Go 的 `encoding/json` 把非法字节**静默替换**为 U+FFFD（不报错）→ 存入数据库的就是替换字符。

**注意**：Go 的 JSON 解码器对非法 UTF-8 是**宽容**的（替换而非报错），所以接口返回 200，问题被掩盖。

**解决**
测试时把请求体写入 UTF-8 文件，用 `--data-binary @file` 传：

```bash
curl -X POST http://localhost:3000/api/articles \
  -H "Content-Type: application/json; charset=utf-8" \
  -H "Authorization: $TOKEN" \
  --data-binary @body.json
```

验证修复：接口返回中文正常，`HEX(title)` 不再是 `EFBFBD`。

**教训**
- **区分「测试环境问题」和「代码问题」**。先查数据落库后的真实字节（`HEX()` + `CHAR_LENGTH()` + `LENGTH()`），再判断是谁的问题，不要一看到乱码就改代码。
- `CHAR_LENGTH` 返回字符数、`LENGTH` 返回字节数，两者比值可以判断编码（UTF-8 中文 3 字节/字）。
- Go 的 `encoding/json` 对非法 UTF-8 静默替换，这个行为在生产环境意味着**客户端传脏数据时你不会收到任何错误**。如果需要严格校验，要用 `utf8.Valid()` 自行检查。

---

## 13. 点赞计数出现三个数据源导致不一致风险

**现象（设计阶段自查发现）**
最初实现点赞时，`articles.likes` 字段和 Redis 计数器被同时维护，加上 `likes` 表，形成了**三个**计数来源：

| 来源 | 用途 |
|------|------|
| `likes` 表 | 权威记录「谁赞了哪篇」 |
| `articles.likes` | 冗余计数字段 |
| Redis `article:like_count:{id}` | 缓存 |

三个来源必然产生不一致，且没有任何机制能保证它们同步。

**根因**
没有区分「权威数据」与「派生数据」。判断标准只有一条：**这份数据丢了能不能重建？**

- 「谁赞了哪篇」丢了就永久丢失 → 必须落 MySQL，且是权威源
- 「这篇文章有几个赞」丢了可以 `SELECT COUNT(*)` 重算 → 是派生数据，可以放缓存

把两类数据混在一起维护，就必然出现「以谁为准」的歧义。

**解决**
明确分层，每个数据源只有一个职责：

| 数据 | 存放 | 角色 | 丢了怎么办 |
|------|------|------|-----------|
| 谁赞了哪篇 | `likes` 表 | **权威** | 不可重建 |
| 点赞总数 | `articles.likes` | **冗余计数**（同事务更新） | 可从 `likes` 表 COUNT 重建 |
| 点赞总数 | Redis | **读缓存** | 从 `articles.likes` 重建 |

- **写路径**：`事务(插入记录 + likes+1)` → 成功后**删除** Redis key
- **读路径**：`GET Redis` → miss → 读 `articles.likes` → 回填 Redis

**教训**
- 设计缓存前先问：「这份数据丢了会怎样？」能重建的才放缓存，不能重建的必须落库。
- 多个数据源维护同一份信息时，必须明确**唯一权威源**，其他都是它的派生视图。
- 冗余计数字段（`articles.likes`）的价值是「读取无需 COUNT」，代价是「必须与权威表同事务更新」。

---

## 14. Cache-Aside 的「更新缓存」与「删除缓存」之争

**现象（设计决策）**
写点赞后，Redis 缓存应该 `SET` 成新值，还是 `DEL` 掉？

**根因分析**
「更新缓存」在并发下有永久不一致风险：

```
时刻 1: 请求 A 落库成功（计数 101），准备 SET count=101
时刻 2: 请求 B 落库成功（计数 102），准备 SET count=102
时刻 3: B 的 SET 先执行 → Redis = 102
时刻 4: A 的 SET 后执行 → Redis = 101   ← 缓存停留在旧值
```

此后 Redis 一直返回 101，而数据库是 102，且**没有任何机制会修正它**（直到 TTL 过期）。

「删除缓存」则没有顺序问题：无论谁先删，下次读都会从 `articles.likes`（已由事务保证正确）重建。

**解决**
```go
// 写路径：先落库，成功后删除缓存
err := s.likeRepo.CreateAndIncrement(like)
if err == nil {
    s.rdb.Del(key)   // 不是 Set
}
```

**代价**：删除后的第一次读会 miss，多一次数据库查询。但**正确性优先于性能**。

**配套的两个细节**
1. **缓存删除失败只记日志，不返回错误**。此时业务操作已成功落库，若因缓存故障返回 500，用户会看到「点赞失败」但实际已点上——更糟的体验。缓存是「尽力而为」的加速层。
2. **TTL 兜底**。即使删除失败，缓存也会在 5 分钟后自然过期，不会永久脏下去。这是「删除 + TTL」双重保险。

**教训**
- Cache-Aside 的标准写法是「先更新数据库，再删除缓存」，不是「更新缓存」。
- 缓存操作失败不应该让已经成功的业务变成失败——这是「缓存是加速层不是必需层」的具体体现。
- 面试常问「先删缓存还是先删库」：答案是**先写库再删缓存**，因为反过来的窗口更大（读请求可能在删除后、写库前回填旧值）。

---

## 15. 缓存穿透/击穿/雪崩的识别与应对

**现象（设计阶段预防）**
点赞计数缓存需要应对三类经典问题，但**不是每个都需要解**。

**三个问题的区别与应对**

| 问题 | 场景 | 本项目是否处理 | 方案 |
|------|------|--------------|------|
| **穿透** | 请求**不存在**的数据，缓存永远 miss，每次都打库 | ✅ 处理 | 缓存负数标记 `-1`，TTL 60s |
| **击穿** | 某个**热点 key 过期**瞬间，大量请求同时 miss | ❌ 不处理 | 已知解法（singleflight/互斥锁）但此处属过度设计 |
| **雪崩** | **大量 key 同时过期**，全部打库 | ✅ 处理 | TTL 加 0~60s 随机抖动 |

**穿透防护的实现**

```go
if errors.Is(dbErr, repositories.ErrNotFound) {
    // 把「不存在」也缓存起来，避免攻击者用不存在的 ID 反复打库
    s.rdb.Set(key, notFoundMark /* -1 */, 60*time.Second)
    return 0, ErrArticleNotFound
}
```

用 `-1` 而不是空字符串，因为 `Get(key).Int64()` 需要能解析成数字。正常计数 `>= 0`，`-1` 是明确的哨兵值。

**雪崩防护的实现**

```go
func likeCountTTL() time.Duration {
    // 5min + 0~60s 随机，避免同批写入的 key 在同一时刻集体失效
    return 5*time.Minute + time.Duration(rand.Int63n(int64(60*time.Second)))
}
```

**为什么不处理击穿**
点赞计数不是强一致要求，热点 key 过期瞬间多打几次库完全可以承受。引入 `singleflight` 或分布式锁会增加代码复杂度、引入新的故障点（锁超时、死锁），收益与成本不成正比。

**教训**
- **能识别问题不等于必须解决问题**。面试时主动说出「我知道击穿的解法，但这里不值得」比盲目堆技术更能体现工程判断力。
- 三个问题的记忆口诀：**穿透是数据不存在，击穿是单个 key 过期，雪崩是大量 key 同时过期**。
- 缓存问题优先用「低成本方案」：穿透用空值缓存、雪崩用 TTL 抖动，这两个几乎零成本；击穿才需要锁。

---

## 16. 点赞接口用 toggle 还是 RESTful 三件套

**现象（设计决策）**
架构文档最初设计的是 `POST /api/articles/:id/like` 做「点赞/取消点赞」的 toggle。实现时改为三件套。

**根因分析**
toggle 语义**非幂等**，最终状态取决于请求次数的奇偶性：

```
用户双击（或网络重试一次）：
第 1 次 POST → 点赞成功
第 2 次 POST → 取消点赞
结果：用户想点赞，实际没点上
```

这在以下场景必然出问题：
- 用户手抖双击
- 网络超时后客户端自动重试
- 前端防抖逻辑失效
- 移动端弱网下请求重复发送

**解决**
改为 RESTful 三件套，每个操作都是幂等的：

```
POST   /api/articles/:id/like   确保「已点赞」状态
DELETE /api/articles/:id/like   确保「未点赞」状态
GET    /api/articles/:id/like   查询当前状态
```

重复调用 `POST` 结果仍是「已点赞」，重复调用 `DELETE` 结果仍是「未点赞」，与请求次数无关。

**幂等的实现**
重复点赞时 `likes` 表的联合唯一索引返回 `ErrDuplicateKey`，service 把它当作**成功**处理（返回 `liked=true` 且不重复计数），而不是报 409。

```go
case errors.Is(err, repositories.ErrDuplicateKey):
    // 幂等成功，不重复计数
    // 注意：不让缓存失效——数据没变，没必要付一次 Redis 操作的代价
```

**教训**
- 涉及状态变更的接口优先设计成幂等。判断方法：**「这个请求重复执行 10 次，结果和第 1 次一样吗？」**
- 用 HTTP 语义说：幂等的状态设置用 `PUT`/`DELETE`，非幂等的动作创建用 `POST`。点赞虽然路由写 `POST`（因为路径是子资源），但语义上是「设置状态」。
- 幂等不代表「静默忽略错误」——重复点赞返回成功是**业务决策**（用户本来就想点赞），而不是无脑吞掉异常。

---

## 17. go-redis v6 的 redis.Nil 不是错误

**现象（易踩坑）**
缓存未命中时，`client.Get(key).Result()` 返回一个 error。新手容易把它当故障处理，导致缓存未命中直接返回 500。

**根因**
`redis.Nil` 是 go-redis 定义的**哨兵错误**，专门表示「key 不存在」。它是**正常业务状态**，不是故障：

```go
val, err := s.rdb.Get(key).Int64()
switch {
case err == nil:                  // 命中
case errors.Is(err, redis.Nil):   // 未命中（正常！）
default:                          // 真正的故障（连接失败、超时）
}
```

三种情况必须分开处理，因为应对方式完全不同：
- 命中 → 直接返回
- 未命中 → 回源数据库 + 回填缓存
- 故障 → **降级**直接读数据库，不因为缓存不可用而让功能不可用

**版本差异注意**
本项目用 `github.com/go-redis/redis` **v6**（`+incompatible`），方法签名不带 context：

```go
// v6
n, err := client.Incr(key).Result()

// v9（当前主流）
n, err := client.Incr(ctx, key).Result()
```

**教训**
- 缓存未命中是**预期路径**，不是异常路径。代码结构上应该和「命中」平级，而不是放在 `if err != nil { return 500 }` 里。
- 使用任何库前先查它的哨兵错误约定（`redis.Nil`、`gorm.ErrRecordNotFound`、`sql.ErrNoRows`），这些「表示正常状态的 error」必须特殊处理。
- 依赖版本要看 `go.mod`，不要凭记忆写 API。`+incompatible` 标记意味着该模块未遵循语义化导入版本（v2+ 需要在路径里带 `/v2`）。

---

## 18. 评论跨文章挂载漏洞（只校验父评论存在是不够的）

**现象（设计阶段自查发现）**
创建回复时如果只校验「父评论存在」，客户端可以伪造 `parent_id` 把回复挂到**另一篇文章**的评论下面：

```
文章 A 有评论 #1
文章 B 有评论 #2

POST /api/articles/A/comments  {"content":"...", "parent_id": 2}
→ 创建出一条 article_id=A, parent_id=2 的评论
```

**根因**
`parent_id` 完全由客户端提供，是不可信输入。只校验「这个 ID 在 comments 表里存在」，没有校验「它属于当前文章」。

**后果**
- 这条回复在文章 A 的列表中**永久不可见**（A 的顶级评论里没有 #2，按 `parent_id` 分组时挂不上去）
- 若有人按 `parent_id` 直接查询，会看到跨文章的脏数据
- 数据完整性被破坏，且没有任何报错提示

**解决**
三道校验缺一不可：

```go
parent, err := s.commentRepo.FindByID(*req.ParentID)

// 1. 父评论未被删除
if parent.DeletedAt.Valid { return nil, ErrCommentNotFound }

// 2. 父评论必须属于同一篇文章 ← 关键
if parent.ArticleID != articleID { return nil, ErrParentMismatch }

// 3. 父评论自身必须是顶级评论（禁止三级嵌套）
if parent.ParentID != nil { return nil, ErrNestedTooDeep }
```

**教训**
- **任何来自客户端的 ID 都要校验归属**。这和 IDOR（见 #12）是同一类问题的不同表现：IDOR 是「操作别人的资源」，这里是「引用别人的资源」。
- 校验顺序有讲究：先校验存在 → 再校验归属 → 最后校验业务规则。顺序错了会泄露信息（比如对不存在的 ID 返回「不属于该文章」）。
- 写这类嵌套资源时，问自己：**「这个外键指向的记录，一定属于当前上下文吗？」**

---

## 19. 两级评论结构：为什么限制深度

**背景**
评论支持回复，理论上可以无限嵌套（回复的回复的回复……）。

**三种方案对比**

| 方案 | 表设计 | 查询方式 | 展示 |
|------|--------|---------|------|
| **两级（楼中楼）** | `parent_id` 只能指向顶级评论 | 2 次查询（顶级 + `parent_id IN ?`） | 缩进 1 层 |
| 无限嵌套（树形） | `parent_id` 可指向任意评论 | 递归 CTE 或闭包表 | 缩进爆炸 |
| 平铺 | 无 `parent_id` | 1 次查询 | 无对话关系 |

**选两级的理由**

1. **查询复杂度**：两级只需两次查询，且都是简单 `WHERE`。无限嵌套要么用 MySQL 8 的递归 CTE（可读性差、性能不确定），要么用闭包表（`comment_closure(ancestor, descendant, depth)`，写入成本高）。
2. **展示限制**：移动端屏幕宽度不足以展示深层缩进。微博、知乎、B 站全部采用两级，不是技术做不到，是产品不需要。
3. **对话质量**：深层的「回复的回复」在真实讨论中很少见，用户更倾向于在楼内平铺对话。

**技术实现要点**

```go
// 拒绝三级：父评论自身必须是顶级评论
if parent.ParentID != nil {
    return nil, ErrNestedTooDeep
}
```

**注意**：拒绝而非「自动挂到祖父评论上」。静默修改用户意图是更糟的设计——用户以为回复了 A，实际挂到了 A 的父级下面。

**列表查询固定 3 次 SQL**

```go
1. COUNT 顶级评论总数（不含已删除）
2. 查一页顶级评论（含已删除，作为占位）
3. WHERE parent_id IN (?,?,...) 批量查这一页的所有回复
```

无论 10 条还是 10000 条评论，查询次数恒定。对比 N+1 写法（每条顶级评论查一次回复）是 12 次。

**分组用 map 而非双重循环**

```go
// ✅ O(n)：一次遍历建 map
grouped := map[uint][]CommentResponse{}
for _, r := range replies {
    grouped[*r.ParentID] = append(grouped[*r.ParentID], ...)
}
```

**教训**
- **产品形态决定技术方案**。技术上能做无限嵌套，不代表应该做——查询复杂度、展示限制、用户实际行为都是决策依据。
- 树形数据的查询优先考虑「批量查 + 内存组装」，而不是递归查库。数据库不擅长递归，应用层擅长。
- 面试如果被问「怎么设计评论系统」，先问「支持几层嵌套」，这决定了整个表设计。

---

## 20. 软删除的「占位」问题：列表与计数的作用域必须不同

**现象**
评论删除后，列表接口要显示「该评论已删除」的占位（维持对话完整），但「共 N 条评论」的数字不应该把已删除的算进去。

**根因**
GORM 的软删除（`gorm.Model` 的 `deleted_at`）默认会在所有查询中自动加 `WHERE deleted_at IS NULL`。这在一个场景下是对的（计数），在另一个场景下是错的（列表要占位）。

**解决**
两个查询刻意用不同作用域：

```go
// 计数：默认作用域，已删除不计入 total
r.db.Model(&models.Comment{}).
    Where("article_id = ? AND parent_id IS NULL", articleID).
    Count(&total)

// 列表：Unscoped，已删除的作为占位返回
r.db.Unscoped().
    Where("article_id = ? AND parent_id IS NULL", articleID).
    Find(&comments)
```

**实测结果**（删除顶级评论后）：

```json
{"list":[{"id":1,"content":"","deleted":true,"replies":[{...回复仍在...}]}],
 "total":0}
```

`total: 0` 但列表有 1 条——**这是设计意图，不是 bug**。我在 repository 里写了注释说明，避免后人误以为不一致而「修正」掉。

**另一个 Unscoped 的用途：删除幂等**

```go
// FindByID 用 Unscoped：能查到已删除的评论
if comment.DeletedAt.Valid {
    return nil   // 已删除 → 幂等成功
}
```

如果用默认作用域，已删除的评论查不到 → 返回 404 → 破坏幂等。

**教训**
- 软删除不是「加上 `deleted_at` 字段」就完事，要逐个查询审视：**这个场景需要看到已删除的数据吗？**
- 列表和计数的作用域不同是常见需求，但必须写注释说明，否则会被后人当 bug「修复」。
- `Unscoped()` 的调用点要集中且有明确理由。散落各处的 `Unscoped()` 是危险信号。

---

## 21. `*uint` 与 `uint`：零值语义的取舍

**现象**
`Comment.ParentID` 用 `*uint` 而不是 `uint`。

**根因分析**
顶级评论「没有父评论」，需要一个值来表示。两种选择：

```go
ParentID uint    // 用 0 表示「没有父评论」
ParentID *uint   // 用 nil 表示「没有父评论」
```

用 `uint` 的问题：
- `0` 是一个**合法但不存在**的 ID（MySQL 自增从 1 开始），语义模糊
- 查询要写 `parent_id = 0`，而 SQL 里「没有值」的标准表达是 `NULL`
- 无法区分「用户传了 `parent_id: 0`」（非法输入）和「用户没传 `parent_id`」（顶级评论）

用 `*uint` 的好处：
- `nil` 明确表示「没有」，与 SQL 的 `NULL` 语义一致
- JSON 反序列化时，没传字段 → `nil`，传了 `0` → `&0`，两者可区分
- 查询 `parent_id IS NULL` 是标准写法，也能正确用上索引

**代价**
- 取值要判空：`if r.ParentID != nil { grouped[*r.ParentID] = ... }`
- GORM 的 `Preload` 和关联查询需要额外注意

**JSON 序列化的效果**

```json
// 顶级评论
{"id":1, "parent_id": null}

// 回复
{"id":2, "parent_id": 1}
```

用 `uint` 的话顶级评论会输出 `"parent_id": 0`，前端要额外判断 0 是特殊值。

**教训**
- **能用类型系统表达的约束，就不要用哨兵值**。`nil` 表示「没有」是类型层面的保证，`0` 表示「没有」只是团队约定。
- Go 的零值设计让「未传」和「传了零值」无法区分，指针是标准解法（代价是判空）。
- 这个取舍和分页参数 `omitempty` 的坑（见 #9）是同一个根源：**Go 无法区分「不存在」和「零值」**。

---

## 22. 索引的最左前缀原则：一个联合索引不够用

**现象（代码审查时自查发现）**
最初只给评论表建了联合索引 `(article_id, parent_id)`，以为能同时服务两种查询。实际上查回复时用不上。

**根因**
联合索引 `(a, b)` 的 B+ 树按 `a` 排序，`a` 相同时按 `b` 排序。因此：

| 查询条件 | 能否用 `(a,b)` 索引 | 原因 |
|---------|-------------------|------|
| `WHERE a = ?` | ✅ | 匹配最左列 |
| `WHERE a = ? AND b = ?` | ✅ | 匹配两列 |
| `WHERE b = ?` | ❌ | **跳过最左列**，B+ 树无序 |

评论的两种查询：

```sql
-- 查顶级评论：能用联合索引
WHERE article_id = ? AND parent_id IS NULL

-- 查回复：跳过 article_id，用不上！
WHERE parent_id IN (?, ?, ?)
```

**解决**
`ParentID` 除联合索引外，再单独建一个索引：

```go
ParentID *uint `gorm:"index:idx_article_parent,priority:2;index"`
```

GORM 支持同一个字段挂多个索引定义，用 `;` 分隔。

**教训**
- **建联合索引前先列出所有查询，确认每个查询都能匹配最左前缀**。
- 联合索引的列顺序不是随便排的：把「所有查询都会用到的列」放最左，把「区分度高的列」放前面。
- 索引不是越多越好（写入要维护索引、占空间），但该有的不能少。这里两个索引分别服务两种查询，都是必要的。
- 面试问「为什么索引没生效」，第一反应应该是检查最左前缀。

---

## 23. Go 的 JSON 对非法 UTF-8 静默替换（测试数据损坏的真相）

**现象**
用 `curl -d '{"content":"中文"}'` 提交评论，数据库里存的是 `EFBFBD`（U+FFFD 替换字符）。

**根因**
Git Bash 在中文 Windows 下按 GBK 处理命令行字符串 → curl 发出 GBK 字节 → 服务端按 UTF-8 解析失败 → **Go 的 `encoding/json` 把非法字节静默替换为 U+FFFD，不返回错误** → 存入数据库的就是替换字符。

**关键点**：接口返回 200，没有任何报错，问题被完全掩盖。

**解决**
测试时把请求体写入 UTF-8 文件：

```bash
curl -X POST http://localhost:3000/api/articles/2/comments \
  -H "Content-Type: application/json; charset=utf-8" \
  --data-binary @body.json
```

**排查方法**
```sql
SELECT HEX(content), CHAR_LENGTH(content), LENGTH(content) FROM comments;
```

- `EFBFBD` 出现 → 数据已经是替换字符，损坏发生在入库前
- `CHAR_LENGTH` 是字符数，`LENGTH` 是字节数，UTF-8 中文应为 3 倍关系

**生产环境的隐患**
Go 的 `encoding/json` 对非法 UTF-8 是**宽容**的（替换而非报错）。这意味着客户端传脏数据时服务端**不会收到任何错误**，脏数据静默入库。

如果需要严格校验：
```go
if !utf8.ValidString(req.Content) {
    return nil, ErrInvalidEncoding
}
```

**教训**
- **区分「测试环境问题」和「代码问题」**。遇到乱码先查数据真实字节，再判断责任方。
- 库的「宽容」行为是双刃剑：开发时方便，生产时掩盖问题。关键路径上应显式校验。
- Windows 下的编码问题很常见，跨平台项目应统一用 UTF-8 文件或 API 工具（Postman/Insomnia）测试。

---

## 24. GORM 的 Preload 对 Scan 无效

**现象（实现收藏列表时发现）**
收藏列表需要「按收藏时间倒序」返回文章，所以 SQL 必须 JOIN `favorites` 和 `articles`，并带出 `favorites.created_at AS favorited_at`。用 `Table` + `Scan` 实现后，返回的文章**没有标签和作者**：

```json
{"id":2,"title":"like test","tags":[],"author_name":""}
```

**根因**
GORM 的 `Preload` 只在 `Find` / `First` / `Take` 这类「模型查询」方法上生效，对 `Scan`（原始结果映射）**完全无效**。

```go
// ✅ Preload 生效
db.Preload("Tags").Find(&articles)

// ❌ Preload 被忽略，Tags 永远是空
db.Table("favorites").Select("articles.*, favorites.created_at AS favorited_at").
    Preload("Tags").Scan(&rows)
```

原因：`Scan` 的设计目标是「把任意 SQL 结果映射到任意结构体」，GORM 不认为你查的是模型，所以不走关联加载流程。

**解决**
分两步：先 JOIN 拿到文章 ID 与收藏时间，再用 `id IN ?` 批量补关联。

```go
// 1. JOIN 查出一页文章（含 favorited_at）
articles, favoritedAt, total, _ := repo.ListByUser(userID, offset, limit)

// 2. 批量补标签与作者（Find + Preload，这次生效）
fullArticles, _ := articleRepo.FindByIDs(ids)
```

**注意：`WHERE id IN (?)` 不保证返回顺序**
MySQL 可能按主键顺序返回，也可能按索引扫描顺序。必须用 map 还原原始顺序：

```go
byID := make(map[uint]models.Article, len(fullArticles))
for _, a := range fullArticles { byID[a.ID] = a }

for i := range articles {
    full := byID[articles[i].ID]   // 按原始顺序取
    list = append(list, ...)
}
```

直接按下标对应会导致「按收藏时间倒序」这个核心语义失效。

**教训**
- 需要 JOIN 派生字段（如「收藏时间」）时，`Scan` 是必要的，但要接受「Preload 失效」的代价，手动补关联查询。
- **`IN` 查询的返回顺序不可依赖**，这是 SQL 的标准行为（没有 `ORDER BY` 就没有顺序保证）。任何「按 ID 批量查再按原顺序组装」的场景都要用 map。
- 两步查询的总次数是固定的（2 次），不会因为数据量增长而变成 N+1。

---

## 25. 「我的收藏」为什么用 `/users/me` 而不是 `/users/:id`

**现象（路径设计决策）**
收藏列表的路径有两种选择：

```
GET /api/users/:id/favorites
GET /api/users/me/favorites
```

**根因分析**
`:id` 是**客户端可控**的输入。用 `:id` 就必须额外校验：

```go
// ❌ 每个 handler 都要记得校验
func List(ctx *gin.Context) {
    id := ctx.Param("id")
    currentUserID := getCurrentUserID(ctx)
    if id != currentUserID {
        return 403
    }
    // ...
}
```

漏掉这个校验就是**越权**（IDOR，见 #12）——任何人改一下 URL 就能看别人的收藏。而收藏是私人数据，暴露它等于泄露用户兴趣偏好。

用 `me` 则从根本上消除这个面：

```go
// ✅ 客户端无从干预
func List(ctx *gin.Context) {
    username := ctx.GetString("username")   // 只能查自己
}
```

**解决**
用 `/users/me/favorites`。服务端从 token 里取身份，客户端**没有机会**指定查谁。

**这是「从设计上消除错误」而非「靠校验防止错误」的思路**。校验可能被遗漏、被后人改坏；而路径设计让越权在结构上不可能发生。

**同类做法**
- GitHub：`/user/repos`、`/user/starred`
- Twitter：`/1.1/account/settings`
- 几乎所有需要「当前用户」的 API

**教训**
- **能用结构消除的风险，不要用校验去防**。校验是运行时检查，会被漏写；结构是编译期/设计期的保证。
- 设计 API 时问自己：「这个参数如果被恶意填写，会造成什么后果？」如果答案是「能访问别人的数据」，考虑能否把它从 URL 里去掉。
- 注意 `/users/me` 与 `/users/:id` 的路由冲突：Gin 里静态段优先于参数段，`me` 会正确匹配。但如果将来加 `GET /users/:id`，要确认 `me` 不被当成 ID 解析。

---

## 26. 软删除的文章如何处理已存在的关联记录

**现象（设计决策）**
文章被作者删除后，别人对它的收藏/点赞记录还在数据库里。这些记录该怎么处理？

**三种方案**

| 方案 | 做法 | 问题 |
|------|------|------|
| 级联删除 | 删文章时同时删掉所有收藏/点赞 | 文章恢复后关联关系永久丢失 |
| 保留 + 查询时过滤 | JOIN 条件带 `articles.deleted_at IS NULL` | 无（本项目采用） |
| 不处理 | 关联记录照常返回 | 用户看到点进去 404 的死链接 |

**本项目的选择：保留记录 + 查询时过滤**

```go
r.db.Table("favorites").
    Joins("JOIN articles ON articles.id = favorites.article_id AND articles.deleted_at IS NULL").
    Where("favorites.user_id = ?", userID)
```

实测验证：
- 文章 3 被软删除后，`favorites` 表里 `(user_id=1, article_id=3)` 的记录**仍然存在**
- 收藏列表里**不再显示**文章 3

**为什么保留记录**
软删除的语义是「暂时隐藏，可能恢复」。如果级联删除收藏记录，文章一旦恢复，用户之前收藏的关系就永久丢失了——用户会困惑「我明明收藏过」。

**为什么在 JOIN 里过滤而不是在 WHERE 里**
```sql
-- ON 里：关联条件的一部分
JOIN articles ON articles.id = favorites.article_id AND articles.deleted_at IS NULL

-- WHERE 里：过滤条件
WHERE favorites.user_id = ? AND articles.deleted_at IS NULL
```
对 INNER JOIN 来说两者等价，但写在 `ON` 里语义更清晰：这是「我要关联到一篇未删除的文章」，而不是「关联完再筛掉」。将来若改成 LEFT JOIN，行为差异就体现出来了——`ON` 条件保留左表行，`WHERE` 条件会过滤掉。

**教训**
- 软删除的关联数据要区分「删除关系」和「隐藏关系」。多数场景应该隐藏而非删除。
- **JOIN 的 `ON` 与 `WHERE` 在 INNER JOIN 下等价，但在 LEFT JOIN 下语义完全不同**。写 JOIN 时想清楚「这个条件是关联条件还是过滤条件」。
- 设计软删除时，要同时想清楚所有引用它的地方怎么处理——这是软删除的主要成本。

---

## 27. 自关联多对多：为什么不用 GORM 的 many2many

**背景**
关注关系中，`follower_id` 和 `following_id` **都指向 users 表**——这是自关联。

**GORM 的 many2many 写法（不采用）**

```go
type User struct {
    Followings []User `gorm:"many2many:follows;"`
}
```

**三个问题**

1. **列名冲突**：GORM 生成的中间表两个外键列都叫 `user_id`，必须额外配置：
   ```go
   gorm:"many2many:follows;joinForeignKey:UserID;joinReferences:FollowID"
   ```
   配置复杂且容易写错。

2. **无法表达方向性**：`many2many` 表达的是「无序集合关系」。但关注是**有方向的**：
   ```
   alice 关注 bob  →  (follower=alice, following=bob)
   bob 关注 alice  →  (follower=bob, following=alice)
   ```
   这是**两条独立记录**，不是同一条关系的两个方向。用 `many2many` 表达会让人误以为是「对称关系」。

3. **无法携带属性**：关注时间、特别关注、消息免打扰等属性没地方放。虽然 GORM 支持 `SetupJoinTable` 自定义中间表模型，但配置更复杂。

**本项目的做法：显式中间表模型**

```go
type Follow struct {
    ID          uint
    FollowerID  uint  // 谁关注（主动方）
    FollowingID uint  // 关注谁（被动方）
    CreatedAt   time.Time
}
```

语义一目了然，且可以自由扩展属性。

**查询的对称性**

关注列表和粉丝列表的 SQL 完全对称，只有两列互换：

```sql
-- 我关注的人：JOIN 被关注者，过滤关注者
JOIN users ON users.id = follows.following_id
WHERE follows.follower_id = ?

-- 我的粉丝：JOIN 关注者，过滤被关注者
JOIN users ON users.id = follows.follower_id
WHERE follows.following_id = ?
```

抽成一个函数用参数控制：

```go
func (r *followRepository) listByDirection(joinCol, filterCol string, ...) 
```

**教训**
- **ORM 的便利性有边界**。自关联、需要携带属性的关联、有方向的关联，用显式中间表模型更清晰。
- 对称逻辑（两个方向、两种类型）抽成一个参数化函数，避免「改了一处忘了另一处」。
- 面试问「怎么设计关注关系」，能说出「不用 many2many 的三个理由」比只会写 `many2many` 更有深度。

---

## 28. 可选鉴权：公开接口如何兼顾登录态

**问题**
用户主页是公开数据（未登录也能看），但登录后应该额外返回「我是否已关注他」。

**三种方案**

| 方案 | 做法 | 问题 |
|------|------|------|
| 全部要求登录 | 用 `AuthMiddleware` | 未登录看不到主页，产品体验差 |
| 两个接口 | `/users/:id` 和 `/users/:id/with-relation` | 接口冗余，客户端要判断调哪个 |
| **可选鉴权** | 有 token 就解析，没有也放行 | 无（本项目采用） |

**实现**

```go
func OptionalAuthMiddleware() gin.HandlerFunc {
    return func(ctx *gin.Context) {
        token := ctx.GetHeader("Authorization")
        if token == "" {
            ctx.Next()          // 没 token，放行
            return
        }

        username, err := utils.ParseJWT(token, ...)
        if err != nil {
            ctx.Next()          // token 无效，也放行（当作未登录）
            return
        }

        ctx.Set(usernameKey, username)
        ctx.Next()
    }
}
```

**与 `AuthMiddleware` 的唯一区别：token 无效时不 `Abort`。**

**为什么这个区别重要**

```
场景：用户 token 过期了，正在浏览别人主页

AuthMiddleware：        → 401，主页打不开
OptionalAuthMiddleware：→ 200，主页能看，只是 is_following 恒为 false
```

**公开内容的访问不应该因为「附带凭证过期」而被阻断。** 用户只是随便看看，不该被强制跳转登录页。

**实测验证**

| 请求 | 结果 |
|------|------|
| `GET /users/2`（无 token） | 200，`is_following: false` |
| `GET /users/2`（有效 token，已关注） | 200，`is_following: true` |
| `GET /users/2`（**无效 token**） | **200**，`is_following: false` |
| `POST /users/2/follow`（无效 token） | **401** |

**安全注意**
`OptionalAuth` **只能用于公开数据接口**。任何需要「确认身份才能操作」的接口必须用 `AuthMiddleware`——用错就是越权漏洞。

**教训**
- 「是否登录」和「是否允许访问」是两个独立的问题。多数 API 把它们混在一起，导致「token 过期 → 什么都看不了」。
- 新增中间件时，必须明确它的适用范围并写在注释里。`OptionalAuth` 被误用到写接口上是严重的安全问题。
- 未登录的表达用空字符串而非 `nil`/`*User`，让 controller 保持极简（service 内部判断）。

---

## 29. 业务规则校验为什么必须在服务端

**现象**
「不能关注自己」这条规则，前端可以给按钮加 `disabled`，但服务端仍必须校验。

**根因**
前端校验是**体验优化**，不是**数据保护**。客户端可以绕过一切前端校验：

```bash
# alice 的 ID 是 1，直接发请求关注自己
curl -X POST /api/users/1/follow -H "Authorization: <alice的token>"
```

**后果**
- 粉丝数可以被自己刷——这是**数据污染**，不是安全问题但同样严重
- 社交产品的粉丝数是公开指标，能被自己刷就失去意义

**解决**

```go
if me.ID == targetID {
    return nil, ErrCannotFollowSelf
}
```

**同类规则**

| 规则 | 为什么服务端必须校验 |
|------|-------------------|
| 不能关注自己 | 否则粉丝数可自刷 |
| 只能改自己的文章 | 否则越权（IDOR） |
| 评论只能两级 | 否则数据深度失控 |
| 分页大小上限 | 否则资源耗尽攻击 |
| 父评论必须同文章 | 否则跨文章脏数据 |

**校验顺序的技巧**

```go
// 先查自己（内存比较，不查库）
if me.ID == targetID { return ... }

// 再查目标用户（需要查库）
if _, err := s.userRepo.FindByID(targetID); err != nil { ... }
```

把不需要数据库的校验放前面，能省一次查询。这类优化成本为零，但需要养成习惯。

**教训**
- **前端校验永远只是 UX，不是安全边界**。所有约束都必须在服务端重新校验。
- 校验顺序按「成本从低到高」排列：内存判断 → 单次查询 → 多次查询 → 写操作。
- 面试问「前后端都校验是不是重复劳动」，答：「前端是体验，后端是保证。前端能给出即时反馈，后端能防止绕过。两者目的不同，不是重复。」

---

## 30. 返回 400 还是 403：语义区分

**问题**
「不能关注自己」应该返回 400 还是 403？

**答案：400。**

| 状态码 | 含义 | 例子 |
|--------|------|------|
| **400 Bad Request** | 请求本身不合法 | 关注自己、分页参数为负、父评论跨文章 |
| **403 Forbidden** | 身份已确认，但无权限 | 改别人的文章、删别人的评论 |
| 401 Unauthorized | 未认证（没登录/token 无效） | 未带 token 访问需鉴权接口 |
| 404 Not Found | 资源不存在 | 文章/评论/用户不存在 |

**判断方法**

问自己：**「换个身份做同样的请求，能成功吗？」**

- 改别人的文章 → 换成文章作者就能成功 → **403**（权限问题）
- 关注自己 → 换任何身份都不行（永远是自己关注自己）→ **400**（请求不合法）

**本项目的实际映射**

```go
// 403：身份不够
case errors.Is(err, services.ErrForbidden):
    ctx.JSON(http.StatusForbidden, ...)      // 改别人的文章/评论

// 400：请求不合法
case errors.Is(err, services.ErrCannotFollowSelf):
    ctx.JSON(http.StatusBadRequest, ...)     // 关注自己
case errors.Is(err, services.ErrParentMismatch):
    ctx.JSON(http.StatusBadRequest, ...)     // 父评论不属于该文章
case errors.Is(err, services.ErrNestedTooDeep):
    ctx.JSON(http.StatusBadRequest, ...)     // 三级嵌套
```

**一个容易搞错的：父评论跨文章**
- 用 404 的话，客户端会以为「评论被删了」
- 用 403 的话，客户端会以为「我没权限」
- 用 400 才对：**父评论存在，但你给的参数组合不合法**

**教训**
- 状态码是 API 契约的一部分，客户端会据此做不同处理（403 提示「无权限」，401 跳登录页，400 显示错误信息）。
- 用错状态码会让客户端逻辑变复杂——比如全部返回 500，客户端就只能弹「未知错误」。
- 面试问「401 和 403 的区别」，这是标准答案：401 是「你是谁我不知道」，403 是「我知道你是谁，但你不能做这个」。

**现象（设计决策）**
文章被作者删除后，别人对它的收藏/点赞记录还在数据库里。这些记录该怎么处理？

**三种方案**

| 方案 | 做法 | 问题 |
|------|------|------|
| 级联删除 | 删文章时同时删掉所有收藏/点赞 | 文章恢复后关联关系永久丢失 |
| 保留 + 查询时过滤 | JOIN 条件带 `articles.deleted_at IS NULL` | 无（本项目采用） |
| 不处理 | 关联记录照常返回 | 用户看到点进去 404 的死链接 |

**本项目的选择：保留记录 + 查询时过滤**

```go
r.db.Table("favorites").
    Joins("JOIN articles ON articles.id = favorites.article_id AND articles.deleted_at IS NULL").
    Where("favorites.user_id = ?", userID)
```

实测验证：
- 文章 3 被软删除后，`favorites` 表里 `(user_id=1, article_id=3)` 的记录**仍然存在**
- 收藏列表里**不再显示**文章 3

**为什么保留记录**
软删除的语义是「暂时隐藏，可能恢复」。如果级联删除收藏记录，文章一旦恢复，用户之前收藏的关系就永久丢失了——用户会困惑「我明明收藏过」。

**为什么在 JOIN 里过滤而不是在 WHERE 里**
```sql
-- ON 里：关联条件的一部分
JOIN articles ON articles.id = favorites.article_id AND articles.deleted_at IS NULL

-- WHERE 里：过滤条件
WHERE favorites.user_id = ? AND articles.deleted_at IS NULL
```
对 INNER JOIN 来说两者等价，但写在 `ON` 里语义更清晰：这是「我要关联到一篇未删除的文章」，而不是「关联完再筛掉」。将来若改成 LEFT JOIN，行为差异就体现出来了——`ON` 条件保留左表行，`WHERE` 条件会过滤掉。

**教训**
- 软删除的关联数据要区分「删除关系」和「隐藏关系」。多数场景应该隐藏而非删除。
- **JOIN 的 `ON` 与 `WHERE` 在 INNER JOIN 下等价，但在 LEFT JOIN 下语义完全不同**。写 JOIN 时想清楚「这个条件是关联条件还是过滤条件」。
- 设计软删除时，要同时想清楚所有引用它的地方怎么处理——这是软删除的主要成本。

**现象**
用 `curl -d '{"content":"中文"}'` 提交评论，数据库里存的是 `EFBFBD`（U+FFFD 替换字符）。

**根因**
Git Bash 在中文 Windows 下按 GBK 处理命令行字符串 → curl 发出 GBK 字节 → 服务端按 UTF-8 解析失败 → **Go 的 `encoding/json` 把非法字节静默替换为 U+FFFD，不返回错误** → 存入数据库的就是替换字符。

**关键点**：接口返回 200，没有任何报错，问题被完全掩盖。

**解决**
测试时把请求体写入 UTF-8 文件：

```bash
curl -X POST http://localhost:3000/api/articles/2/comments \
  -H "Content-Type: application/json; charset=utf-8" \
  --data-binary @body.json
```

**排查方法**
```sql
SELECT HEX(content), CHAR_LENGTH(content), LENGTH(content) FROM comments;
```

- `EFBFBD` 出现 → 数据已经是替换字符，损坏发生在入库前
- `CHAR_LENGTH` 是字符数，`LENGTH` 是字节数，UTF-8 中文应为 3 倍关系

**生产环境的隐患**
Go 的 `encoding/json` 对非法 UTF-8 是**宽容**的（替换而非报错）。这意味着客户端传脏数据时服务端**不会收到任何错误**，脏数据静默入库。

如果需要严格校验：
```go
if !utf8.ValidString(req.Content) {
    return nil, ErrInvalidEncoding
}
```

**教训**
- **区分「测试环境问题」和「代码问题」**。遇到乱码先查数据真实字节，再判断责任方。
- 库的「宽容」行为是双刃剑：开发时方便，生产时掩盖问题。关键路径上应显式校验。
- Windows 下的编码问题很常见，跨平台项目应统一用 UTF-8 文件或 API 工具（Postman/Insomnia）测试。

**现象（易踩坑）**
缓存未命中时，`client.Get(key).Result()` 返回一个 error。新手容易把它当故障处理，导致缓存未命中直接返回 500。

**根因**
`redis.Nil` 是 go-redis 定义的**哨兵错误**，专门表示「key 不存在」。它是**正常业务状态**，不是故障：

```go
val, err := s.rdb.Get(key).Int64()
switch {
case err == nil:                  // 命中
case errors.Is(err, redis.Nil):   // 未命中（正常！）
default:                          // 真正的故障（连接失败、超时）
}
```

三种情况必须分开处理，因为应对方式完全不同：
- 命中 → 直接返回
- 未命中 → 回源数据库 + 回填缓存
- 故障 → **降级**直接读数据库，不因为缓存不可用而让功能不可用

**版本差异注意**
本项目用 `github.com/go-redis/redis` **v6**（`+incompatible`），方法签名不带 context：

```go
// v6
n, err := client.Incr(key).Result()

// v9（当前主流）
n, err := client.Incr(ctx, key).Result()
```

**教训**
- 缓存未命中是**预期路径**，不是异常路径。代码结构上应该和「命中」平级，而不是放在 `if err != nil { return 500 }` 里。
- 使用任何库前先查它的哨兵错误约定（`redis.Nil`、`gorm.ErrRecordNotFound`、`sql.ErrNoRows`），这些「表示正常状态的 error」必须特殊处理。
- 依赖版本要看 `go.mod`，不要凭记忆写 API。`+incompatible` 标记意味着该模块未遵循语义化导入版本（v2+ 需要在路径里带 `/v2`）。

**现象**
用 `curl -d '{"title":"Go 并发入门", ...}'` 创建文章，接口返回和数据库里都是乱码：

```
476F20EFBFBDEFBFBDEFBFBDEFBFBDEFBFBDEFBFBDEFBFBDEFBFBD
```

**根因**
`EFBFBD` 是 **U+FFFD（Unicode 替换字符）**，说明数据在到达服务端时就已经是非法 UTF-8。

链路：Git Bash 在中文 Windows 下按 **GBK** 编码处理命令行字符串 → curl 发出 GBK 字节 → 服务端按 UTF-8 解析 JSON 失败 → Go 的 `encoding/json` 把非法字节**静默替换**为 U+FFFD（不报错）→ 存入数据库的就是替换字符。

**注意**：Go 的 JSON 解码器对非法 UTF-8 是**宽容**的（替换而非报错），所以接口返回 200，问题被掩盖。

**解决**
测试时把请求体写入 UTF-8 文件，用 `--data-binary @file` 传：

```bash
curl -X POST http://localhost:3000/api/articles \
  -H "Content-Type: application/json; charset=utf-8" \
  -H "Authorization: $TOKEN" \
  --data-binary @body.json
```

验证修复：接口返回中文正常，`HEX(title)` 不再是 `EFBFBD`。

**教训**
- **区分「测试环境问题」和「代码问题」**。先查数据落库后的真实字节（`HEX()` + `CHAR_LENGTH()` + `LENGTH()`），再判断是谁的问题，不要一看到乱码就改代码。
- `CHAR_LENGTH` 返回字符数、`LENGTH` 返回字节数，两者比值可以判断编码（UTF-8 中文 3 字节/字）。
- Go 的 `encoding/json` 对非法 UTF-8 静默替换，这个行为在生产环境意味着**客户端传脏数据时你不会收到任何错误**。如果需要严格校验，要用 `utf8.Valid()` 自行检查。

---

## 31. float64 存汇率导致精度丢失

**现象（设计阶段识别）**
原实现 `Rate float64`，用 `float64` 存储汇率并参与金额换算。

**根因**
`float64` 是 IEEE 754 二进制浮点，只能精确表示分母为 2 的幂的分数。`0.1` 这类十进制小数在二进制中是无限循环，存储时就被截断：

```go
0.1 + 0.2 == 0.30000000000000004   // true
```

金额换算会累积这类误差。演示时差异看不出来，但这是金融系统的经典事故源。

**更隐蔽的问题：精度在 JSON 解析阶段就丢了**

```go
type Req struct {
    Rate float64 `json:"rate"`   // {"rate": 6.6719}
}
```

`encoding/json` 解析 JSON 数字时**默认用 float64**，所以哪怕后续转成 `decimal`，精度已经在解析那一刻丢失了。

**解决：三层都绕开 float**

1. **DTO 用 string 接收**
   ```go
   type CreateExchangeRateRequest struct {
       Rate string `json:"rate" binding:"required"`
   }
   ```
   客户端传 `"rate": "6.6719"`（字符串），JSON 解析不碰 float。

2. **解析用 `decimal.NewFromString`**
   ```go
   rate, err := decimal.NewFromString(req.Rate)   // 不是 strconv.ParseFloat
   ```

3. **模型用 `DECIMAL(20,8)`**
   ```go
   Rate decimal.Decimal `gorm:"type:decimal(20,8);not null"`
   ```
   必须显式声明类型——`decimal.Decimal` 是自定义类型，GORM 无法推断 SQL 类型（参考 #8 的 longtext 坑）。

**外部数据源同理**

frankfurter 返回的 `rates` 是 JSON 数字：

```json
{"rates": {"CNY": 6.6719}}
```

如果结构体写 `map[string]float64`，精度在解析时丢失。用 `map[string]json.RawMessage` 拿原始字节：

```go
type frankfurterResponse struct {
    Rates map[string]json.RawMessage `json:"rates"`
}
```

再交给 `decimal.NewFromString(string(raw))`。

**实测结果**

```
入库：7.84600000（精确）
换算：100 × 6.6719 = 667.19（精确，无 667.1900000000001）
```

**教训**
- **金额、汇率、任何涉及钱的计算，绝不用 float/double**。用 DECIMAL 类型 + decimal 库，或整数存最小单位（分）。
- 精度问题要**从输入边界就开始防**：JSON 解析阶段用 float64 接收，后面再用 decimal 也救不回来。
- 金融 API 的惯例是**用字符串传数值**（Stripe、支付宝都是这样），这不是过度设计。
- 面试问「为什么金额不能用 float」，答：「float64 是二进制浮点，无法精确表示 0.1 这类十进制小数，`0.1+0.2 != 0.3`，金额会累积误差。标准做法是 DECIMAL 或整数存最小单位。」

---

## 32. 定时拉取任务：外部依赖必须放在写入侧

**背景**
汇率数据来自外部 API。有两种接法：

```
❌ 读取侧（同步）：
GET /convert → 实时调外部 API → 返回

✅ 写入侧（异步）：
定时任务 → 外部 API → MySQL → Redis → 客户端查询
```

**读取侧同步调用的三个问题**

| 问题 | 后果 |
|------|------|
| 外部 API 挂了 | 我们的换算接口直接 500 |
| 外部 API 慢 | 用户请求被拖慢，可能超时 |
| 外部 API 有配额 | 每个用户请求都消耗一次配额，很快用光 |

**写入侧异步拉取的优势**

| 场景 | 行为 |
|------|------|
| 外部 API 挂了 | 拉取失败只记日志，数据库保留上次数据，用户照常查询 |
| 外部 API 慢 | 只影响后台任务，用户请求不受影响 |
| 有配额限制 | 每小时只调 1 次，远低于限额 |

**这是真实后端系统的典型架构**：外部依赖在写入侧（异步、可重试、可降级），不在读取侧（同步、阻塞、放大故障）。

**实现要点**

```go
func (f *RateFetcher) Start() {
    go func() {
        f.FetchOnce()                      // 启动时立刻拉一次

        ticker := time.NewTicker(f.interval)
        defer ticker.Stop()
        for range ticker.C { f.FetchOnce() }
    }()
}

func (f *RateFetcher) FetchOnce() {
    rates, date, err := f.fetch()
    if err != nil {
        log.Printf("[warn] fetch failed: %v", err)
        return                          // ← 只记日志，不 panic、不 log.Fatal
    }
    // ...
}
```

**四个关键点**

1. **启动时立即拉一次**：只靠 ticker 的话，服务启动后要等一个周期才有数据，演示时表是空的。
2. **用 `time.Ticker` 而非 `time.Sleep`**：Sleep 会让间隔随单次执行耗时漂移。
3. **任何错误只记日志**：外部依赖的故障必须被隔离，不能让主服务崩溃。
4. **HTTP 超时必设**：`http.Client{Timeout: 30s}`。不设超时的 `http.Get` 在对方无响应时会永久阻塞 goroutine。

**教训**
- **外部依赖的位置决定了系统的可用性上限**。放在读取侧，第三方一挂你就挂；放在写入侧，第三方挂了只是数据不新鲜。
- 定时任务的第一原则是「失败不能影响主服务」，第二原则是「失败要能自动重试」（下一轮 tick 就是重试）。
- 面试问「怎么设计第三方 API 集成」，答：「异步拉取落库，查询走本地库 + 缓存，外部依赖故障不影响读取侧可用性。」

---

## 33. 定时任务的幂等：唯一索引去重

**现象（设计阶段识别）**
定时任务每小时拉取一次，但外部数据**每天只更新一次**。如果不去重：

```
09:00 拉取 → 插入 29 条
10:00 拉取 → 又插入 29 条（数据完全相同）
...
一天下来 → 696 条重复记录
```

**根因**
没有「同一天同一币种对只应有一条记录」的约束。

**关键陷阱：Date 字段的语义**

```go
// ❌ 存拉取时刻
record.Date = time.Now()
// 每次拉取的秒数都不同，唯一索引永不冲突，去重失效

// ✅ 存汇率生效日（外部返回的日期）
record.Date = date    // "2026-11-13" 解析出的日期
```

这是最容易踩的坑：**用唯一索引去重的前提是「重复数据的主键列完全相同」**。如果 Date 存的是拉取时刻，每次都不相同，唯一索引形同虚设。

**解决**

```go
// 联合唯一索引
FromCurrency string    `gorm:"uniqueIndex:uk_pair_date,priority:1"`
ToCurrency   string    `gorm:"uniqueIndex:uk_pair_date,priority:2"`
Date         time.Time `gorm:"uniqueIndex:uk_pair_date,priority:3"`
```

插入时捕获冲突，计入跳过：

```go
if err := f.repo.Create(&record); err != nil {
    if errors.Is(err, gorm.ErrDuplicatedKey) {
        skipped++          // 正常情况，不是错误
        continue
    }
    log.Printf("[warn] save failed: %v", err)
    continue
}
inserted++
```

**实测结果**

```
首次启动：29 new, 0 skipped
重启后：  0 new, 29 skipped   ← 总数仍是 30（29 自动 + 1 手工）
```

**教训**
- **用唯一索引做幂等，前提是重复数据的所有索引列值完全相同**。时间戳类字段要仔细想清楚语义：是「事件发生时间」还是「数据生效时间」。
- 捕获 `ErrDuplicatedKey` 后计入「跳过」而非「错误」——这是**预期行为**，不该污染错误日志。
- 唯一索引同时服务查询（最左前缀 + 第三列有序），一个索引解决两个问题。

---

## 34. 内部错误码与 HTTP 状态码的双轨设计

**背景**
本项目响应体形如 `{code, message, data}`，其中 `code` 与 HTTP 状态码并存。

**为什么不只用 HTTP 状态码**
HTTP 状态码只有约 60 个且语义固定，业务错误有几百种。例如「用户名已存在」和「邮箱已存在」都是 409，客户端无法区分。

**为什么不只用内部 code**
HTTP 状态码是基础设施层面的通用约定，代理、网关、监控、浏览器都依赖它。全部返回 200 + 内部 code 会让这些工具失效（比如 CDN 不会缓存 500，但会缓存 200）。

**双轨设计**

| 层 | 职责 | 例子 |
|----|------|------|
| HTTP 状态码 | 传输/语义层面的粗粒度分类 | 400 / 401 / 403 / 404 / 409 / 500 |
| 内部 code | 业务层面的精确区分 | 40000 参数错误、40900 用户名已存在 |

**约定：code 前三位对齐 HTTP 状态码**

```go
CodeOK           = 0
CodeBadRequest   = 40000
CodeUnauthorized = 40100
CodeForbidden    = 40300
CodeNotFound     = 40400
CodeConflict     = 40900
CodeInternal     = 50000
```

后两位留给同类错误细分（如 `40901` 用户名已存在、`40902` 邮箱已存在）。

**客户端的两级处理**

```javascript
if (!response.ok) {              // 粗粒度：先看 HTTP 状态
    if (status === 401) redirectToLogin()
    else showError(body.message) // 细粒度：再看 message 或 code
}
```

**教训**
- **HTTP 状态码表达传输层语义，内部 code 表达业务语义**，两者不冲突而是互补。
- code 前三位对齐 HTTP 状态是常见约定，让排查时一眼能定位类别。
- 面试问「为什么还要自定义 code」，答：「HTTP 状态码语义固定且数量有限，业务错误需要更细的区分；而且前端可以按 code 做精确分支，比如 40900 提示『换个用户名』，40901 提示『换个邮箱』。」

---

## 35. mock 不忠实于真实实现，测试就成了自欺欺人

**现象**
评论服务的 `TestList_SoftDeletedPlaceholder` 首次运行失败：

```
Error: Should NOT be empty, but was
Messages: 作者信息应保留，供前端渲染占位

expected: 0
actual  : 1
Messages: total 不应包含已删除的评论
```

**根因：两个问题都在 mock，不在生产代码**

1. **`AuthorName` 为空**：mock 的 `ListTopLevel` 没有模拟真实实现的 `Preload("Author")`，所以 `comment.Author.Username` 是空字符串。
2. **`total` 算成了 1**：mock 用同一个循环同时产出列表和计数，但真实实现里这两个**刻意用了不同的查询作用域**：

```go
// 真实 repository
r.db.Unscoped().Where(...).Find(&comments)        // 列表：含已删除（占位）
r.db.Model(&Comment{}).Where(...).Count(&total)   // 计数：不含已删除
```

**解决**
让 mock 如实模拟这两个行为：

```go
for _, comment := range m.comments {
    if comment.ArticleID != articleID || comment.ParentID != nil {
        continue
    }
    // 列表包含已删除的（Unscoped 语义），并填充作者（Preload 语义）
    result = append(result, *m.withAuthor(comment))
    // 计数排除已删除的（默认作用域语义）
    if !comment.DeletedAt.Valid {
        total++
    }
}
```

**教训**
- **mock 的价值取决于它有多接近真实实现**。mock 写得太随意，测试通过只能证明「mock 和被测代码自洽」，证明不了真实系统正确。
- 写 mock 时逐个对照真实实现的每个行为：查询作用域、关联加载、错误翻译、排序、分页。少模拟一个，就少测一个。
- **测试失败时先怀疑 mock**。如果生产代码逻辑明显正确而测试失败，很可能是 mock 没模拟到位——这时候修 mock 而不是改生产代码。

---

## 36. 测试数据的选择会决定测试是否有意义

**现象**
`TestArticleRepo_List_KeywordSearch` 失败：

```
expected: 1
actual  : 2
```

搜 `"Go"` 时返回了 2 篇文章，但预期只有 1 篇。

**根因**
测试数据里有一篇文章内容是 `"Python 的 goroutine 替代方案"`。而 `LIKE '%Go%'` 会匹配 `goroutine` 里的 `go`（MySQL 的 `utf8mb4_unicode_ci` 排序规则**不区分大小写**）。

**这不是 bug**，`LIKE '%kw%'` 的行为就是子串匹配 + 大小写不敏感。是我的测试数据选得不好。

**解决**
改用互不包含的关键词，并分别覆盖标题与内容：

```go
// 关键词 "Golang" 只出现在第一篇标题
// 关键词 "Python" 只出现在第二篇
// 关键词 "索引" 只出现在第三篇的内容（标题没有）
```

**另一类同类问题：排序测试的顺序设计**

收藏列表测试要验证「按收藏时间排序而非发布时间」。如果发布顺序和收藏顺序一致，两种实现的结果相同——测试就白做了。所以必须刻意构造**相反的顺序**：

```go
article1 := seedArticle(...)          // 早发布
time.Sleep(1100 * time.Millisecond)
article2 := seedArticle(...)          // 晚发布

repo.Create(alice.ID, article2.ID)    // 先收藏晚发布的
time.Sleep(1100 * time.Millisecond)
repo.Create(alice.ID, article1.ID)    // 后收藏早发布的

// 断言：后收藏的（article1）排前面
assert.Equal(t, article1.ID, articles[0].ID)
```

**教训**
- **测试数据要让「正确实现」和「错误实现」产生不同结果**。如果两者结果相同，测试就没有区分能力。
- 写搜索测试前先想清楚 `LIKE` 的行为：子串匹配、大小写敏感性、通配符转义。关键词之间不能互相包含。
- 涉及时间排序的测试，用 `time.Sleep` 确保时间戳明确不同（MySQL `datetime(3)` 精度到毫秒）。代价是慢，但换来确定性。
- 测试失败时先问：**是代码错了，还是测试数据设计得不对？** 后者更常见。

---

## 37. DECIMAL 会规范化尾随零，测试要用数值比较

**现象**
`TestExchangeRateRepo_FindLatest_DifferentPairs` 失败：

```
expected: "160.0"
actual  : "160"
```

存入 `"160.0"`，读出来是 `"160"`。

**根因**
`DECIMAL(20,8)` 和 `decimal.Decimal` 都按**数值**存储与表示，尾随零没有意义：

- MySQL 存 `160.0` 到 `DECIMAL(20,8)` → 实际存 `160.00000000`
- `decimal.Decimal` 读出来后 `String()` → `"160"`（最简形式）

**这不是 bug，是正确的十进制语义**。`160.0` 和 `160` 在数值上相等。

**解决**
测试断言改用数值比较：

```go
// ❌ 字符串比较：受格式化影响
assert.Equal(t, "160.0", rate.Rate.String())

// ✅ 数值比较：这才是正确性标准
assert.True(t, rate.Rate.Equal(decimal.RequireFromString("160.0")))
```

**教训**
- **测试 `decimal` 永远用 `Equal()` 而非字符串比较**。字符串表示受格式化规则影响，数值才是本质。
- 同理适用于任何「有等价表示」的类型：时间（时区）、URL（尾斜杠）、路径（分隔符）。断言这些类型时想清楚「相等」的定义是什么。
- 这个失败反而验证了设计正确：如果 `DECIMAL` 不规范化，说明它存的是字符串而不是数值。

---

## 38. Go 的常量折叠让浮点精度演示失效

**现象**
想写一个测试演示「`float64` 无法精确表示 `0.1 + 0.2`」：

```go
floatResult := 0.1 + 0.2
assert.NotEqual(t, 0.3, floatResult)   // ❌ 断言失败
```

断言失败说明 `floatResult` **等于** `0.3`。

**根因**
Go 的**常量表达式在编译期用任意精度计算**。`0.1 + 0.2` 两个都是无类型常量，编译器直接用高精度算得精确的 `0.3`，再赋给变量。所以根本走不到运行时的 `float64` 运算。

**解决**
必须用**变量**强制运行时计算：

```go
a, b := 0.1, 0.2      // 变量 → 类型确定为 float64
floatResult := a + b  // 运行时 float64 加法 → 0.30000000000000004
assert.NotEqual(t, 0.3, floatResult)          // ✅ 现在通过
assert.InDelta(t, 0.3, floatResult, 1e-15)    // 误差极小但存在
```

**教训**
- Go 的常量有「无类型」阶段，编译期用任意精度。**想演示浮点问题必须用变量**。
- 同理，`const x = 1 << 62` 这类大数常量在编译期不会溢出，但赋给 `int32` 变量时会。
- 这个知识点在面试里可以主动提：「Go 的常量是无类型的，编译期用高精度计算，所以 `0.1+0.2 == 0.3` 在常量层面成立，只有变量才暴露浮点误差。」

---

## 39. GORM 关联推断错误导致外键指向错误的表

**现象**
新增「楼内互评」功能，给 `Comment` 加了一个回复关联后，发表回复返回 500：

```
[error] unhandled: violates foreign key constraint
```

**根因**
模型原本这样写：

```go
ReplyToID *uint    `gorm:"index"`
ReplyTo   *User    `gorm:"foreignKey:ReplyToID" json:"-"`
```

GORM 按**字段类型**推断关联目标：`ReplyTo` 是 `*User`，于是建出：

```sql
CONSTRAINT fk_comments_reply_to FOREIGN KEY (reply_to_id) REFERENCES users(id)
```

但 `reply_to_id` 存的是**评论 ID**，不是用户 ID。插入 `reply_to_id=5` 时，MySQL 去 `users` 表找 `id=5`，找不到就报外键错误。

**这个 bug 特别隐蔽**：测试时 `reply_to_id=1` 恰好对应 alice（user id 也是 1），所以第一次能成功；等评论 ID 涨到 3、5、7 而用户只有 1、2 时才开始报错。

**解决**
把关联类型改成 `*Comment`，让它指向 comments 表自己：

```go
ReplyTo *Comment `gorm:"foreignKey:ReplyToID" json:"-"`   // 自关联
```

重建表后确认：

```sql
CONSTRAINT fk_comments_reply_to FOREIGN KEY (reply_to_id) REFERENCES comments(id)
```

**教训**
- **ORM 的「约定优于配置」是双刃剑**。GORM 按字段名 + 类型推断关联，省了配置，但推断错了**不会有编译错误**，只在运行时炸。
- 自关联（表指向自己）时尤其要小心：字段类型必须是被关联的那个模型本身。
- **数据 ID 恰好对齐会掩盖 bug**。这个 bug 在「评论 id = 用户 id」的小数据集上测不出来，是典型的「测试数据太规整反而漏 bug」。
- 修改模型关联后，`AutoMigrate` 不会自动修正已存在的外键约束，必须删表重建（本项目在开发阶段，代价可接受）。

---

## 40. 评论楼层结构：parent_id 与 reply_to_id 的分工

**背景**
需求是「一个评论区可以有很多层楼，但楼里面不能有楼，层与层之间可以互相回复」。

最初只有 `parent_id`，无法表达「bob 回复了 alice 的评论」——只能表达「bob 回复了第一楼」。

**两个字段的分工**

| 字段 | 作用 | 谁来决定 |
|------|------|---------|
| `parent_id` | **属于哪一楼** | 服务端推导 |
| `reply_to_id` | **回复楼里哪一条** | 客户端指定 |

**服务端的推导逻辑**（这是「楼里不能起楼」的技术保证）：

```go
floorID := target.ID
if target.ParentID != nil {
    floorID = *target.ParentID   // 目标是回复 → 取它所属的楼层
}
parentID = &floorID
```

- 回复楼主（`parent_id=nil`）→ 新回复的 `parent_id` = 楼主 ID
- 回复楼内某人（`parent_id=1`）→ 新回复的 `parent_id` = **1**（取它的 parent，不是它自己）

**所以无论回复楼里第几层，`parent_id` 永远指向同一个顶级评论，楼层不会嵌套。**

**实测数据**

```
1F id=1 parent=None                    by=alice: floor one by alice
   id=2 parent=1 reply_to=1 alice      by=bob:   bob replies alice
   id=3 parent=1 reply_to=2 bob        by=alice: alice replies bob in same floor
```

三条评论都在同一楼（`parent_id=1`），但 `reply_to_id` 各自记录了回复对象。

**为什么不直接用三层 `parent_id`**

- 三层要递归查询（MySQL 8 的递归 CTE 或闭包表）
- 前端要处理无限缩进，移动端屏幕宽度不够
- 而「楼内平铺互评」在体验上已经足够——所有对话在同一楼里展开，谁回复了谁一目了然

**教训**
- **「扁平化 + 引用」往往比「嵌套」更好维护**。所有回复都是同级记录，只是互相引用，查询和渲染都简单。
- 客户端只传它真正关心的信息（回复谁），其余由服务端推导——减少客户端犯错的空间。
- 这个设计让「楼里不能再起楼」成为**结构上的保证**，而不是靠校验拦截。

---

## 41. 通知系统的三个设计取舍

**背景**
新增通知功能，支持评论/回复/点赞/关注四类。

**取舍 1：轮询而非 SSE**

| 方案 | 延迟 | 复杂度 |
|------|------|--------|
| **轮询（采用）** | ≤30 秒 | 极低，无状态 |
| SSE | 毫秒级 | 需连接管理、心跳、重连、多实例 Redis Pub/Sub |

社交产品的早期阶段，30 秒延迟完全可接受——用户不会盯着页面等通知。**先做简单的，等真的有实时性需求再升级。**

**取舍 2：异步写库 + 失败只记日志**

```go
go func() {
    if err := s.notifyRepo.Create(notification); err != nil {
        log.Printf("[warn] create notification failed: %v", err)
    }
}()
```

两个决策叠加：

| 决策 | 理由 |
|------|------|
| 异步（goroutine） | 通知晚几百毫秒无所谓，没必要让用户等 |
| 失败只记日志 | 通知是锦上添花，不能因为通知写失败让「评论成功」变成失败 |

**这和缓存删除失败的处理是同一个思路**：非核心路径的失败不应该拖垮核心流程。

**取舍 3：自己触发的不通知自己**

```go
if recipientID == 0 || recipientID == actorID {
    return
}
```

否则用户评论自己的文章，每次都会收到「你评论了你的文章」的通知。

**教训**
- **通知这类「附加价值」功能，失败处理要格外小心**。让主流程为它回滚或报错是本末倒置。
- 轮询是最被低估的方案。在延迟要求不高的场景，它比任何实时方案都省心。
- 过滤「自己通知自己」这类细节，决定了功能是「可用」还是「好用」。

---

## 42. 数据库密码泄露到 git 历史：完整的处理流程

**现象**
上线前自查时发现，数据库真实密码曾被写进 `config/config.yml` 并提交：

```
commit ebf838e「完成登录注册功能」
config/config.yml: dsn: "root:真实密码@tcp(127.0.0.1:3306)/testdb?..."
```

后续在阶段 0 已经把密码移到 `.env` 并从文件中删除，但**旧的提交仍然留在历史里**，而且已经推送到 GitHub。

**为什么"删除文件里的密码"不够**
Git 是内容寻址存储，每次提交都是完整快照。删除当前文件只影响最新提交，历史提交里的内容永久存在：

```bash
# 任何人都能看到
git show ebf838e:config/config.yml
```

如果仓库是公开的，等于把密码公布在互联网上。

**完整处理流程（四步，缺一不可）**

**第一步：轮换密码（最重要）**

```sql
ALTER USER 'root'@'localhost' IDENTIFIED BY '新的强密码';
```

这是唯一真正有效的措施。历史可以清理，但必须假设密码已经被看到过。

**第二步：重写历史**

```bash
# 先备份（历史重写不可逆）
cp -r Exchanged-blog Exchanged-blog-backup-$(date +%Y%m%d)

# 用 tree-filter 在每个历史版本里替换密码
FILTER_BRANCH_SQUELCH_WARNING=1 git filter-branch --force --tree-filter '
  sed -i "s/root:真实密码@/root:REDACTED@/g" config/config.yml 2>/dev/null || true
' -- --all
```

**第三步：清理残留引用**

`filter-branch` 会把旧提交保存在 `refs/original/` 里，reflog 也还在。不清理的话 `git log -S` 仍能搜到：

```bash
# 删除备份引用
git for-each-ref --format="%(refname)" refs/original/ | xargs -r -n1 git update-ref -d

# 过期化 reflog 并回收对象
git reflog expire --expire=now --all
git gc --prune=now --aggressive

# 验证：应该没有任何输出
git log --all -S "真实密码"
```

**第四步：强推并同步**

```bash
git push --force origin main
```

**代价**

| 影响 | 说明 |
|------|------|
| **所有 commit hash 变更** | 文档里引用的 50+ 个 hash 全部失效，需要批量更新 |
| 需要 `--force` | 如果别人已 clone，他们的仓库会冲突 |
| GitHub 可能缓存旧对象 | 通常几天到几周，所以**改密码是必须的** |

**教训**
- **密钥类信息一旦进过 git 历史，必须视为已泄露并轮换**。清理历史只是减少暴露，不能替代轮换。
- 预防胜于补救：`.gitignore` 要覆盖 `.env`，提交前用 `git diff --cached` 检查。
- 可以用工具提前拦截：`git-secrets`、`gitleaks`、GitHub 的 secret scanning。
- 历史重写是**破坏性操作**，必须先备份，且要接受 hash 全部变更的代价。

---

## 43. Gin 默认信任所有代理：X-Forwarded-For 可伪造绕过限流

**现象（上线前审查时发现）**
配置 Nginx 反向代理后，我在写 Nginx 配置时意识到一个问题：

Gin 的 `ctx.ClientIP()` 会读 `X-Forwarded-For` 头来确定客户端 IP，而 **Gin 默认信任所有来源**。

**攻击方式**

```bash
# 每次请求换一个伪造的 X-Forwarded-For
curl -H "X-Forwarded-For: 1.1.1.1" -X POST /api/auth/login -d '{...}'
curl -H "X-Forwarded-For: 1.1.1.2" -X POST /api/auth/login -d '{...}'
curl -H "X-Forwarded-For: 1.1.1.3" -X POST /api/auth/login -d '{...}'
```

限流的 key 是 `ratelimit:{IP}:{path}`，伪造 IP 就换了一个 key，**限流完全失效**。密码暴力破解防护形同虚设。

**根因**
反向代理场景下，客户端真实 IP 在 `X-Forwarded-For` 里，应用必须读它。但如果无条件信任这个头，客户端自己也能伪造。

正确做法是**只信任已知的代理**：只有请求来自可信代理时，才采信它转发的 `X-Forwarded-For`。

**解决**

```go
r := gin.Default()

// 只信任本机的 Nginx
if err := r.SetTrustedProxies([]string{"127.0.0.1", "::1"}); err != nil {
    log.Printf("[warn] set trusted proxies failed: %v", err)
}
```

**原理**：
- 请求来自 `127.0.0.1`（Nginx）→ 采信 `X-Forwarded-For`（Nginx 会覆盖客户端伪造的值）
- 请求来自其他 IP（直连应用）→ 忽略 `X-Forwarded-For`，用 TCP 连接的源 IP

**部署在别的机器时**：把 `127.0.0.1` 换成代理的内网 IP。

**验证方法**

```bash
# 伪造头不应生效：连续 11 次带不同伪造 IP 的登录，第 11 次应 429
for i in $(seq 1 11); do
  curl -s -o /dev/null -w "%{http_code} " \
    -H "X-Forwarded-For: 1.1.1.$i" \
    -X POST http://localhost:3000/api/auth/login \
    -H "Content-Type: application/json" \
    -d '{"username":"x","password":"wrongpass"}'
done
```

**教训**
- **安全机制之间存在依赖**。限流依赖「IP 可信」，而 IP 可信依赖「代理配置正确」。任何一环错了，整个防护就失效。
- 反向代理场景下，`SetTrustedProxies` 是**必做配置**，不是可选项。
- 这类问题很难通过测试发现——功能都正常，只是防护被绕过。**上线前的安全审查不可省**。

---

## 44. 2G 内存服务器上跑三个服务：必须限制内存

**背景**
把 app + MySQL + Redis 部署到 2 核 2G 的服务器。

**如果不限制内存会发生什么**

MySQL 8 默认 `innodb_buffer_pool_size` 是系统内存的 **50%**（2G 机器上约 1G），加上：
- MySQL 其他开销（连接、排序缓冲等）：~200M
- Redis：无上限，缓存涨多少吃多少
- app：~100M

**总计轻松超过 2G → OOM killer 随机杀掉进程**，通常先杀 MySQL，表现为"网站突然 500"。

**解决方案：三层限制**

**① 容器内存硬上限**

```yaml
deploy:
  resources:
    limits:
      memory: 700M   # MySQL
```

超过上限会被 cgroup OOM killer 杀掉容器，然后由 `restart: unless-stopped` 拉起——**比拖垮整台机器好**。

**② 应用层调优**

```yaml
command:
  - --innodb-buffer-pool-size=256M    # 默认按 50% 算，这里显式调小
  - --performance-schema=OFF          # 省约 200MB
  - --max-connections=100             # 默认 151，小机器用不到
```

**`performance-schema=OFF` 是这个场景下的关键优化**：它默认开启，用于性能诊断，占 200MB 左右。小项目根本用不上，关掉直接省下 10% 的内存。

**③ swap 兜底**

```bash
fallocate -l 2G /swapfile && mkswap /swapfile && swapon /swapfile
sysctl vm.swappiness=10
```

**swap 不能替代内存**（慢几个数量级），但能在峰值时避免 OOM killer 直接杀进程。

`swappiness=10` 让系统尽量用内存、少用 swap。

**内存预算表（2G 机器）**

| 服务 | 上限 | 说明 |
|------|------|------|
| MySQL | 700M | buffer pool 256M + 其他 |
| Redis | 200M | `maxmemory 128mb` + LRU |
| app | 300M | Go 本身很省，够用 |
| **容器合计** | **1200M** | 留 800M 给系统和 Nginx |
| swap | 2G | 最后一道保险 |

**教训**
- **小内存机器上，所有服务都要显式限制内存**。默认配置是按"独占整台机器"设计的。
- MySQL 的 `performance-schema` 是隐藏的内存大户，诊断需求不强的场景应该关掉。
- 监控 `docker stats` 和 `dmesg | grep -i killed` 能及早发现 OOM。

---

## 45. 删除文章时级联清理关联数据：三个外键坑

**现象（上线前审查发现）**
删除文章只做了 `db.Delete(&Article{}, id)`，点赞/评论/收藏/标签关联全部留在库里成为孤儿数据：

```
删除文章后：
- 点赞记录还在 → 点赞统计虚高
- 评论还能通过已知 URL 访问 → 文章 404 但评论 200，逻辑不一致
- 收藏表持续膨胀
```

**修复方案**
在同一事务内清理关联数据，但顺序有讲究——踩了三个外键坑。

**坑 1：通知外键 RESTRICT 导致删评论失败**

`notifications` 表有 `article_id` 和 `comment_id` 两个外键指向 articles/comments，删除规则是 `NO ACTION`（等价 RESTRICT）。

如果先删评论，而通知还在引用它，MySQL 会拒绝：

```
Error: violates foreign key constraint
```

**解决**：把「断开通知引用」放在**最前面**，先 `UpdateColumn("article_id", nil)` 和 `comment_id`，再删其他。

**坑 2：评论自关联外键导致互相引用**

`comments` 有自关联外键 `fk_comments_reply_to`（`reply_to_id` 指向另一条评论）。

如果评论 A 的 `reply_to_id` 指向评论 B，删除 B 时 A 还在引用它，同样报外键错误。

**解决**：先查出该文章下所有评论 ID，批量断开它们之间的 `reply_to_id`，再统一删除。

**坑 3：MySQL Error 1093 —— 不能 UPDATE 和 FROM 同一张表**

断开 `reply_to_id` 时，一开始写成：

```go
tx.Model(&models.Comment{}).
    Where("reply_to_id IN (SELECT id FROM comments WHERE article_id = ?)", id).
    UpdateColumn("reply_to_id", nil)
```

报错：

```
Error 1093: You can't specify target table 'comments' for update in FROM clause
```

**根因**：MySQL 不允许在 UPDATE 的 WHERE 子查询里引用**正在被更新的同一张表**。

**解决**：分两步——先用 `Pluck` 把 ID 查出来（Go 切片），再 `IN ?` 传参：

```go
var commentIDs []uint
tx.Model(&models.Comment{}).Unscoped().Where("article_id = ?", id).Pluck("id", &commentIDs)
if len(commentIDs) > 0 {
    tx.Model(&models.Comment{}).Where("reply_to_id IN ?", commentIDs).UpdateColumn("reply_to_id", nil)
}
```

**注意**：通知的 `comment_id` 清理用了 `WHERE comment_id IN (SELECT id FROM comments ...)`，这个是安全的——因为查询的是 `comments` 表、更新的是 `notifications` 表，是两张不同的表，不触发 1093。

**清理策略总结**

| 数据 | 处理 | 理由 |
|------|------|------|
| 文章 | 软删除 | 当前语义，可恢复 |
| 点赞/收藏/评论/标签关联 | 硬删除 | 文章附属物，无独立价值 |
| 通知 | 保留记录，引用置 NULL | 是用户历史消息，不该消失；但断掉死链 |

**教训**
- **删除有外键关联的实体时，必须先梳理完整的依赖图**。本项目有 8 个外键，删除顺序错了任何一环都会报错。
- `NO ACTION`（RESTRICT）外键在开发时「看起来没问题」，一旦做级联清理就会暴露。要么显式声明 `ON DELETE CASCADE/SET NULL`，要么手动按依赖顺序清理。
- MySQL 的 Error 1093（同表 UPDATE+子查询）是个经典坑，解法永远是「先查出来，再传参」。
- 自关联（表指向自己）在删除时最容易出问题，因为「删除谁」和「谁引用谁」在同一张表里纠缠。

---

## 46. 通知里引用已删除的文章：死链问题

**现象**
文章被作者删除后，之前产生的通知仍指向它：

```json
{"type":"reply","article_id":2,"article_title":""}
```

`article_title` 是空字符串（Preload 拿不到已删除文章），但 `article_id` 还在——前端渲染「查看原文」按钮，用户点进去 404。

**根因**
通知的 DTO 转换只处理了「文章标题为空」，没处理「文章已删除」这个语义，前端无从判断是否该显示跳转链接。

**解决**
在 `NotificationResponse` 加 `article_deleted` 字段：

```go
if n.ArticleID == nil {
    resp.ArticleDeleted = true            // 删除文章时引用被置空
} else if n.Article != nil && n.Article.ID != 0 {
    resp.ArticleTitle = n.Article.Title    // 文章还在，正常显示
} else {
    resp.ArticleDeleted = true            // 历史数据或并发删除的残留
}
```

三种情况都覆盖：
1. `article_id` 为 NULL → 清理逻辑置空，明确知道文章没了
2. `article_id` 有值且 Preload 拿到 → 正常
3. `article_id` 有值但 Preload 拿不到 → 历史残留，同样标记已删除

前端据此不渲染「查看原文」链接，避免死链。

**教训**
- **关联数据被删除后，引用它的「快照类」数据要显式处理**。通知是快照（记录「当时发生了什么」），但它引用的实体可能已经消失。
- 判断「实体是否还存在」要用 `ID != 0` 而非 `!= nil`——GORM 的 Preload 在关联不存在时留零值结构体，指针本身不为 nil。
- 这类问题在开发阶段测不出来（不会删文章），上线后用户一删文章就暴露。**删除路径的边界场景最容易被测试遗漏**。
