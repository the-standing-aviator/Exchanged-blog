# 开发记录 / Development Journal

> 项目：Exchanged-blog（暂定名）
> 目标：从一个初始的 Gin + GORM + Redis 项目，逐步完善为可以写进 Go 后端简历的工程化项目。
> 记录方式：每次重要的决策、修改及其目的都会追加到本文件，形成完整学习轨迹。

**文档结构：**
- 文档索引与阅读顺序 → [README.md](README.md)
- 需求与技术栈（稳定基线）→ [requirements.md](requirements.md)
- 架构设计（分层/目录/数据库/API/错误码）→ [architecture.md](architecture.md)
- 本文档 → 记录开发过程、决策与进度
- 问题与解决（含根因分析）→ [troubleshooting.md](troubleshooting.md)
- 知识点与面试话术 → [interview-notes.md](interview-notes.md)
- 项目上下文入口（供 AI/新协作者）→ [../CLAUDE.md](../CLAUDE.md)

---

## 一、工作方式（Working Agreement）

- Claude 负责动手改代码，并在每一步解释「做了什么 → 为什么这么做 → 对项目/简历的意义」。
- 用户负责做需求与取舍决策，并理解每一步，以便面试时能讲清楚。
- 重要结论持续同步到本文件。

## 二、项目定位与需求（摘要，详见 requirements.md）

「内容社区 + 汇率工具」的 RESTful 后端服务：文章分享与互动（点赞/评论/关注/收藏）+ 独立汇率模块。

## 三、开发路线图（Roadmap）
1. 需求分析与定位 ✅
2. 技术选型与架构设计 ✅
3. 阶段 0：修复地基问题 ✅
4. 阶段 1：认证 + 文章（MVP）
5. 阶段 2：互动 + 关注收藏
6. 阶段 3：汇率模块
7. 阶段 4：工程化收尾
8. 简历故事提炼

## 四、决策记录（Decision Log）

| 日期 | 决策 | 原因 |
|------|------|------|
| 2026-09-28 | 定位为「内容社区 + 汇率工具」两者结合 | 用户选择；保留已有代码价值，故事完整 |
| 2026-09-28 | 功能范围：点赞评论、分页搜索标签、关注收藏、汇率全都要 | 用户选择；按 MVP 分阶段落地 |
| 2026-09-28 | 需求与技术栈单独抽到 docs/requirements.md | 保持需求文档稳定、与开发过程记录分离 |
| 2026-09-28 | 采用 controller/service/repository/model 分层 | 单一职责、可测试、易扩展；新增 services、repositories、dto 目录 |
| 2026-09-28 | 敏感配置改为环境变量（.env + godotenv），只提交 .env.example | 密钥/密码不进仓库；本地开发用 .env |
| 2026-09-29 | 文章列表分页用页码分页（page/page_size + total） | 博客阅读场景需跳页与总数；游标分页留给以后关注流 |

## 五、会话记录（Session Log）

### 2026-09-28 · 第一次会话：需求澄清
- 完成需求澄清：定位为「内容社区 + 汇率工具」；功能范围含点赞/评论、分页/搜索/标签、关注/收藏、汇率模块。
- 建立工作方式、记录文件 development-journal.md、需求文档 requirements.md。
- 完成第 2 步「技术选型与架构设计」，产出 docs/architecture.md。
- 待办：进入阶段 0，修复地基问题并按分层架构重组代码。

### 2026-09-28 · 阶段 0（第一部分）：配置与安全 + JWT 修复
- 配置拆分：config.yml 只留非敏感项，密码/密钥走环境变量（.env + godotenv）。
- 修复 JWT Bearer 前缀 bug（生成与解析统一用 "Bearer "）。
- 修复 db.go 错误检查顺序；AutoMigrate 移到启动时执行一次。
- 注册状态码 202→201；Login 统一改用 ShouldBindJSON。
- 新增 .gitignore、.env.example、.env（本地，已被 git 忽略）。
- 验证：go mod tidy 通过、go build ./... 通过。
- 待办：阶段 0 剩余（middlewares→middleware 目录重命名），随后进入阶段 1。

### 2026-09-29 · 阶段 0 收尾 + 提交
- 完成 middlewares → middleware 目录重命名（包名 + router import + 调用点同步），编译通过。
- 阶段 0 全部完成，提交 commit 4911db5（20 文件，含用户此前未提交的改动一起提交）。
- 确认 .env 未入库、工作区干净。
- 下一步：阶段 1（搭分层骨架 + 认证/文章 MVP）。

### 2026-09-29 · 阶段 1（MVP）：分层落地
- 分页决策：页码分页（page/page_size/total），游标分页留给关注流。
- 已建 dto/：response.go（统一响应）、auth.go、article.go（含分页/搜索/标签）。
- 顺序调整：models 提前到 repositories 之前（repository 依赖 model）。
- 已建 models/tag.go（多对多），改造 models/article.go（去掉 binding、加 text 类型与 Tags 关联）。
- db.go 的 AutoMigrate 加入 Tag。
- 已建 repositories/user_repo.go（接口 + 实现 + 依赖注入）。
- 编译验证通过。
- 待办：repositories/article_repo.go → services → controllers 改造 → router 接入。

### 2026-09-29 · 文档体系建立
- 新增 CLAUDE.md（项目上下文入口，供每次会话快速恢复上下文）。
- 新增 docs/README.md（文档索引与维护约定）。
- 扩写 docs/architecture.md：数据库表设计、索引策略、API 清单、错误码规范、鉴权流程。
- 新增 docs/troubleshooting.md：7 个问题的现象/根因/解决/教训。
- 新增 docs/interview-notes.md：11 个知识点的面试话术。
- 目的：让文档本身成为「项目可交付物」的一部分，面试时可展示。

### 2026-09-29 · 需求文档升级为完整 PRD
- requirements.md 从摘要扩写为 v1.0 完整 PRD：
  - 背景与目标、**非目标（明确不做什么）**
  - 用户角色 + 10 条用户故事（US-01~US-10）
  - 功能需求按 P0/P1 分级（模块 A~H），含业务规则
  - 非功能需求：性能/安全/可维护性/可部署性/可观测性
  - **12 条验收标准（AC-01~AC-12）**
  - 技术选型对比（含备选方案）、关键技术决策表
  - 风险与限制、名词表
- 意义：面试可讲「我先定非目标和验收标准再开发」，体现需求管理能力。

## 六、已知问题清单（来自初次代码审查）

- [x] JWT Bearer 前缀拼接/解析不匹配，鉴权实际不可用（utils.go）→ 阶段0修复
- [x] JWT 密钥硬编码（utils.go）→ 改为环境变量
- [x] 数据库 root 密码提交进仓库（config.yml）→ 移入 .env；⚠️ 旧密码仍在 git 历史，需改密码
- [x] Redis 地址/密码硬编码（config/redis.go）→ 改为配置项 + 环境变量
- [x] db.DB() 错误检查顺序错误，可能 panic（config/db.go）→ 已修复
- [x] 每次请求都执行 AutoMigrate（多个 controller）→ 移到启动时一次
- [x] go.mod 依赖标记混乱（直接依赖被标为 indirect）→ go mod tidy 已修复
- [ ] like_controller 为空、article 路由未接入 router → 阶段1处理
- [ ] 重复用户名返回 500（应 409）→ 阶段1统一错误处理时处理
- [ ] 列表接口无分页 → 阶段1处理
