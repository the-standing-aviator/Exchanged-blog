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
