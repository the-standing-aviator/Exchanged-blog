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
