# CLAUDE.md — 项目上下文（供 Claude Code 每次会话自动加载）

> 本文件是项目的「上下文入口」。每次会话开始时请先读本文件，再按需查阅 `docs/` 下的详细文档。

## 项目一句话

Exchanged-blog：基于 Go + Gin + GORM(MySQL) + Redis + JWT 的「内容社区 + 汇率工具」RESTful 后端服务，目标打磨为可写进 Go 后端简历的工程化项目。

## 当前状态（截至 2026-11-28）

**五个阶段全部完成，已具备上线条件。**

- **阶段 0（地基修复）**：`6a1f8bc`
- **阶段 1（认证 + 文章）**：`f8188a5` → `fa7bad9` → `01ec12e` → `a8ddc6b` → `5f1f34f`
- **阶段 2（互动）**：点赞 / 评论 / 收藏 / 关注，12 个 commit、53 个端到端用例
- **阶段 3（汇率）**：`8a11cd1` → `19151a6` → `aae2cce` → `4387752`，14 个用例含真实外部 API 拉取
- **阶段 4（工程化）**：
  - 测试：**145 个测试**（75 单元 + 70 集成），service 覆盖率 54.3%
  - Docker：`f66c01e` 多阶段构建（~20MB）+ compose 编排
  - Swagger：`fab0541` 26 个接口的交互式文档
  - CI：`5a00ea1` 四任务并行流水线
  - README：`2542b1a` 项目门面
- **阶段 5（功能扩展）**：个人中心、通知系统、楼内互评
- **阶段 6（生产化 + 部署）**：
  - release 模式、优雅关闭、HTTP 超时（`4d317e6`）
  - Redis 限流（认证 10 次/分钟、写操作 60 次/分钟）+ `/healthz` 健康检查
  - 日志落盘 + 轮转、请求体 1MB 限制、密码下限提到 8 位（`fab27a8`）
  - 生产 compose（2核2G 内存限制）、Nginx 配置、部署脚本、部署文档（`51af000`）
  - **修复安全漏洞**：Gin 默认信任所有代理，`X-Forwarded-For` 可伪造绕过限流
- **阶段 7（性能压测）**：
  - `deploy/benchmark.sh` 封装 hey，一条命令测四类接口
  - 本地 50 并发：文章列表 5,014 QPS / 汇率换算（缓存）19,672 QPS，0 错误
  - 缓存对照：有缓存 QPS +80%，P95 快 2.9 倍
  - README 新增性能章节，明确标注本地数据偏高、仅供相对比较
- **阶段 8（完善与审查）**：
  - like/follow 接入通知，四类通知全部触发；补 8 个通知单元测试
  - 删除文章改为事务内级联清理（点赞/收藏/评论/标签），通知引用置空
  - 评论列表补文章存在性校验；通知加 article_deleted 字段防死链
  - 代码审查清理 3 个未使用错误定义，修复删除后计数残留
  - 测试 132 → **145 个**

**规模**：约 5,000 行生产代码 / 3,700 行测试代码 / **36 个 API** / 10 张表 / 70+ commit。

**前端**：`web/` 目录，用 `html/template` + `go:embed` 托管单页应用，访问 `http://localhost:3000/` 即可。前端与后端同源，无需 CORS。

**部署**：见 [docs/deployment.md](docs/deployment.md)。生产环境用 `docker-compose.prod.yml`，Nginx 前置做 HTTPS。

**安全事件记录**：数据库密码曾提交进 git 历史（commit `ebf838e`），已于 2026-11-26 完成
历史重写清除 + 密码轮换 + 远程强推。**所有 commit hash 已变更**。

**用户待办**：
1. 启动 Docker Desktop 后执行 `docker compose up -d --build` 验证镜像构建
2. 可选：给个人中心统计提供专门的 Count 方法（当前用「查数据拿 total」，
   多执行约 3 次不必要 SQL，低频接口影响小）

**通知功能已完整（2026-11-29）**：like/follow 已接入通知，四类通知（评论/回复/点赞/关注）
全部触发；通知 service 补 8 个单元测试。

**上线前修复（2026-11-29，未提交）**：
- 删除文章改为事务内级联清理关联数据（点赞/收藏/评论/标签），通知引用置空
- 评论列表补文章存在性校验（原「文章 404 但评论 200」不一致）
- 通知加 article_deleted 字段，前端不再渲染死链
- 详见 troubleshooting #45、#46

---

## 历史状态（阶段 0~3 详细 commit 记录，供追溯）

- **阶段 0**：`6a1f8bc` —— 敏感配置外置、JWT Bearer 修复、AutoMigrate 前移到启动时
- **阶段 1**：`f8188a5` 标签仓库 → `fa7bad9` 文章业务层 → `01ec12e` 控制器与路由 → `a8ddc6b` 字段类型修复 → `5f1f34f` 文档
- **阶段 2**：点赞（`dffb225`/`e9da1b0`/`9a3c802`）、评论（`785012e`/`d459ab6`/`47d094e`）、收藏（`c6db45c`/`236f2de`/`6f5fd1a`）、关注（`342f203`/`2be7112`/`a4544bc`）
- **阶段 3**：`8a11cd1` 汇率业务层 → `19151a6` 定时拉取 → `aae2cce` 接口层 → `4387752` 路由接入

## 测试

- **单元测试**：`services/*_test.go`，75 个用例，约 4 秒，用 mock + miniredis，无需外部依赖。
- **集成测试**：`repositories/*_test.go`，70 个用例，约 145 秒，需真实 MySQL（独立库 `blogdb_test`）。
- **运行方式**：
  ```bash
  go test ./services/                    # 只跑单元测试（快）
  TEST_DB_DSN="root:密码@tcp(127.0.0.1:3306)/blogdb_test?charset=utf8mb4&parseTime=True&loc=Local" go test ./...
  ```
- **约定**：
  - 测试文件与代码同目录（Go 硬性要求），统一用外部测试包（`package xxx_test`）。
  - 集成测试在 `TEST_DB_DSN` 未设置时 `t.Skip`，不失败。
  - 断言「副作用」而不只是返回值（如越权时 `assert.Zero(calls)`）。
  - mock 必须忠实模拟真实实现（查询作用域、关联加载、真实哨兵错误）。

## 环境要求（本地跑起来的前置条件）

1. MySQL 已建库：`CREATE DATABASE blogdb CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;`
2. 集成测试另需测试库：`CREATE DATABASE blogdb_test CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;`
3. `.env` 存在且含 `DB_PASSWORD`、`JWT_SECRET`（模板见 `.env.example`）。
4. Redis 在 `localhost:6379` 运行（阶段 2 起才真正使用）。
5. 启动：`go run .`，监听 `:3000`。

## 工作方式（用户明确要求，必须遵守）

1. **逐文件修改**：每改一个文件就停下，向用户说明「改了什么 / 为什么这么改 / 为什么这么设计」，并顺带介绍用到的技术栈（Gin、GORM 等的原理与作用），等用户说「继续」再改下一个。
2. **每个功能点 commit 一次**：完成一个独立功能点（dto 层、model 层、repository 层等）就提交一次，保持**原子提交**。
3. **commit 内容先展示**：提交前展示「文件清单 + commit message」，用户确认后才执行 `git commit`。
4. **按工程化标准写 commit**：遵循 Conventional Commits（`feat(scope):` / `fix(scope):` / `docs:` / `refactor:` / `test:` / `chore:`），message 说明做了什么与为什么。
5. **禁止擅自提交**：任何时候不要主动 `git push`；`git commit` 必须先展示内容。
6. **文档必须随代码同步更新（用户已明确批评过未执行）**：
   - 遇到问题/bug → 写入 `docs/troubleshooting.md`（现象 → 根因 → 解决 → 教训）
   - 做设计决策 → 写入 `docs/development-journal.md` 决策记录表
   - 每轮开发 → 写入 `docs/development-journal.md` 会话记录（做了什么、验证结果、待办）
   - 学到可复用的知识点 → 写入 `docs/interview-notes.md`
   - 接口/表结构变化 → 更新 `docs/architecture.md`
   - 阶段状态变化 → 更新本文件「当前状态」
   - **不要等用户提醒才更新文档**。
7. 全程使用中文；用户是 Go 后端初学者，解释要通俗、点到面试考点。

## 技术栈与分层

- 技术栈：Go 1.26 / Gin / GORM + MySQL / go-redis / JWT / Viper / godotenv / shopspring-decimal
- 分层：`router → controller → service → repository → model`，另有 `dto` 承载 API 形状、`fetcher` 承载定时任务、`web` 承载前端资源
- 依赖注入：repository 通过 `NewXxxRepository(db)` 接收 `*gorm.DB`，service 依赖 repository 接口
- 配置：`config/config.yml` 存非敏感项；密码/密钥走环境变量（`.env`，已被 `.gitignore` 忽略）

## 文档地图

| 文档 | 内容 |
|------|------|
| [docs/README.md](docs/README.md) | 文档索引与阅读顺序 |
| [docs/requirements.md](docs/requirements.md) | 需求分析、功能清单、技术栈选型 |
| [docs/architecture.md](docs/architecture.md) | 详细架构设计：分层、目录、数据库表、API 设计、错误码 |
| [docs/development-journal.md](docs/development-journal.md) | 开发进度、决策记录、会话记录、路线图 |
| [docs/troubleshooting.md](docs/troubleshooting.md) | 遇到的问题与解决方案（含根因分析） |
| [docs/interview-notes.md](docs/interview-notes.md) | 开发中学到的知识点，面试可直接复用 |
| [docs/frontend-api-guide.md](docs/frontend-api-guide.md) | 前端对接文档：36 个接口的请求/响应/错误处理 |
| [docs/deployment.md](docs/deployment.md) | 部署指南：服务器初始化、Docker、Nginx、HTTPS、运维 |
| [docs/monitoring.md](docs/monitoring.md) | 监控指南：四层监控、Prometheus 指标、告警规则、排查命令 |

## 重要约定

- 分页方案：**页码分页**（`page` / `page_size` + `total`），游标分页留给未来的关注流。
  - 校验分工：dto 的 `binding` 只拦格式非法（负数→400）；默认值/截断属业务归一化，在 service 做。**不要用 `omitempty`**（它把 0 当「没传」）。
- 统一响应：`{code, message, data}`，`code=0` 表示成功；构造器 `dto.OK()` / `dto.Fail()`；错误码常量在 `dto/code.go`。
- DTO 与 model 分离：model 只带 gorm 标签，API 形状只在 dto 定义。
- **所有需要索引/唯一约束/排序的 string 字段必须显式声明 `type`**，否则 GORM 建 `longtext` 导致建索引失败。
- **更新时用 `Select` 显式列字段，不要用 `Save`**（`Save` 全字段更新 + 级联保存关联对象）。
- 敏感信息绝不进仓库；本地用 `.env`，仓库只留 `.env.example`。
- service 层不 `import gorm`、不 `import net/http`；ORM 错误在 repository 翻译，HTTP 状态在 controller 映射。
- 作者身份从 `ctx.GetString("username")` 取，**绝不从请求体取**。
- **金额/汇率等涉及钱的计算绝不用 `float64`**：用 `decimal.Decimal` + `DECIMAL(20,8)`，DTO 用 `string` 收发（`encoding/json` 解析数字默认用 float64，精度在解析阶段就丢）。

## 定时任务约定

- **外部依赖放写入侧（异步拉取），不放读取侧（同步调用）**：第三方故障不能影响查询可用性。
- 任务失败**只记日志**，不 panic、不 `log.Fatal`、不中断循环。
- 用 `time.Ticker` 而非 `time.Sleep`（避免间隔漂移）；启动时先跑一次（避免空表）。
- HTTP 客户端**必须设超时**；响应体用 `io.LimitReader` 限制上限。
- 幂等靠**唯一索引**，且时间字段要存「数据生效时间」而非「拉取时刻」（否则唯一索引永不冲突）。

## Redis 使用约定

- **缓存是加速层，不是必需层**：Redis 故障必须降级到数据库，不能让功能不可用。
- **判断数据能否进缓存**：丢了能否重建？能重建的才放缓存，权威数据必须落 MySQL。
- **Cache-Aside 写路径**：先写数据库，成功后 **DEL** 缓存键（不是 SET 更新）。
- **`redis.Nil` 是正常未命中**，不是错误，必须与其他错误分支分开处理。
- **缓存删除失败只记日志**，不返回错误——业务已成功落库。
- 缓存穿透用空值/负数标记 + 短 TTL；缓存雪崩用 TTL 随机抖动。
- **批量删除键用 `SCAN` 不用 `KEYS`**：`KEYS` 是 O(N) 阻塞命令，会卡住 Redis 单线程。
- **缓存内容损坏时删除并回源**，不把解析错误抛给用户。
- 本项目用 go-redis **v6**（`+incompatible`），API 不带 context 参数。
