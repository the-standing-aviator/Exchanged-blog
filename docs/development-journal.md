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
| 2026-11-15 | 仓库层暴露 `CreateWithTags` / `UpdateWithTags`，而非在 service 里开事务 | 事务边界跟随「一次原子数据写入」；service 只决定写什么，不关心怎么保证原子性。同时把 `Create`/`Update` 从接口删除，避免有人绕过事务直接调 |
| 2026-11-15 | 仓库层新增 `ErrNotFound`，翻译 `gorm.ErrRecordNotFound` | 让 service 不必 `import gorm`。换 ORM 时只改仓库实现，业务层零改动（依赖倒置的实际收益） |
| 2026-11-15 | 错误码 `code` 前三位对齐 HTTP 状态码 | 前端可两级处理：粗粒度看 HTTP 状态，精确定位看 code。HTTP 状态码语义固定且数量有限，业务错误需要更细的区分 |
| 2026-11-15 | 500 响应只返回泛化文案，真实错误写日志 | 防信息泄露。`err.Error()` 可能暴露表名、字段名、SQL 片段，是攻击者侦察的信息源 |
| 2026-11-15 | 作者身份从 `ctx.GetString("username")` 取，不从请求体取 | 请求体可被客户端伪造；身份必须来自服务端验证过的 token。这是最常见的权限漏洞来源 |
| 2026-11-15 | 所有 string 字段显式声明 `type` | GORM 对未指定类型的 string 默认映射 `longtext`，导致 `tags.name` 无法建唯一索引（Error 1170），且 title/password 无法用于索引排序 |
| 2026-11-15 | 分页校验分工：dto 只拦格式非法，归一化归 service | 两处都写会语义冲突：binding 的 `max=100` 让 service 的截断成为死代码；`omitempty` 把 `0` 当「没传」放行 |
| 2026-11-15 | 超限 `page_size` 用截断而非 400 | `page_size=99999` 是一行 URL 就能发起的资源耗尽攻击。安全策略应「默认安全」，不要求调用方配合 |
| 2026-11-15 | 路由拆成公开 Group 与鉴权 Group，不用 `api.Use()` | Gin 中间件按注册顺序生效，`Use` 只影响之后的路由。隐式顺序依赖是 bug 温床，用结构表达意图更可靠 |
| 2026-11-15 | controller 改为结构体 + 接口依赖注入 | 原实现直接操作 `global.Db`，单测必须连真库。改为依赖 `services.XxxService` 接口后可注入 mock |
| 2026-11-15 | 点赞：MySQL `likes` 表存权威记录，Redis 只做读缓存 | 判断标准是「丢了能否重建」：谁赞了哪篇不可重建必须落库；计数可 COUNT 重建可放缓存。避免三个数据源互相不一致 |
| 2026-11-15 | 写点赞后用 `DEL` 而非 `SET` 更新缓存 | 并发下两个请求的 `SET` 顺序不确定，会让缓存永久停在旧值；删除则无顺序问题，下次读从库重建 |
| 2026-11-15 | 点赞接口用 RESTful 三件套（POST/DELETE/GET）而非 toggle | toggle 非幂等，用户双击或网络重试时最终状态取决于请求次数奇偶性；三件套无论重复多少次结果一致 |
| 2026-11-15 | 重复点赞返回成功而非 409 | 点赞按钮被重复点击是高频场景，报错只会让前端多写一套处理逻辑，而结果（已点赞）本来就是用户想要的 |
| 2026-11-15 | 缓存删除失败只记日志不返回错误 | 此时业务已成功落库，因缓存故障返回 500 会让用户看到「失败」但实际成功，体验更糟。缓存是加速层不是必需层 |
| 2026-11-15 | 处理缓存穿透与雪崩，不处理击穿 | 穿透用负数标记、雪崩用 TTL 抖动，两者几乎零成本；击穿需 singleflight/分布式锁，对点赞场景属过度设计 |
| 2026-11-15 | `Like` 模型不用 `gorm.Model` | 软删除会让 `(user_id, article_id)` 唯一索引失效：取消点赞后无法再次点赞，因为索引仍认为记录存在 |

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

### 2026-11-15 · 阶段 1 完成：文章 CRUD 全链路打通

**完成的代码（按提交顺序）**

| Commit | 内容 |
|--------|------|
| `3709901` | feat(repository): 新增标签数据访问层 |
| `ab07973` | feat(service): 实现文章业务层并引入事务与归属校验 |
| `4ede659` | feat(controller): 新增文章接口并重构认证控制器为依赖注入 |
| 待提交 | fix(model): 显式声明字段类型修复迁移失败与分页校验冲突 |

**分层落地情况**

```
router（依赖装配点）
  ├─ 公开组：GET /articles, GET /articles/:id, GET /exchangeRates
  └─ 鉴权组：POST/PUT/DELETE /articles, GET /auth/me, POST /exchangeRates
       ↓
controller（参数绑定 + 错误映射，持有 service 接口）
       ↓
service（业务规则：事务、归属校验、分页归一化、model→DTO 转换）
       ↓
repository（接口 + GORM 实现，翻译 gorm 错误为领域错误）
       ↓
model（只有 gorm 标签，无 binding、无 json 暴露）
```

**关键技术点落地**

1. **事务**：`CreateWithTags` / `UpdateWithTags` 用 `db.Transaction` 包住「写文章 + 写中间表」。事务内所有操作使用 `tx` 而非 `db`——用 `db` 会另开连接、脱离事务、回滚不到。
2. **越权防护（IDOR）**：`assertOwner` 校验 `user.ID == article.UserID`，不通过返回 `ErrForbidden` → 403。
3. **防 N+1**：`Preload("Tags")` + `Preload("Author")` 是批量查询（`WHERE id IN ?`），整页只多两次 SQL。
4. **标签去重 + find-or-create**：`IN ?` 批量查询已存在标签，map 索引，缺失的逐个创建，撞唯一索引时回查（并发兜底）。
5. **DTO 转换集中化**：`toResponse` / `toSummary` 统一做 model → API 形状转换，`models.User.Password` 从结构上不可能泄露。
6. **空切片而非 nil**：`make([]string, 0, len(...))` 保证无标签时序列化为 `[]` 而不是 `null`，前端可直接遍历。

**端到端验证（24 个用例，实际起服务 + 连真库）**

| 分类 | 用例 | 结果 |
|------|------|------|
| 认证 | 注册 / 重复注册 409 / 登录 / 密码错误 401 / me / 无 token 401 | 全通过 |
| 文章 | 创建（含重复标签去重）/ 列表 / 关键词搜索 / 标签筛选 / 详情 / 软删除 | 全通过 |
| 权限 | bob 改 alice 文章 403 / bob 删 alice 文章 403 / alice 改自己 200 | 全通过 |
| 边界 | 不存在 404 / 非法 ID 400 / 缺必填 400 / page_size 超限截断 / 负数 400 | 全通过（修复后） |

**本轮抓出的真实问题（详见 troubleshooting.md #8~#12）**

| # | 问题 | 严重性 |
|---|------|--------|
| 8 | GORM 未指定字段类型 → `tags` 表迁移直接失败（Error 1170） | 致命，服务起不来 |
| 9 | 分页校验与归一化冲突 → 截断代码是死代码；`omitempty` 放行 `0` | 中，安全策略失效 |
| 10 | GORM 级联保存可能误改 `users` 表（`Save` 全字段更新） | 高，数据损坏风险 |
| 11 | `api.Use()` 顺序陷阱 → 公开路由可能被意外要求登录 | 中，脆弱设计 |
| 12 | Windows 终端 GBK 编码 → 测试数据变 U+FFFD（非服务端 bug） | 低，但暴露 Go JSON 静默替换行为 |

**教训（写给自己的）**
- **「能编译」≠「能跑」**。`go build` + `go vet` 全绿的情况下，服务第一次启动就因建表失败退出。端到端冒烟测试是必需环节，不能省。
- **测试方式本身也可能是 bug 源**。遇到乱码先查数据真实字节，不要一上来就怀疑代码。
- **文档必须随代码同步更新**。本轮前期只写代码不更新文档，导致问题记录滞后，是执行纪律问题。

**待办**
- [ ] 更新 architecture.md 的 API 清单（补齐实际实现的接口与请求/响应示例）
- [ ] 更新 interview-notes.md（补充事务、IDOR、GORM 陷阱三个知识点）
- [ ] 更新 CLAUDE.md 的「当前状态」
- [ ] 阶段 2：点赞（Redis 计数）、评论、关注、收藏

### 2026-11-15 · 阶段 2（一）：点赞模块完成

**用户决策**：点赞存储采用「Redis 计数 + MySQL 记录」；阶段 2 推进顺序为「点赞 → 评论 → 收藏 → 关注」。

**完成的代码（按提交顺序）**

| Commit | 内容 |
|--------|------|
| `37349fe` | feat(like): 新增点赞模型与数据访问层 |
| `464a7b2` | feat(like): 实现点赞业务层与 Redis 缓存策略 |
| `152c28c` | feat(like): 新增点赞接口并接入路由 |

**数据分层（本模块最核心的设计）**

| 数据 | 存放 | 角色 | 丢了怎么办 |
|------|------|------|-----------|
| 谁赞了哪篇 | MySQL `likes` 表 | **权威** | 不可重建 |
| 点赞总数 | MySQL `articles.likes` 列 | **冗余计数**（同事务更新） | 可从 `likes` 表 COUNT 重建 |
| 点赞总数 | Redis `article:like_count:{id}` | **读缓存** | 从 `articles.likes` 重建 |

- **写路径**：`事务(插入记录 + likes+1)` → 成功后 **DEL** Redis key
- **读路径**：`GET Redis` → 命中返回 / miss 回源 + 回填 / Redis 故障降级读库

**关键技术点**

1. **联合唯一索引防重复**：`(user_id, article_id)` 由数据库原子裁决。应用层「先查再插」在并发下必然失效（TOCTOU 竞态）。
2. **事务合并**：`CreateAndIncrement` 把「插记录 + 计数+1」合成一个事务，避免「记录有了但计数没加」的不一致。
3. **`gorm.Expr("likes + 1")`**：由数据库执行自增，避免「读-改-写」丢更新。
4. **`UpdateColumn` 而非 `Update`**：不更新 `updated_at`，避免点赞污染文章的最后更新时间。
5. **`RowsAffected` 检查**：防止为不存在的文章写入孤儿点赞记录（`Like` 无外键约束）。
6. **`GREATEST(likes - 1, 0)`**：取消点赞时兜底，防止计数变负。
7. **幂等语义**：重复点赞/重复取消均返回成功，符合 PUT 语义而非 toggle。
8. **缓存三问题**：穿透用负数标记（TTL 60s）、雪崩用 TTL 抖动（5min + 0~60s）、击穿主动不处理（过度设计）。

**端到端验证（15 个用例，含真实 Redis 检查）**

| 分类 | 用例 | 结果 |
|------|------|------|
| 基本流程 | 首次点赞 / 重复点赞 / 查询状态 / 多用户点赞 / 取消 / 重复取消 | 全通过 |
| 边界 | 不存在的文章 404 / 未登录 401 / 非法 ID 400 | 全通过 |
| 数据一致性 | MySQL `likes` 表行数 = `articles.likes` = Redis 值 | 全通过 |
| 缓存行为 | 写入后 key 存在 / TTL 在 300~360 区间 / 删除后回填 / 穿透标记 `-1` 且 TTL=60 | 全通过 |
| **并发** | **20 个并发请求点赞同一文章 → `likes` 表仅 1 行，计数 1** | ✅ 唯一索引原子裁决生效 |

**本轮记录的问题（详见 troubleshooting.md #13~#17）**

| # | 问题 | 性质 |
|---|------|------|
| 13 | 点赞计数出现三个数据源导致不一致风险 | 设计自查发现，已重构 |
| 14 | Cache-Aside 的「更新缓存」与「删除缓存」之争 | 设计决策，选删除 |
| 15 | 缓存穿透/击穿/雪崩的识别与应对 | 设计预防，选择性处理 |
| 16 | 点赞接口用 toggle 还是 RESTful 三件套 | 设计决策，改三件套（修正架构文档） |
| 17 | go-redis v6 的 `redis.Nil` 不是错误 | 易踩坑，三种分支分开处理 |

**文档修正**
- `architecture.md` 中点赞接口原设计为 `POST /like` 做 toggle，实际实现改为 `POST`/`DELETE`/`GET` 三件套（幂等性要求），已同步更新。

**待办**
- [ ] 评论模块（`GET/POST /articles/:id/comments`、`DELETE /comments/:id`）
- [ ] 收藏模块（多对多 + 分页）
- [ ] 关注模块（自关联多对多，不能关注自己）
- [ ] 文章详情/列表的 `likes` 字段应改为从缓存读，避免与 Redis 不一致

## 六、已知问题清单（来自初次代码审查）

- [x] JWT Bearer 前缀拼接/解析不匹配，鉴权实际不可用（utils.go）→ 阶段0修复
- [x] JWT 密钥硬编码（utils.go）→ 改为环境变量
- [x] 数据库 root 密码提交进仓库（config.yml）→ 移入 .env；⚠️ 旧密码仍在 git 历史，需改密码
- [x] Redis 地址/密码硬编码（config/redis.go）→ 改为配置项 + 环境变量
- [x] db.DB() 错误检查顺序错误，可能 panic（config/db.go）→ 已修复
- [x] 每次请求都执行 AutoMigrate（多个 controller）→ 移到启动时一次
- [x] go.mod 依赖标记混乱（直接依赖被标为 indirect）→ go mod tidy 已修复
- [x] like_controller 为空、article 路由未接入 router → 阶段1已接入（like 留到阶段2）
- [x] 重复用户名返回 500（应 409）→ 阶段1已改为 409 + code 40900
- [x] 列表接口无分页 → 阶段1已实现页码分页 + 关键词 + 标签筛选
- [x] GORM 未指定字段类型导致迁移失败 → 2026-11-15 修复（troubleshooting #8）
- [x] 分页校验与归一化冲突 → 2026-11-15 修复（troubleshooting #9）
- [x] controller 直接操作 global.Db，无法单测 → 2026-11-15 改为接口注入
- [x] 路由 `api.Use()` 顺序依赖 → 2026-11-15 拆为公开组/鉴权组
- [ ] `exchange_rate_controller.go` 仍是裸函数 + global.Db + 裸 `gin.H` 响应 → 阶段3统一改造
- [ ] 文章详情/列表的 `likes` 字段目前读 `articles.likes`，与 Redis 缓存可能短暂不一致 → 阶段2收尾时统一
- [ ] 点赞「我赞过的文章列表」接口未实现 → 视需求补充
- [ ] `UpdateArticleRequest` 目前是 PUT 整体替换语义，前端只改标题会清空正文 → 视需要改 PATCH
- [ ] `LIKE '%kw%'` 无法使用索引，数据量大后需改全文索引或 ES → 阶段4评估
- [ ] 文章+标签创建已用事务，但标签 find-or-create 在事务外 → 标签可能成为孤儿数据（可接受，标签可复用）
- [ ] 缺少单元测试 → 阶段4
- [ ] 数据库旧密码仍在 git 历史，必须轮换 → 用户操作项
