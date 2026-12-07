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
4. 阶段 1：认证 + 文章（MVP）✅
5. 阶段 2：互动 + 关注收藏 ✅
6. 阶段 3：汇率模块 ✅
7. 阶段 4：工程化收尾 ✅
8. 简历故事提炼（待进行）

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
| 2026-11-15 | 评论采用两级楼中楼结构（`parent_id` 只能指向顶级评论） | 两级只需 2 次查询；无限嵌套需递归 CTE 或闭包表，且移动端屏幕宽度不足以展示深层缩进。微博/知乎/B 站均采用两级 |
| 2026-11-15 | 评论删除用软删除保留占位 | 硬删除会让别人的回复指向不存在的评论，前端渲染出现空洞。保留占位显示「该评论已删除」，对话结构完整 |
| 2026-11-15 | `Comment.ParentID` 用 `*uint` 而非 `uint` | `nil` 明确表示「无父级」，与 SQL 的 `NULL` 语义一致；`0` 是合法但不存在的 ID，语义模糊。且能区分「没传」和「传了 0」 |
| 2026-11-15 | 回复时校验父评论必须属于同一篇文章 | 客户端可伪造 `parent_id` 跨文章挂载，导致回复在本文章列表中永久不可见，数据完整性被破坏 |
| 2026-11-15 | 禁止三级嵌套而非静默挂到祖父评论 | 静默修改用户意图是更糟的设计——用户以为回复了 A，实际挂到了 A 的父级下面 |
| 2026-11-15 | 评论列表与计数用不同查询作用域 | 列表用 `Unscoped` 返回已删除占位维持对话完整；计数用默认作用域，已删除不计入 total（否则「共 N 条」虚高） |
| 2026-11-15 | `ParentID` 除联合索引外单独建索引 | 查回复是 `WHERE parent_id IN ?`，跳过联合索引左列 `article_id`，违反最左前缀原则用不上该索引 |
| 2026-11-15 | 收藏不维护计数字段、不加 Redis 缓存 | 收藏数不公开展示，唯一查询是「我的收藏列表」（低频且必须 join 文章表）。加缓存只有复杂度没有收益，与点赞形成对照 |
| 2026-11-15 | 收藏列表按 `favorites.created_at` 排序 | 用户想看「最近收藏的」而非「最近发布的」。昨天收藏的旧文章应排在最前 |
| 2026-11-15 | 收藏列表用 JOIN 一次查完，不用两步查询 | 两步查询的第二步 `IN` 无法正确分页——分页和排序都在收藏表上，代码会变绕 |
| 2026-11-15 | 收藏列表 JOIN 条件带 `articles.deleted_at IS NULL` | 文章被软删除后不应出现在收藏列表，否则用户点进去看到 404。但收藏记录本身保留，文章恢复后关系自动恢复 |
| 2026-11-15 | `favorited_at` 不塞进 `models.Article` | 它是「用户-文章」关系上的派生属性，不属于文章实体。塞进 model 会污染所有查文章的地方 |
| 2026-11-15 | 抽出包级 `toArticleSummary` 供文章与收藏服务共用 | 两处各写一遍字段映射，将来加字段只改一处会导致另一处静默失效 |
| 2026-11-15 | 收藏列表用 `/users/me/favorites` 而非 `/users/:id/favorites` | `:id` 客户端可控，必须额外校验否则越权。用 `me` 从路径设计上消除越权面，比依赖校验更可靠 |
| 2026-11-15 | 关注关系用显式中间表而非 GORM `many2many` 自关联 | `many2many` 生成的两个外键列同名需额外配置；且无法表达「A 关注 B 与 B 关注 A 是两条独立记录」的方向性；也无法携带关注时间等属性 |
| 2026-11-15 | 「不能关注自己」在服务端校验，返回 400 | 前端禁用按钮只是体验优化，客户端可绕过一切前端校验。不校验会导致粉丝数可自刷（数据污染）。用 400 而非 403：这是请求不合法而非权限不足 |
| 2026-11-15 | 关注/粉丝列表的对称 SQL 抽成 `listByDirection` | 两个方向只有两列互换，写两份极易「改一忘一」。参数化一个函数更可靠 |
| 2026-11-15 | 新增 `OptionalAuthMiddleware` 用于公开接口 | 公开内容的访问不应因凭证过期被 401 挡住。token 无效时不 Abort，降级为未登录。**仅限公开数据接口**，写接口用错即越权漏洞 |
| 2026-11-15 | 关注列表/粉丝列表公开，无需登录 | 社交产品的核心价值是让人看到连接关系；要求登录才能看会阻碍传播 |
| 2026-11-15 | 关注/粉丝列表先校验目标用户存在 | 否则查不存在的 ID 返回空列表，客户端无法区分「用户不存在」与「没关注任何人」 |
| 2026-11-15 | 抽出 `normalizePaging` 供四个 service 共用 | 分页归一化重复四份，遵循三次法则重构；避免策略调整时遗漏某处 |
| 2026-11-16 | 汇率改用 `decimal.Decimal` + `DECIMAL(20,8)` | `float64` 是二进制浮点，`0.1+0.2 != 0.3`，金额换算会累积误差。且 JSON 解析阶段若用 float64 接收，精度在那一刻就丢了 |
| 2026-11-16 | 汇率 DTO 的 Rate/Amount 用 string 收发 | `encoding/json` 解析 JSON 数字默认用 float64，用字符串可全程不经过 float。金融 API 的通行做法 |
| 2026-11-16 | 汇率数据改为定时拉取（frankfurter.dev）+ 手工录入兜底 | 手工录入导致演示时表是空的，且「数据哪来的」无法回答。拉取放写入侧，读取侧只查本地库 + 缓存，第三方故障不影响可用性 |
| 2026-11-16 | 外部依赖放写入侧（异步拉取）而非读取侧（同步调用） | 放读取侧则第三方一挂我们就挂；放写入侧只是数据不新鲜。这是真实后端系统的典型架构 |
| 2026-11-16 | 汇率表用联合唯一索引 `(from, to, date)` 去重 | 定时任务每小时拉取但外部数据每天更新，不去重一天产生 696 条重复。**Date 必须存「汇率生效日」而非拉取时刻**，否则唯一索引永不冲突、去重失效 |
| 2026-11-16 | 汇率路径从 `/exchangeRates` 改为 `/exchange-rates` | kebab-case 符合 REST 惯例，与 `/articles`、`/users` 风格一致。项目无真实用户，现在改成本最低 |
| 2026-11-16 | `InvalidateAll` 用 SCAN 而非 KEYS | KEYS 是 O(N) 阻塞命令，会卡住 Redis 单线程；SCAN 是游标式增量遍历，对线上服务安全 |
| 2026-11-16 | 缓存内容损坏时删除并回源，不把错误抛给用户 | 缓存是加速层，它出问题不该让接口报错。删脏缓存、回源重建，用户无感知 |
| 2026-11-17 | 测试用 `package services_test`（外部测试包） | Go 强制测试文件与代码同目录；用外部测试包只能访问导出标识符，强制验证「公开 API 是否够用」，也避免测试耦合内部实现 |
| 2026-11-17 | service 测试用手写 mock 而非 mockgen | 接口方法少（3~7 个），手写更直观、无构建步骤，且可定制行为（模拟重复键、软删除） |
| 2026-11-17 | Redis 相关测试用 miniredis 而非 mock | `likeService` 依赖具体 `*redis.Client` 而非接口；为测试改造生产代码属过度设计。miniredis 是纯 Go 内存实现，还能模拟故障 |
| 2026-11-17 | repository 集成测试用独立库 `blogdb_test` | 集成测试会写删数据，绝不能污染开发库 |
| 2026-11-17 | 集成测试用真实 MySQL 而非 SQLite | 核心测试点依赖 MySQL 特有行为：联合唯一索引错误码、`GREATEST` 函数、`DECIMAL` 精度。SQLite 测出的「通过」在 MySQL 上可能不成立 |
| 2026-11-17 | 集成测试 `TEST_DB_DSN` 未设置时 `t.Skip` | 无数据库环境下 `go test ./...` 不会一片红；配置了才真正执行 |
| 2026-11-17 | 测试断言「不写库」而不只是「返回错误」 | 若实现是「先写后校验」，返回值也正确但数据已被改坏。`assert.Zero(calls)` 才能证明拒绝发生在写入之前 |
| 2026-11-19 | 评论用 `parent_id` + `reply_to_id` 双字段 | `parent_id` 决定属于哪一楼（服务端推导，保证楼里不起楼），`reply_to_id` 决定回复楼里哪一条（客户端指定，用于显示「回复 @某人」与发通知） |
| 2026-11-19 | `ReplyTo` 关联类型必须是 `*Comment` 而非 `*User` | GORM 按字段类型推断关联目标，写成 `*User` 会建出 `reply_to_id REFERENCES users(id)` 的错误外键，插入时按评论 ID 去用户表找不到就报错 |
| 2026-11-19 | 通知用轮询（30 秒）而非 SSE | 延迟要求不高时轮询最省心：无状态、多实例无问题、无需连接管理。等真有实时需求再升级 |
| 2026-11-19 | 通知异步写库且失败只记日志 | 通知是附加价值，不能因为通知写失败让「评论成功」变成失败。与缓存删除失败的处理一致 |
| 2026-11-19 | 改名后历史内容自动显示新名字 | 作者名是查询时 JOIN 出来的，不是冗余存储，无需数据迁移。这是「不冗余存 author_name」的回报 |
| 2026-11-19 | `UpdateProfile` 用 `Select("username","bio")` 而非 `Save` | `Save` 会写回所有字段包括 password，若调用方传的对象不含密码，密码会被覆盖成空值导致用户无法登录 |
| 2026-11-19 | 通知的 `MarkRead` 在 WHERE 里带 `recipient_id` | 把权限校验写进查询条件，比「先查再判断」少一次查询，且结构上无法越权 |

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
- 阶段 0 全部完成，提交 commit 6a1f8bc（20 文件，含用户此前未提交的改动一起提交）。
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
| `f8188a5` | feat(repository): 新增标签数据访问层 |
| `fa7bad9` | feat(service): 实现文章业务层并引入事务与归属校验 |
| `01ec12e` | feat(controller): 新增文章接口并重构认证控制器为依赖注入 |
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
| `dffb225` | feat(like): 新增点赞模型与数据访问层 |
| `e9da1b0` | feat(like): 实现点赞业务层与 Redis 缓存策略 |
| `9a3c802` | feat(like): 新增点赞接口并接入路由 |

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

### 2026-11-15 · 阶段 2（二）：评论模块完成

**用户决策**：评论采用「两级楼中楼」结构；删除采用「软删除保留占位」。

**完成的代码（按提交顺序）**

| Commit | 内容 |
|--------|------|
| `785012e` | feat(comment): 新增评论模型与数据访问层 |
| `d459ab6` | feat(comment): 实现评论业务层含两级校验与软删除幂等 |
| `47d094e` | feat(comment): 新增评论接口并接入路由 |

**表结构**

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | bigint unsigned | PK | 主键 |
| article_id | bigint unsigned | 联合索引 priority:1 | 所属文章 |
| user_id | bigint unsigned | index | 评论者 |
| content | varchar(500) | not null | 内容 |
| parent_id | bigint unsigned | 联合索引 priority:2 + 单独 index，可 NULL | NULL=顶级评论 |
| created_at/updated_at/deleted_at | datetime(3) | | 软删除 |

**关键技术点**

1. **两级深度限制**：回复时校验 `parent.ParentID != nil` 则拒绝（400）。不静默挂到祖父评论。
2. **跨文章挂载防护**：校验 `parent.ArticleID == articleID`，防止客户端伪造 `parent_id` 引用其他文章的评论。
3. **固定 3 次 SQL**：COUNT 顶级 → 查一页顶级 → `parent_id IN ?` 批量查回复。与数据量无关。
4. **map 分组**：避免 O(n²) 双重循环组装回复。
5. **软删除双作用域**：列表用 `Unscoped`（返回占位），计数用默认作用域（已删除不计）。
6. **删除幂等**：`FindByID` 用 `Unscoped` 能识别已删除评论，重复删除返回成功。
7. **索引最左前缀**：`ParentID` 除联合索引外单独建索引，因为 `WHERE parent_id IN ?` 跳过左列。

**端到端验证（10 个用例）**

| 分类 | 用例 | 结果 |
|------|------|------|
| 基本 | 顶级评论 / 回复 / 列表组装两级 | 全通过 |
| 校验 | 三级嵌套 400 / 跨文章挂载 400 / 回复已删除评论 404 | 全通过 |
| 权限 | 删他人评论 403 / 删自己 200 | 全通过 |
| 幂等 | 重复删除 200 | ✅ |
| **软删除** | **删除后列表保留占位（content 空、deleted=true），回复仍挂在下面；total=0 但列表有 1 条** | ✅ 设计意图 |

**本轮记录的问题（详见 troubleshooting.md #18~#23）**

| # | 问题 | 性质 |
|---|------|------|
| 18 | 评论跨文章挂载漏洞 | 设计自查发现，已加校验 |
| 19 | 两级评论结构：为什么限制深度 | 设计决策 |
| 20 | 软删除的占位问题：列表与计数作用域必须不同 | 设计要点 |
| 21 | `*uint` 与 `uint`：零值语义的取舍 | 类型设计 |
| 22 | 索引最左前缀：一个联合索引不够用 | 自查修正 |
| 23 | Go 的 JSON 对非法 UTF-8 静默替换 | 测试环境问题 |

**待办**
- [ ] 收藏模块（多对多 + 分页）
- [ ] 关注模块（自关联多对多，不能关注自己）
- [ ] 文章详情/列表的 `likes` 字段应改为从缓存读

### 2026-11-15 · 阶段 2（三）：收藏模块完成

**完成的代码（按提交顺序）**

| Commit | 内容 |
|--------|------|
| `c6db45c` | feat(favorite): 新增收藏模型与数据访问层 |
| `236f2de` | feat(favorite): 实现收藏业务层并复用文章摘要转换 |
| `6f5fd1a` | feat(favorite): 新增收藏接口并接入路由 |

**与点赞模块的对照（本模块的核心洞察）**

| 维度 | 点赞 | 收藏 |
|------|------|------|
| 公开展示计数 | ✅ 文章上显示「N 赞」 | ❌ 不显示 |
| Redis 缓存 | ✅ 有 | ❌ 无 |
| 冗余计数字段 | ✅ `articles.likes` | ❌ 无 |
| 访问模式 | 高频读（每个文章列表都要读计数） | 低频（只有「我的收藏」页） |

**结论**：不是所有功能都需要缓存。判断依据是**访问模式**，不是「用了 Redis 显得高级」。

**接口设计**

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | /api/articles/:id/favorite | 收藏（幂等） |
| DELETE | /api/articles/:id/favorite | 取消（幂等） |
| GET | /api/articles/:id/favorite | 查询状态 |
| GET | /api/users/me/favorites | 我的收藏列表（分页） |

**关键技术点**

1. **JOIN 一次查完**：`favorites JOIN articles`，同时完成分页、排序、关联，避免两步查询的排序混乱。
2. **按 `favorites.created_at` 排序**：用户想看「最近收藏的」而非「最近发布的」。
3. **JOIN 带 `articles.deleted_at IS NULL`**：文章软删除后从列表消失，但收藏记录保留（文章恢复后关系自动恢复）。
4. **`Scan` 后手动补关联**：GORM 的 `Preload` 对 `Scan` 无效，需用 `FindByIDs` 再查一次补标签与作者。
5. **map 还原顺序**：`WHERE id IN (?)` 不保证返回顺序，必须按 ID 建 map 再按原始顺序组装。
6. **路径用 `me` 而非 `:id`**：从设计上消除越权面，比依赖校验更可靠。

**端到端验证（12 个用例）**

| 分类 | 用例 | 结果 |
|------|------|------|
| 基本 | 收藏 / 重复收藏 / 查询状态 / 取消 / 重复取消 | 全通过（幂等） |
| 列表 | **按收藏时间倒序**（后收藏的旧文章排在前面）/ 标签与作者补全 | ✅ |
| 隔离 | bob 的收藏列表为空 | ✅ |
| 边界 | 收藏不存在的文章 404 / 未登录 401 | ✅ |
| **软删除** | **文章删除后从收藏列表消失，但 `favorites` 记录仍在库中** | ✅ |

**本轮记录的问题（详见 troubleshooting.md #24~#26）**

| # | 问题 | 性质 |
|---|------|------|
| 24 | GORM 的 Preload 对 Scan 无效 | 框架限制，需手动补关联 |
| 25 | 「我的收藏」为什么用 `/users/me` 而非 `/users/:id` | 设计决策 |
| 26 | 软删除的文章如何处理已存在的关联记录 | 设计决策 |

**待办**
- [ ] 关注模块（自关联多对多，不能关注自己）
- [ ] 文章详情/列表的 `likes` 字段应改为从缓存读

### 2026-11-15 · 阶段 2（四）：关注模块完成 —— 阶段 2 全部结束

**完成的代码（按提交顺序）**

| Commit | 内容 |
|--------|------|
| `342f203` | feat(follow): 新增关注模型与数据访问层 |
| `2be7112` | feat(follow): 实现关注业务层并统一分页归一化 |
| `a4544bc` | feat(follow): 新增关注接口与可选鉴权中间件 |

**表结构（自关联）**

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | bigint unsigned | PK | 主键 |
| follower_id | bigint unsigned | 联合唯一索引 priority:1 | 关注者（主动方） |
| following_id | bigint unsigned | 联合唯一索引 priority:2 + **单独 index** | 被关注者（被动方） |
| created_at | datetime(3) | index | 关注时间 |

> `following_id` 单独建索引：查粉丝是 `WHERE following_id = ?`，跳过联合索引左列，违反最左前缀。

**接口权限划分**

| 接口 | 鉴权 | 理由 |
|------|------|------|
| `POST /users/:id/follow` | 需登录 | 必须有「我」这个主体 |
| `DELETE /users/:id/follow` | 需登录 | 同上 |
| `GET /users/:id/following` | 公开 | 社交产品核心是让人看到连接关系 |
| `GET /users/:id/followers` | 公开 | 同上 |
| `GET /users/:id`（主页） | **可选鉴权** | 公开数据，但登录后额外返回 `is_following` |

**关键技术点**

1. **自关联用显式中间表**：不用 `many2many`，因为它无法表达方向性（A→B 与 B→A 是两条独立记录），且列名冲突需额外配置。
2. **`listByDirection` 参数化**：关注/粉丝两个方向的 SQL 完全对称（只有两列互换），抽成一个函数避免「改一忘一」。
3. **不能关注自己**：服务端兜底，前端禁用只是体验优化。返回 400（请求不合法）而非 403（权限不足）。
4. **`OptionalAuthMiddleware`**：token 无效时不 Abort，降级为未登录。公开内容不该因凭证过期被挡住。
5. **先校验用户存在**：否则查不存在的 ID 返回空列表，客户端无法区分「用户不存在」与「没关注任何人」。
6. **`normalizePaging` 统一**：四个 service 共用一个分页归一化函数。

**端到端验证（16 个用例）**

| 分类 | 用例 | 结果 |
|------|------|------|
| 基本 | 关注 / 重复关注 / 取关 / 重复取关 | 全通过（幂等） |
| 校验 | **关注自己 400** / 关注不存在用户 404 / 查不存在用户的列表 404 | 全通过 |
| 列表 | 关注列表 / 粉丝列表（含关注时间）/ 互相关注 | 全通过 |
| 主页 | **已登录 `is_following: true`** / **未登录 `false` 但可访问** | ✅ |
| **可选鉴权** | **无效 token 访问主页 200（降级）** / 无效 token 访问关注接口 401 | ✅ 核心验证 |
| 鉴权 | 未登录关注 401 | ✅ |

**本轮记录的问题（详见 troubleshooting.md #27~#30）**

| # | 问题 | 性质 |
|---|------|------|
| 27 | 自关联多对多：为什么不用 GORM 的 many2many | 设计决策 |
| 28 | 可选鉴权：公开接口如何兼顾登录态 | 设计决策 |
| 29 | 业务规则校验为什么必须在服务端 | 安全原则 |
| 30 | 返回 400 还是 403：语义区分 | API 设计 |

**阶段 2 总结**

| 模块 | Commits | 用例数 | 核心考点 |
|------|---------|--------|---------|
| 点赞 | 3 | 15 | Redis 缓存、幂等、并发唯一索引 |
| 评论 | 3 | 10 | 树形结构、软删除、跨资源校验 |
| 收藏 | 3 | 12 | JOIN 派生字段、缓存取舍、路径设计 |
| 关注 | 3 | 16 | 自关联、可选鉴权、业务规则校验 |
| **合计** | **12** | **53** | |

**待办**
- [ ] 文章详情/列表的 `likes` 字段应改为从缓存读（当前读 `articles.likes`，与 Redis 可能短暂不一致）
- [ ] 阶段 3：汇率模块改造
- [ ] 阶段 4：单元测试、Swagger、Docker、CI、README

### 2026-11-16 · 阶段 3：汇率模块完成

**用户决策**：
1. 汇率精度改用 **DECIMAL + shopspring/decimal 库**
2. 路径改为短横线 `/exchange-rates`
3. 数据源改为**定时拉取外部 API + 落库**（原方案是手工录入）

**为什么改数据源**
原需求写「手工录入，无外部数据源」，理由是零依赖。但这导致：
- 演示时表是空的，换算接口全返回 404
- 「汇率数据哪来的」这个问题答不了
- 一个汇率项目没有真实汇率，模块显得凑数

改为定时拉取后，外部依赖放在**写入侧**而非读取侧——第三方挂了不影响用户查询。

**完成的代码（按提交顺序）**

| Commit | 内容 |
|--------|------|
| `8a11cd1` | feat(exchange): 实现汇率业务层含精确换算与缓存 |
| `19151a6` | feat(fetcher): 新增汇率定时拉取任务 |
| `aae2cce` | feat(exchange): 新增汇率接口层与错误映射 |
| `4387752` | refactor(exchange): 汇率路径改短横线并接入定时拉取 |

**架构**

```
定时任务（每小时）
    ↓ GET api.frankfurter.dev
外部汇率 API（欧洲央行数据，无需 key）
    ↓ 解析为 decimal
MySQL exchange_rates（DECIMAL(20,8) + 联合唯一索引去重）
    ↓ 查询时回填
Redis exchange:rate:{from}:{to}（TTL 10min + 抖动）
    ↓
客户端查询（不碰外部 API）
```

**表结构**

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | bigint unsigned | PK | 主键 |
| from_currency | varchar(8) | 联合唯一索引 priority:1 | 源币种 |
| to_currency | varchar(8) | 联合唯一索引 priority:2 | 目标币种 |
| rate | **decimal(20,8)** | not null | 汇率（精确十进制） |
| date | datetime(3) | 联合唯一索引 priority:3 | **汇率生效日**（非拉取时刻） |

**接口**

| 方法 | 路径 | 鉴权 | 说明 |
|------|------|------|------|
| GET | /api/exchange-rates | 否 | 汇率列表（分页 + 币种筛选） |
| GET | /api/exchange-rates/convert | 否 | 货币换算 |
| POST | /api/exchange-rates | 是 | 手工录入（兜底） |

**关键技术点**

1. **三层绕开 float64**：DTO 用 string 接收 → `decimal.NewFromString` 解析 → `DECIMAL(20,8)` 存储。
2. **外部 API 的 rates 用 `json.RawMessage`**：`map[string]float64` 会在解析阶段丢精度。
3. **定时任务用 Ticker 而非 Sleep**：避免间隔漂移；启动时立即拉一次避免空表。
4. **拉取失败只记日志**：外部依赖故障隔离在后台任务，不影响主服务。
5. **HTTP 超时 + 响应体上限**：`Timeout: 30s` 防 goroutine 永久阻塞，`LimitReader 1MB` 防异常响应撑爆内存。
6. **联合唯一索引去重**：`(from, to, date)`，Date 存生效日而非拉取时刻。
7. **缓存复合值 `"rate|unix"`**：换算响应需要 `rate_date`，只缓存数值会导致命中后仍要查库。
8. **`InvalidateAll` 用 SCAN**：KEYS 是 O(N) 阻塞命令。

**端到端验证（14 个用例，含真实外部 API 调用）**

| 分类 | 用例 | 结果 |
|------|------|------|
| **真实拉取** | 启动后从 frankfurter 拉取 29 条汇率入库 | ✅ `29 new, 0 skipped` |
| **精度** | 入库值 `7.84600000`（非 `7.8460000000000001`） | ✅ |
| 列表 | 分页 / 按币种筛选 | ✅ |
| **换算** | USD→CNY 100 = `667.19`（精确） | ✅ |
| 缓存 | `6.6719\|1794528000`，TTL 572s（600±60） | ✅ |
| 校验 | 同币种 400 / 不存在币种对 404 / 非法金额 400 / 负数 400 | ✅ |
| 录入 | 手工录入 201 / 未登录 401 / 负汇率 400 | ✅ |
| **去重** | **重启后 `0 new, 29 skipped`，总数仍 30** | ✅ |

**本轮记录的问题（详见 troubleshooting.md #31~#34）**

| # | 问题 | 性质 |
|---|------|------|
| 31 | float64 存汇率导致精度丢失 | 设计缺陷，已修复 |
| 32 | 定时拉取：外部依赖必须放在写入侧 | 架构决策 |
| 33 | 定时任务的幂等：唯一索引去重 | 设计要点 |
| 34 | 内部错误码与 HTTP 状态码的双轨设计 | API 设计 |

**文档修正**
- `requirements.md`：H-3 改为「手工补录兜底」，新增 H-4「自动拉取」；数据源决策与技术选型表同步更新；风险表改为「外部 API 不可用」的应对策略。

**待办**
- [ ] 文章详情/列表的 `likes` 字段应改为从缓存读（与 Redis 可能短暂不一致）
- [ ] 阶段 4：单元测试、Swagger、Docker、CI、README

### 2026-11-17 · 阶段 4（一）：测试体系完成

**用户决策**：测试范围 = service 单元测试（mock）+ repository 集成测试（真库）；部署 = Docker + docker-compose 全套。

**测试金字塔**

```
        /\
       /  \    E2E（手动 curl，67 个用例，阶段 1~3 已完成）
      /____\
     /      \  集成测试（47 个，真实 MySQL，130 秒）
    /________\
   /          \ 单元测试（65 个，mock，3 秒）
  /____________\
```

**完成的代码（按提交顺序）**

| Commit | 内容 |
|--------|------|
| `6d7f027` | test(services): 新增 repository 接口的测试替身 |
| `72e1b78` | test(auth): 认证服务单元测试（7 个） |
| `7dea954` | test(article): 文章服务单元测试（12 个） |
| `5f0128b` | test(like): 点赞服务单元测试（10 个，含 Redis 降级） |
| `db3c8b8` | test(comment): 评论服务单元测试（14 个） |
| `596ea82` | test(follow): 关注服务单元测试（12 个） |
| `b235fca` | test(exchange): 汇率服务单元测试（14 个） |
| `7605d15` | test(repositories): 集成测试基础设施 |
| `a481cf3` | test(repositories): 点赞仓库集成测试（10 个） |
| `51ff314` | test(repositories): 评论仓库集成测试（13 个） |
| `394c98e` | test(repositories): 收藏仓库集成测试（10 个） |
| `5db8dbf` | test(repositories): 汇率仓库集成测试（10 个） |
| `3089c9b` | test(repositories): 文章与关注仓库集成测试（24 个） |

**测试结果**

```
ok  	exchangeapp/services	      3.353s    (65 个测试)
ok  	exchangeapp/repositories	129.771s  (47 个测试)
132 个测试函数通过（含子测试）
```

**关键技术点**

1. **外部测试包**（`package services_test`）：强制验证公开 API 是否够用，避免测试耦合内部实现。
2. **手写 mock**：接口方法少时比 mockgen 更直观，且可定制行为（`forceDuplicateOnCreate` 模拟并发竞态）。
3. **miniredis**：`likeService` 依赖具体 `*redis.Client` 而非接口，用纯 Go 内存 Redis 而非改造生产代码。还能 `mr.Close()` 模拟故障验证降级。
4. **真实 MySQL**：联合唯一索引、`GREATEST`、`DECIMAL` 精度都依赖 MySQL 特有行为。
5. **`t.Skip` 而非失败**：`TEST_DB_DSN` 未设置时跳过集成测试。
6. **断言「不写库」**：安全测试不仅要验证返回错误，还要验证副作用没发生。

**最有价值的测试**

| 测试 | 证明了什么 |
|------|-----------|
| `TestLikeRepo_ConcurrentLikes` | 20 并发点赞只有 1 次成功，其余被唯一索引拒绝，计数为 1 |
| `TestLike_RedisDownDegrades` | 关闭 miniredis 后功能仍可用（降级读库） |
| `TestCommentRepo_ListTopLevel_ExcludesDeletedFromTotal` | 软删除双作用域：列表含占位、计数不含 |
| `TestFavoriteRepo_ListByUser_OrderedByFavoritedAt` | 刻意构造相反顺序，区分「按收藏时间」与「按发布时间」 |
| `TestArticleRepo_UpdateWithTags_DoesNotTouchLikes` | `Select` 限定字段，更新不清零点赞数 |
| `TestConvert_PrecisionIsExact` | 7 种精度场景，结果精确到 2 位小数 |

**本轮记录的问题（详见 troubleshooting.md #35~#38）**

| # | 问题 | 性质 |
|---|------|------|
| 35 | mock 不忠实于真实实现，测试就成了自欺欺人 | 测试设计缺陷 |
| 36 | 测试数据的选择会决定测试是否有意义 | 测试设计方法 |
| 37 | DECIMAL 会规范化尾随零，测试要用数值比较 | 断言方法错误 |
| 38 | Go 的常量折叠让浮点精度演示失效 | 语言特性 |

**测试带来的三个真实发现**

1. **mock 必须模拟双作用域**：评论的列表用 `Unscoped`、计数用默认作用域。mock 图省事用一个循环，测试立刻失败——反过来证明了这条设计是真实存在的。
2. **DECIMAL 规范化尾随零**：`"160.0"` 读出是 `"160"`，字符串比较失败。改用 `decimal.Equal()` 后通过，也确认了字段确实是数值类型而非字符串。
3. **`LIKE '%Go%'` 会匹配 `goroutine`**：关键词测试数据选得不好，两篇文章都命中。改用互不包含的词后正确。

**待办**
- [ ] Docker 多阶段构建 + docker-compose
- [ ] Swagger 文档
- [ ] CI 流水线
- [ ] README

### 2026-11-18 · 阶段 4（二）：容器化、API 文档、CI、README 完成

**完成的代码（按提交顺序）**

| Commit | 内容 |
|--------|------|
| `f66c01e` | chore(docker): 多阶段构建与 compose 编排 |
| `fab0541` | docs(swagger): 接入 swaggo 自动生成 API 文档 |
| `5a00ea1` | ci: 新增 GitHub Actions 流水线 |
| `2542b1a` | docs: 新增 README 项目门面 |

**1. Docker（`f66c01e`）**

**遇到的真实问题**：`config.yml` 写死 `127.0.0.1`/`localhost`，容器内连不到 `mysql`/`redis` 服务。

**解法**：Viper 环境变量覆盖。

```go
viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
viper.AutomaticEnv()
// 显式绑定，让「哪些配置支持覆盖」一目了然
envBindings := map[string]string{
    "database.host": "DB_HOST",
    "redis.addr":    "REDIS_ADDR",
    ...
}
```

**验证方式**：`DB_HOST=invalid-host-for-test go run .` → 报 `lookup invalid-host-for-test: no such host`，证明环境变量确实覆盖了配置文件。

**Dockerfile 的六个要点**：

| 要点 | 原因 |
|------|------|
| 多阶段构建 | 镜像从 800MB+ 降到 ~20MB |
| 先 `COPY go.mod go.sum` 再 `COPY . .` | 层缓存：改代码不必重下依赖 |
| `CGO_ENABLED=0` | 静态链接，可跑在 alpine |
| `-ldflags="-s -w"` + `-trimpath` | 减体积 + 构建可复现 |
| 装 `ca-certificates` + `tzdata` | 不加会因 HTTPS 证书/时区数据缺失而失败 |
| 非 root 用户运行 | 容器安全基本要求 |

**compose 的三个要点**：`depends_on` 用 `service_healthy`（MySQL 启动后还需时间就绪）、端口只绑 `127.0.0.1`、数据卷持久化。

**2. Swagger（`fab0541`）**

用代码注解（swaggo）而非手写 yaml——注解与 handler 同文件，改接口不易忘记更新。

**生成物放 `api/` 而非 `docs/`**：`docs/` 已被人工编写的 Markdown 占用，自动生成物与手写文档应分目录，避免误改生成文件。

**注解的关键写法**：

```go
//	@Success	201	{object}	dto.Response{data=dto.ArticleResponse}
```

嵌套语法让 `data` 字段的具体结构可见，而非 `object{}`。

生成命令必须带 `--parseDependency`，否则跨包类型（如 `dto.Response`）解析失败。

**验证结果**：26 个接口、25 个数据模型、BearerAuth 安全定义全部正确。

**3. CI（`5a00ea1`）**

四个并行任务：lint / unit-test / integration-test / docker-build。

**CI 立刻抓到两个真实问题**：

| 问题 | 详情 |
|------|------|
| `go.mod` 不整洁 | 5 个直接依赖被误标 `// indirect`（miniredis/testify/swaggo），此前一直未发现 |
| 7 个文件未格式化 | 结构体 tag 对齐问题，`gofmt -l` 抓出 |

**这就是 CI 的价值**：把「靠人记得做的事」变成「自动化强制」。

**其他设计**：`concurrency` 取消同分支重复运行；集成测试用 GitHub Actions service container 起 MySQL 并显式循环等待；单元与集成测试均开 `-race`（项目有 20 并发测试）。

**本地模拟 CI 结果**：全部通过，`-race` 下单元测试 41 秒、集成测试 115 秒，service 层覆盖率 64.1%。

**4. README（`2542b1a`）**

核心数据全部实际统计（无估算）：4,444 行生产代码 / 3,671 行测试 / 132 个测试 / 26 个接口 / 9 张表 / 64.1% 覆盖率。

快速开始的三个 curl 示例全部实际执行验证通过。

「值得一看的问题档案」精选 8 个问题——这是给面试官看的差异化内容。

**阶段 4 总结**

| 模块 | Commit | 产出 |
|------|--------|------|
| 测试 | 13 个 | 132 个测试（65 单元 + 47 集成） |
| Docker | 1 个 | 多阶段构建 + compose 编排 |
| Swagger | 1 个 | 26 接口的交互式文档 |
| CI | 1 个 | 四任务并行流水线 |
| README | 1 个 | 项目门面 |

**待办**
- [ ] 用户操作项：启动 Docker Desktop 后实际构建镜像验证
- [ ] 用户操作项：轮换曾泄露到 git 历史的数据库密码
- [ ] 可选优化：文章详情/列表的 `likes` 字段改为从缓存读

### 2026-11-19 · 阶段 5：个人中心、通知系统与楼内互评

**用户需求**：
1. 点击头像进入个人简介，可改名、查看自己发的/点赞的/评论的/收藏的文章、关注与粉丝
2. 接收评论通知（异步）
3. 评论区支持「楼内互评」：可以有多个楼层，楼里不能起楼，层与层之间可互相回复并显示「回复了哪一条」

**用户决策**：通知用轮询；四类通知全要；改名后历史内容跟着变。

**完成的代码（按提交顺序）**

| Commit | 内容 |
|--------|------|
| `5938323` | feat(model): 个人简介、评论楼内互评与通知模型 |
| `643b39b` | feat(notification): 通知 DTO 与数据访问层 |
| `f23467b` | feat(profile): 个人资料服务与「我的内容」查询 |
| `735f3cb` | feat(notification): 通知业务层 |
| （本轮） | feat(comment): 楼内互评并接入个人中心与通知接口 |
| `26aa180` | feat(web): 个人中心、通知中心与楼内互评交互 |

**表结构变化**

| 表 | 变化 |
|----|------|
| `users` | 加 `bio varchar(200)` |
| `comments` | 加 `reply_to_id`（指向被回复的评论）+ 外键指向 `comments` 表自己 |
| `notifications` | **新建**：recipient_id / actor_id / type / article_id / comment_id / is_read |

**楼层结构（核心设计）**

```
1F  id=1  parent_id=NULL  reply_to_id=NULL    ← 楼主
    id=2  parent_id=1     reply_to_id=1       ← bob 回复楼主
    id=3  parent_id=1     reply_to_id=2       ← alice 回复 bob（同一楼）
```

两个字段分工：`parent_id` 决定属于哪一楼（服务端推导），`reply_to_id` 决定回复楼里哪一条（客户端指定）。

**服务端的楼层推导**：

```go
floorID := target.ID
if target.ParentID != nil {
    floorID = *target.ParentID   // 回复的是回复 → 取它所属的楼层
}
```

**这保证了「楼里不能再起楼」是结构上的性质，而非靠校验拦截。**

**新增接口（12 个）**

| 模块 | 接口 |
|------|------|
| 个人中心 | `GET/PUT /users/me`、`GET /users/me/{articles,likes,comments}` |
| 通知 | `GET /notifications`、`GET /notifications/unread-count`、`PUT /notifications/{id}/read`、`PUT /notifications/read-all` |

**关键技术点**

1. **外键推断陷阱**：`ReplyTo *User` 让 GORM 建出指向 users 表的外键，必须改成 `*Comment`。
2. **接口隔离**：`NotificationCreator` 只含 `Notify` 一个方法，供 comment/like/follow 依赖。
3. **异步通知**：goroutine 写库 + 失败只记日志，不影响评论主流程。
4. **中文截断**：`utf8.RuneCountInString` 而非 `len()`，按字节切会出乱码。
5. **GORM 零值陷阱**：`Preload` 在关联不存在时留零值结构体，判空要用 `ID != 0` 而非 `!= nil`。
6. **权限写进查询**：`MarkRead` 的 WHERE 带 `recipient_id`，越权改他人通知返回 404。

**端到端验证**

| 用例 | 结果 |
|------|------|
| 个人资料（含五项统计） | ✅ |
| 改名 + 改简介 | ✅ |
| 我的文章 / 点赞 / 评论 | ✅ |
| **楼内三层互评（parent_id 全为 1）** | ✅ |
| **互相回复各自收到 reply 通知** | ✅ |
| 标记已读 → 未读数归零 | ✅ |
| **越权标记他人通知 → 404** | ✅ |
| 前端页面与新接口契约 | ✅ |

**本轮记录的问题（详见 troubleshooting.md #39~#41）**

| # | 问题 | 性质 |
|---|------|------|
| 39 | GORM 关联推断错误导致外键指向错误的表 | **真实 bug，运行时才暴露** |
| 40 | 评论楼层结构：parent_id 与 reply_to_id 的分工 | 设计决策 |
| 41 | 通知系统的三个设计取舍 | 设计决策 |

**已知未完成**
- 点赞、关注尚未触发通知（`LikeService`/`FollowService` 的构造函数还没注入 notifier）
- 前端 mock 的通知是空列表，离线演示看不到通知效果

**待办**
- [ ] 给 like/follow service 接入通知
- [ ] 补通知相关单元测试
- [ ] 更新 Swagger 文档（新增 12 个接口）
- [ ] 更新 frontend-api-guide 与 architecture

### 2026-11-28 · 阶段 6：生产化改造与部署

**用户需求**：准备上线，有 2 核 2G 服务器和已解析的域名。

**上线前审查发现的问题（6 个阻断项）**

| # | 问题 | 后果 |
|---|------|------|
| 1 | Gin 始终 debug 模式 | 打印全部路由、性能差 |
| 2 | 无限流 | 登录接口可被暴力破解 |
| 3 | 无优雅关闭 | 发版时硬切断在途请求 |
| 4 | 无健康检查 | 无法判断服务是否真活着 |
| 5 | 日志只输出 stdout | 容器重启后日志丢失 |
| 6 | 数据库密码在 git 历史 | 已泄露到公网 |

**完成的代码（按提交顺序）**

| Commit | 内容 |
|--------|------|
| `4d317e6` | feat(prod): 运行模式、优雅关闭、限流、健康检查 |
| `fab27a8` | feat(prod): 日志落盘与请求体限制 |
| `51af000` | feat(deploy): 生产部署配置与自动化脚本 |

**生产化改造清单**

| 项 | 实现 |
|----|------|
| 运行模式 | 默认 `release`，需调试时用 `GIN_MODE=debug` 显式开启 |
| 优雅关闭 | 收到 SIGTERM 后停止接收新请求，最多等 15 秒 |
| HTTP 超时 | ReadHeader 10s / Read 30s / Write 60s / Idle 120s |
| 限流 | Redis 固定窗口：认证 10 次/分、写操作 60 次/分、读不限 |
| 健康检查 | `/healthz`：数据库挂 → 503，Redis 挂 → 200 但标记 degraded |
| 日志 | 落盘 + 按 10MB 轮转，保留 5 个；开发双写 stdout |
| 请求体限制 | 全局 1MB |
| 密码强度 | 6 位 → 8 位 |
| 可信代理 | `SetTrustedProxies(["127.0.0.1"])` 防 X-Forwarded-For 伪造 |

**部署架构**

```
用户 → HTTPS :443 → Nginx（SSL 终止、gzip、边缘限流 30r/s）
                        ↓ HTTP 127.0.0.1:3000
                   Docker Compose
                   ├── app    （300M 上限）
                   ├── mysql  （700M 上限，buffer pool 256M）
                   └── redis  （200M 上限，maxmemory 128mb + LRU）
```

**部署文件**

| 文件 | 用途 |
|------|------|
| `docker-compose.prod.yml` | 生产编排，内存限制 + MySQL/Redis 调优 |
| `deploy/nginx.conf` | 反向代理、HTTPS、gzip、缓存、限流 |
| `deploy/setup-server.sh` | 服务器一键初始化（Docker、防火墙、swap、Nginx、Certbot） |
| `deploy/deploy.sh` | 发版脚本，带健康检查 + 自动回滚 |
| `docs/deployment.md` | 完整部署文档（6 章 + 上线检查清单） |

**安全事件处理：数据库密码泄露**

上线前自查发现密码曾在 commit `ebf838e` 被提交并推送到 GitHub。完整处理：

1. **轮换密码**（唯一真正有效的措施）
2. `git filter-branch` 重写历史，替换密码为 `REDACTED`
3. 清理 `refs/original/` + reflog + `git gc --prune=now`
4. 强推远程
5. 批量更新文档中 81 处失效的 commit hash 引用

**代价**：所有 commit hash 变更，文档需批量更新（已用脚本完成并验证全部 hash 真实存在）。

**验证结果**

| 项 | 结果 |
|----|------|
| release 模式 | ✅ 日志显示 `mode=release` |
| 健康检查 | ✅ `{"database":"ok","redis":"ok","status":"ok"}` |
| 限流（认证） | ✅ 前 10 次 401，第 11 次 429 + `Retry-After: 55` |
| 请求体限制 | ✅ 2MB 请求返回 413 |
| 密码强度 | ✅ 6 位密码被拒绝 |
| 日志落盘 | ✅ `logs/app.log` 含文件名行号 |
| compose 语法 | ✅ `docker compose config` 通过 |
| 脚本语法 | ✅ `bash -n` 通过 |
| 文档 hash | ✅ 全部真实存在 |

**本轮记录的问题（详见 troubleshooting.md #42~#44）**

| # | 问题 | 性质 |
|---|------|------|
| 42 | 数据库密码泄露到 git 历史的完整处理流程 | **安全事件** |
| 43 | Gin 默认信任所有代理，X-Forwarded-For 可伪造绕过限流 | **安全漏洞** |
| 44 | 2G 内存跑三个服务必须限制内存 | 部署经验 |

**待办**
- [ ] 用户在服务器上实际执行部署并验证
- [ ] 可选：like/follow 接入通知
- [ ] 可选：补通知相关单元测试

### 2026-11-29 · 阶段 7：性能压测

**动机**：面试官必问「QPS 多少、压测过吗」。此前只有功能验证，没有任何性能数据。

**工具**：`hey`（Go 编写，输出清晰），封装成 `deploy/benchmark.sh`。

**实测结果（本地，50 并发，3000 请求，0 错误）**

| 接口 | QPS | P50 | P95 | P99 |
|------|-----|-----|-----|-----|
| 文章列表（分页 + Preload） | 5,014 | 7.6ms | 22.2ms | 30.4ms |
| 文章详情 | 6,093 | 5.5ms | 20.3ms | 31.8ms |
| 汇率列表（无缓存） | 10,916 | 2.8ms | 13.8ms | 20.4ms |
| **汇率换算（命中缓存）** | **19,672** | **1.8ms** | **4.7ms** | **9.0ms** |

**缓存收益对照**

| | 无缓存 | 有缓存 | 提升 |
|--|--------|--------|------|
| QPS | 10,916 | 19,672 | +80% |
| P95 | 13.8ms | 4.7ms | 快 2.9 倍 |

**踩到的坑：对照实验设计错误**

第一次想测缓存收益，做法是「清空 Redis → 压测 → 预热 → 再压测」。两次结果差异很小（13400 vs 20767），因为**清空后第一个请求就把缓存回填了，剩下 1999 个请求都命中缓存**——测的根本不是「无缓存」路径。

**正确做法**：对比同模块下「有缓存」和「无缓存」的两个不同接口（汇率列表 vs 汇率换算），才是干净的对照。

**数据诚实性说明**

README 里明确标注：这些是**本地压测（压测工具与服务同机）**，请求不经过网络，开发机性能也强于 2核2G 服务器。价值在于**相对比较**（缓存收益、改代码前后），不是绝对性能承诺。部署后应从本地压远程，那才是可引用的数字。

**产出**
- `deploy/benchmark.sh`：一条命令跑四类接口的压测
- README 新增「性能」章节：方法、结果、缓存对照、数据说明、已知限制
- interview-notes 新增知识点：怎么测、怎么看、怎么讲，含自己踩的坑

### 2026-11-29 · 上线前修复：删除清理与评论/通知边界

**上线前审查发现的 2 个 bug + 1 个设计缺口**

| # | 问题 | 严重性 |
|---|------|--------|
| 1 | 删除文章只软删除本身，点赞/评论/收藏/标签关联成为孤儿数据 | 高 |
| 2 | 已删除文章的评论列表仍返回 200（Create 校验了、List 漏了） | 中 |
| 3 | 通知引用已删除文章，`article_title` 为空但 `article_id` 仍在 → 前端死链 | 中 |

**修复内容**

1. `ArticleRepository.Delete` 改为事务内级联清理：
   - 点赞/收藏/评论/标签关联 → 硬删除
   - 通知 → 保留记录，`article_id`/`comment_id` 置 NULL
   - 踩了三个外键坑（详见 troubleshooting #45）：通知外键 RESTRICT、
     评论自关联、MySQL Error 1093
2. `CommentService.List` 补文章存在性校验，返回 404 而非空列表
3. 通知 DTO 加 `article_deleted` 字段，前端据此刻断是否渲染跳转链接

**回归测试**

- `TestList_ArticleNotFound`：评论列表对不存在文章返回 404
- `TestArticleRepo_Delete_CleansUpRelations`：验证四类关联清理 + 通知引用置空
- `TestArticleRepo_Delete_NotFound` / `_Idempotent`：删除边界

**发现的测试基础设施缺口**：`setup_test.go` 的 AutoMigrate 和清表列表漏了
`Notification` 表，导致集成测试报「Table doesn't exist」。已补上。

**上线前审查的价值**：这三个问题在正常开发流程中都不会被发现——
没人会去删文章、没人会通过已知 URL 访问已删除文章的评论。
只有站在「上线后用户会怎么用」的角度审查，才能暴露。

**待办（不阻塞上线）**
- [ ] like/follow 接入通知
- [ ] 通知的单元测试

### 2026-11-29 · 阶段 8：like/follow 接入通知 + 通知单元测试

**补齐最后两个功能缺口**

1. **like/follow 接入通知**：
   - LikeService 注入 ArticleRepository（拿文章作者）+ NotificationCreator
   - FollowService 注入 NotificationCreator
   - 点赞 → 通知文章作者（type=like）；关注 → 通知被关注者（type=follow）
   - 只有「真正的新点赞/新关注」才通知，重复操作（ErrDuplicateKey）不重复通知

2. **通知单元测试（8 个）**：
   - Notify 跳过自己通知自己（同步路径，精确断言）
   - Notify 异步创建（用 Eventually 轮询等待 goroutine）
   - UnreadCount / List 返回未读数 / List UnreadOnly 过滤
   - MarkRead / MarkAllRead / 越权标记返回 ErrNotificationNotFound
   - List 的文章已删除标记（article_deleted）

**测试基础设施改动**：mockNotifyRepo 加 sync.Mutex——通知的 Notify 用 goroutine
异步写库，测试里与主 goroutine 并发访问 items，不加锁 `go test -race` 会报数据竞争。

**端到端验证**：
- bob 点赞 alice 的文章 → alice 收到 type=like 通知 ✅
- 新用户关注 alice → alice 收到 type=follow 通知（article_id=None）✅
- 重复关注（bob 早已关注 alice）→ 不重复发通知 ✅

**测试规模**：132 → **145 个**（新增 8 通知 + 4 删除边界 + 1 评论 404，前两项在上一 commit）

**至此四个功能缺口全部补齐，项目功能完整。**

### 2026-12-07 · 文档全面同步

**触发**：用户要求检查文档是否与代码同步，特别是 README。

**发现的问题**：多处数字停留在更早阶段，新增功能未反映。

| 文档 | 过时内容 | 修正为 |
|------|---------|--------|
| README | 4,444 行 / 132 测试 / 64.1% 覆盖 | 6,599 行 / 145 测试 / 54.3% |
| README | 「六大功能模块」 | 八大模块（补个人中心、通知） |
| README | Swagger「26 个接口」 | 36 个 |
| README | **认证方式写成 `Bearer <token>`** | 实际 token 已含前缀，原样传 |
| README | 开发历程 4 个阶段 | 8 个阶段 |
| README | 缺监控章节、缺 frontend-api-guide 索引 | 已补 |
| architecture | 第 9 章标题「阶段 1」，文件清单缺新模块 | 全面更新 + 新增第 13 章监控 |
| requirements | 模块清单缺个人中心、通知；F/G/D 仍写 toggle | 补模块 I/J，修正为幂等 |
| frontend-api-guide | 「26 个接口」；附录位置错误 | 36 个；附录移到末尾 |
| CLAUDE.md | 测试数字、缺 monitoring 索引 | 已更新 |
| docs/README | 缺 monitoring.md | 已补 |

**一个真实的文档 bug**：README 的认证说明原写 `Authorization: Bearer <token>`，但实测 token 本身已包含 `Bearer ` 前缀，再加一次会 401。这是最容易误导使用者的错误——按原文档写代码必然失败。

**保留未改的部分**：development-journal 里阶段 4 记录的「132 个测试」等数字**保持原样**。那是历史快照，改了会让当时的状态失真。文档同步的原则是：**描述当前状态的文档要更新，记录历史过程的文档不能改**。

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
