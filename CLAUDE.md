# CLAUDE.md — 项目上下文（供 Claude Code 每次会话自动加载）

> 本文件是项目的「上下文入口」。每次会话开始时请先读本文件，再按需查阅 `docs/` 下的详细文档。

## 项目一句话

Exchanged-blog：基于 Go + Gin + GORM(MySQL) + Redis + JWT 的「内容社区 + 汇率工具」RESTful 后端服务，目标打磨为可写进 Go 后端简历的工程化项目。

## 当前状态（截至 2026-11-15）

- **阶段 0（地基修复）已完成**：commit `4911db5`。
- **阶段 1（MVP：认证 + 文章）已完成并通过端到端验证**：`3709901` → `ab07973` → `4ede659` → `b01e9b5` → `e313944`。
- **阶段 2 已完成**：点赞（`37349fe`/`464a7b2`/`152c28c`）、评论（`ca4eec8`/`3768624`/`d67b55a`）、收藏（`9cbf792`/`8c2581d`/`2a119a0`）、关注（`b98154a`/`9d6d553`/`bfb8589`）。
  - 共 12 个 commit、53 个端到端用例：点赞 15（含 20 并发验证唯一索引）、评论 10（软删除占位、三级嵌套拒绝、跨文章挂载拒绝）、收藏 12（收藏时间倒序、软删除文章排除、数据隔离）、关注 16（自关联、可选鉴权、不能关注自己）。
- **下一步**：阶段 3 —— 汇率模块改造（`exchange_rate_controller.go` 仍是裸函数 + `global.Db` + 裸 `gin.H` 响应，需按现有分层重构）。

## 环境要求（本地跑起来的前置条件）

1. MySQL 已建库：`CREATE DATABASE blogdb CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;`
2. `.env` 存在且含 `DB_PASSWORD`、`JWT_SECRET`（模板见 `.env.example`）。
3. Redis 在 `localhost:6379` 运行（阶段 2 起才真正使用）。
4. 启动：`go run .`，监听 `:3000`。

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

- 技术栈：Go 1.26 / Gin / GORM + MySQL / go-redis / JWT / Viper / godotenv
- 分层：`router → controller → service → repository → model`，另有 `dto` 承载 API 形状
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

## Redis 使用约定

- **缓存是加速层，不是必需层**：Redis 故障必须降级到数据库，不能让功能不可用。
- **判断数据能否进缓存**：丢了能否重建？能重建的才放缓存，权威数据必须落 MySQL。
- **Cache-Aside 写路径**：先写数据库，成功后 **DEL** 缓存键（不是 SET 更新）。
- **`redis.Nil` 是正常未命中**，不是错误，必须与其他错误分支分开处理。
- **缓存删除失败只记日志**，不返回错误——业务已成功落库。
- 缓存穿透用空值/负数标记 + 短 TTL；缓存雪崩用 TTL 随机抖动。
- 本项目用 go-redis **v6**（`+incompatible`），API 不带 context 参数。
