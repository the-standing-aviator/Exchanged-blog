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
