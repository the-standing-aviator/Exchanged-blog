# CLAUDE.md — 项目上下文（供 Claude Code 每次会话自动加载）

> 本文件是项目的「上下文入口」。每次会话开始时请先读本文件，再按需查阅 `docs/` 下的详细文档。

## 项目一句话

Exchanged-blog：基于 Go + Gin + GORM(MySQL) + Redis + JWT 的「内容社区 + 汇率工具」RESTful 后端服务，目标打磨为可写进 Go 后端简历的工程化项目。

## 当前状态（截至 2026-09-29）

- **阶段 0（地基修复）已完成并提交**：commit `4911db5`。
- **阶段 1（MVP：认证 + 文章）进行中**。
- 已完成：`dto/` 三个文件、`models/tag.go`、`models/article.go` 改造、`repositories/user_repo.go`。
- **下一步**：`repositories/article_repo.go`（文章 CRUD + 分页/搜索/标签）。
- 工作区状态：阶段 1 改动**尚未提交**（等阶段完成后统一 review + commit）。

## 工作方式（用户明确要求，必须遵守）

1. **逐文件修改**：每改一个文件就停下，向用户说明「改了什么 / 为什么这么改 / 为什么这么设计」，并顺带介绍用到的技术栈（Gin、GORM 等的原理与作用），等用户说「继续」再改下一个。
2. **每个功能点 commit 一次**：完成一个独立功能点（dto 层、model 层、repository 层等）就提交一次，保持**原子提交**。
3. **commit 内容先展示**：提交前展示「文件清单 + commit message」，用户确认后才执行 `git commit`。
4. **按工程化标准写 commit**：遵循 Conventional Commits（`feat(scope):` / `fix(scope):` / `docs:` / `refactor:` / `test:` / `chore:`），message 说明做了什么与为什么。
5. **禁止擅自提交**：任何时候不要主动 `git push`；`git commit` 必须先展示内容。
6. 全程使用中文；用户是 Go 后端初学者，解释要通俗、点到面试考点。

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
- 统一响应：`{code, message, data}`，`code=0` 表示成功；构造器 `dto.OK()` / `dto.Fail()`。
- DTO 与 model 分离：model 只带 gorm 标签，API 形状只在 dto 定义。
- 敏感信息绝不进仓库；本地用 `.env`，仓库只留 `.env.example`。
