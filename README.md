# Exchanged-blog

> 内容社区 + 汇率工具的 RESTful 后端服务 —— 基于 Go + Gin + GORM + Redis + JWT 的工程化实践项目。

[![CI](https://github.com/the-standing-aviator/Exchanged-blog/actions/workflows/ci.yml/badge.svg)](https://github.com/the-standing-aviator/Exchanged-blog/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go)
![License](https://img.shields.io/badge/license-MIT-blue)

---

## 项目简介

一个完整的社区后端，包含**认证、文章、点赞、评论、收藏、关注、个人中心、通知**八大功能模块，以及一个**自动拉取真实汇率**的工具模块。

项目从零开始按工程化流程推进：需求分析 → 架构设计 → 分层实现 → 端到端验证 → 单元/集成测试 → 性能压测 → 容器化部署 → CI → 监控告警。设计文档与问题档案完整保留在 [`docs/`](docs/)。

**核心数据**

| 指标 | 数值 |
|------|------|
| 生产代码 | 6,599 行 / 65 个文件 |
| 测试代码 | 4,182 行 / 145 个测试 |
| API 接口 | 36 个 |
| 数据库表 | 10 张 |
| service 层覆盖率 | 54.3% |
| 代码审查问题档案 | 46 个 |

---

## 技术栈

| 类别 | 技术 | 用途 |
|------|------|------|
| 语言 | Go 1.26 | — |
| Web 框架 | Gin v1.12 | 路由、中间件、参数绑定与校验 |
| ORM | GORM v1.31 + MySQL 8.0 | 数据访问、事务、关联加载 |
| 缓存 | Redis 7 (go-redis v6) | 点赞计数缓存、缓存穿透/雪崩防护 |
| 认证 | golang-jwt v5 + bcrypt | 无状态令牌、密码哈希 |
| 配置 | Viper + godotenv | 配置文件 + 环境变量覆盖 |
| 精度计算 | shopspring/decimal | 汇率与金额的精确十进制运算 |
| 文档 | swaggo | 从代码注解生成 OpenAPI 3 文档 |
| 测试 | testify + miniredis | 断言、内存 Redis |
| 压测 | hey | QPS / 延迟分位 / 错误率 |
| 监控 | Prometheus + node_exporter | 应用指标采集、10 条告警规则 |
| 部署 | Docker 多阶段构建 + docker-compose | 运行镜像仅含二进制与配置 |
| CI | GitHub Actions | 检查、测试、构建四任务并行 |

---

## 快速开始

### 方式一：Docker Compose（本地开发）

> **部署到服务器**：见 [docs/deployment.md](docs/deployment.md)。生产环境用 `docker-compose.prod.yml`（含内存限制与 MySQL/Redis 调优），前置 Nginx 做 HTTPS。



```bash
git clone git@github.com:the-standing-aviator/Exchanged-blog.git
cd Exchanged-blog

# 1. 准备环境变量
cp .env.example .env
# 编辑 .env，填入 DB_PASSWORD 和 JWT_SECRET（可用 openssl rand -hex 32 生成）

# 2. 一键启动 app + MySQL + Redis
docker compose up -d --build

# 3. 查看日志
docker compose logs -f app

# 4. 访问
#    API:     http://localhost:3000/api
#    Swagger: http://localhost:3000/swagger/index.html
```

### 方式二：本地运行

**前置条件**：Go 1.26、MySQL 8.0、Redis 7

```bash
# 1. 建库
mysql -u root -p -e "CREATE DATABASE blogdb CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"

# 2. 配置
cp .env.example .env
# 编辑 .env 填入 DB_PASSWORD、JWT_SECRET

# 3. 启动（自动迁移表结构 + 拉取汇率）
go run .
```

**验证**：

```bash
# 注册
curl -X POST http://localhost:3000/api/auth/register \
  -H "Content-Type: application/json" \
  -d '{"username":"alice","password":"secret123"}'

# 查看汇率（定时任务启动时已自动拉取）
curl "http://localhost:3000/api/exchange-rates?page_size=3"

# 货币换算
curl "http://localhost:3000/api/exchange-rates/convert?from=USD&to=CNY&amount=100"
```

---

## 功能清单

### 认证
- 注册（用户名唯一，bcrypt 哈希存储，注册即返回 token）
- 登录（**防用户名枚举**：用户不存在与密码错误返回同一错误）
- 当前用户校验

### 文章
- 创建（标签自动去重与 find-or-create，**文章+标签在同一事务内写入**）
- 列表（分页 + 关键词搜索 + 标签筛选）
- 详情、更新、删除（**归属校验**：仅作者本人可改删）
- 软删除

### 点赞
- RESTful 三件套（`POST`/`DELETE`/`GET /articles/:id/like`）
- **幂等**：重复点赞不重复计数
- **并发安全**：联合唯一索引原子裁决（20 并发实测仅 1 次成功）
- **Redis 缓存**：Cache-Aside 失效模式 + 穿透/雪崩防护 + 故障降级

### 评论
- **楼层 + 楼内互评**：`parent_id` 决定所属楼层（服务端推导），`reply_to_id` 决定回复对象（客户端指定），使「楼里不能起楼」成为结构约束而非运行时校验
- **四道校验**：文章存在、被回复评论存在且未删除、同一文章、禁止跨文章挂载
- 软删除保留占位（维持对话完整，`total` 不含已删除）
- 删除文章时级联清理评论（含软删除的）

### 收藏
- 幂等收藏/取消
- 我的收藏列表（**按收藏时间倒序**，非文章发布时间）
- 已删除文章自动从列表排除

### 关注
- 关注/取关（**不能关注自己**，服务端兜底）
- 关注列表 / 粉丝列表（公开，**自关联方向性**）
- 用户主页（可选鉴权：未登录可看，登录后返回 `is_following`）

### 个人中心
- 完整资料（文章/关注/粉丝/点赞/收藏五项统计）
- 修改用户名与简介（**改名后历史内容自动显示新名字**，因作者名是查询时关联出来的，非冗余存储）
- 我的文章 / 我的点赞 / 我的评论 / 我的收藏 / 我的关注 / 我的粉丝

### 通知
- 四类通知：文章被评论、评论被回复、文章被点赞、被关注
- **异步写入** + 失败只记日志，不影响评论/点赞/关注主流程
- 轮询未读数（30 秒），列表自带未读计数
- 文章删除后通知保留但标记 `article_deleted`，前端不渲染死链

### 汇率
- **定时任务**每小时从 [frankfurter.dev](https://frankfurter.dev)（欧洲央行数据）拉取
- **DECIMAL(20,8) + decimal.Decimal**：全程不经过 `float64`，金额换算精确无误差
- 货币换算、汇率列表、手工录入兜底
- 联合唯一索引去重（同币种对同日期仅一条）

---

## 架构设计

### 分层结构

```
router → controller → service → repository → model
                ↓
              dto（API 形状）
                ↓
            fetcher（定时任务）
```

| 层 | 职责 | 不做什么 |
|----|------|---------|
| **router** | 依赖装配（唯一装配点）、路由注册、鉴权分组 | 业务逻辑 |
| **controller** | 参数绑定、调用 service、错误映射为 HTTP 状态 | 业务规则、数据库访问 |
| **service** | 业务规则：事务、归属校验、幂等、缓存策略、model→DTO | `import gorm`、`import net/http` |
| **repository** | 数据访问，把 ORM 错误翻译为领域错误 | 业务判断 |
| **model** | 只有 gorm 标签 | binding、json 暴露、业务逻辑 |
| **dto** | API 请求/响应形状 + binding 校验 | 数据库逻辑 |

**依赖倒置**：service 依赖 repository **接口**，controller 依赖 service **接口**。因此单元测试可逐层替换为 mock，无需真实数据库。

### 关键设计决策

| 决策 | 理由 |
|------|------|
| **统一响应** `{code, message, data}` | HTTP 状态码语义固定且数量有限，业务错误需要更细区分；code 前三位对齐 HTTP 状态 |
| **页码分页**（非游标） | 博客列表需跳页与总数；游标分页留给未来的关注流 |
| **超限分页截断**（非报错） | `page_size=99999` 是资源耗尽攻击，截断既保护服务端又不打断正常用户 |
| **Cache-Aside 删除缓存**（非更新） | 并发下两个 `SET` 顺序不确定，会让缓存永久停在旧值；删除无顺序问题 |
| **幂等接口**（点赞/收藏/关注） | 用户双击、网络重试是高频场景，报错只会让前端多写一套处理逻辑 |
| **外部依赖在写入侧** | 定时拉取落库，查询走本地库+缓存。第三方故障不影响查询可用性 |
| **DECIMAL + decimal.Decimal** | `float64` 无法精确表示 `0.1`，金额换算会累积误差 |
| **唯一索引做幂等** | 应用层「先查再插」在并发下必然失效（TOCTOU），只有数据库能原子裁决 |

更详细的决策记录见 [`docs/development-journal.md`](docs/development-journal.md)。

---

## API 文档

启动服务后访问 **http://localhost:3000/swagger/index.html**，可交互测试全部 36 个接口。

也可直接查看 [`api/swagger.yaml`](api/swagger.yaml)。

### 接口总览

| 模块 | 接口 |
|------|------|
| 认证 | `POST /auth/register`、`POST /auth/login`、`GET /auth/me` |
| 文章 | `GET/POST /articles`、`GET/PUT/DELETE /articles/{id}` |
| 点赞 | `POST/DELETE/GET /articles/{id}/like` |
| 评论 | `GET/POST /articles/{id}/comments`、`DELETE /comments/{id}` |
| 收藏 | `POST/DELETE/GET /articles/{id}/favorite`、`GET /users/me/favorites` |
| 关注 | `POST/DELETE /users/{id}/follow`、`GET /users/{id}/following`、`GET /users/{id}/followers`、`GET /users/{id}` |
| 个人中心 | `GET/PUT /users/me`、`GET /users/me/{articles,likes,comments,following,followers}` |
| 通知 | `GET /notifications`、`GET /notifications/unread-count`、`PUT /notifications/{id}/read`、`PUT /notifications/read-all` |
| 汇率 | `GET /exchange-rates`、`GET /exchange-rates/convert`、`POST /exchange-rates` |

### 认证方式

注册/登录接口返回的 token **本身已包含 `Bearer ` 前缀**，请求时原样放入请求头：

```bash
curl -H "Authorization: $TOKEN" ...
```

> ⚠️ 不要再加一次 `Bearer`（写成 `Bearer $TOKEN` 会返回 401）。这是初学者最容易踩的坑，详见 [docs/frontend-api-guide.md](docs/frontend-api-guide.md)。

### 其他端点

| 路径 | 说明 |
|------|------|
| `/healthz` | 健康检查（数据库不可达返回 503，Redis 不可达标记 degraded） |
| `/metrics` | Prometheus 指标（Nginx 层限制为内网访问） |
| `/` | 前端页面（html/template + go:embed 托管） |

---

## 测试

### 测试金字塔

```
        /\
       /  \      E2E（手动 curl，67 个用例）
      /____\
     /      \    集成测试（70 个，真实 MySQL，约 145 秒）
    /________\
   /          \  单元测试（75 个，mock + miniredis，约 4 秒）
  /____________\

   合计 145 个测试
```

### 运行测试

```bash
# 单元测试（快，无需外部依赖）
go test ./services/...

# 全部测试（含集成测试）
mysql -u root -p -e "CREATE DATABASE blogdb_test CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"

TEST_DB_DSN="root:密码@tcp(127.0.0.1:3306)/blogdb_test?charset=utf8mb4&parseTime=True&loc=Local" \
  go test ./...

# 带竞态检测与覆盖率
go test -race -coverprofile=coverage.out ./services/...
go tool cover -html=coverage.out
```

### 关键测试

| 测试 | 证明了什么 |
|------|-----------|
| `TestLikeRepo_ConcurrentLikes` | 20 并发点赞仅 1 次成功，计数为 1（唯一索引原子裁决） |
| `TestLike_RedisDownDegrades` | 关闭 Redis 后功能仍可用（降级读库） |
| `TestCommentRepo_ListTopLevel_ExcludesDeletedFromTotal` | 软删除双作用域：列表含占位、计数不含 |
| `TestFavoriteRepo_ListByUser_OrderedByFavoritedAt` | 按收藏时间而非发布时间排序 |
| `TestConvert_PrecisionIsExact` | 7 种精度场景，结果精确到 2 位小数 |
| `TestLogin_SameErrorForBothCases` | 防用户名枚举：两种失败返回同一错误 |
| `TestArticleRepo_Delete_CleansUpRelations` | 删除文章级联清理四类关联数据 + 通知引用置空 |
| `TestList_ArticleNotFound` | 评论列表对不存在文章返回 404（曾漏校验） |
| `TestNotify_SkipsSelf` / `TestMarkRead_OthersNotification` | 通知不通知自己 / 越权标记被拒 |

---

## 性能

### 压测方法

```bash
go install github.com/rakyll/hey@latest
./deploy/benchmark.sh                    # 压本地
./deploy/benchmark.sh https://chatbrutuce.xyz    # 压服务器
```

### 结果（本地，50 并发，3000 请求）

| 接口 | QPS | P50 | P95 | P99 | 错误率 |
|------|-----|-----|-----|-----|--------|
| 文章列表（分页 + Preload 关联） | 5,014 | 7.6ms | 22.2ms | 30.4ms | 0% |
| 文章详情（单条 + 关联） | 6,093 | 5.5ms | 20.3ms | 31.8ms | 0% |
| 汇率列表（无缓存） | 10,916 | 2.8ms | 13.8ms | 20.4ms | 0% |
| **汇率换算（命中 Redis 缓存）** | **19,672** | **1.8ms** | **4.7ms** | **9.0ms** | 0% |

### 缓存收益（对照实验）

同一模块下两个接口的对比：

| | 汇率列表（查库） | 汇率换算（缓存） | 提升 |
|--|-----------------|-----------------|------|
| QPS | 10,916 | 19,672 | **+80%** |
| P95 | 13.8ms | 4.7ms | **快 2.9 倍** |
| P99 | 20.4ms | 9.0ms | **快 2.3 倍** |

**这个对比验证了 Cache-Aside 的实际价值**：命中缓存时省掉了数据库往返和 `decimal` 计算，P95 延迟降到原来的三分之一。

### 数据说明

> ⚠️ **这些数字是本地压测（压测工具与服务同机），会偏高**——请求不经过网络，且开发机性能通常强于 2核2G 的服务器。
>
> 它的价值在于**相对比较**（如缓存命中 vs 未命中、改代码前后），而不是绝对性能承诺。
>
> 部署到服务器后，从本地用 `./deploy/benchmark.sh https://chatbrutuce.xyz` 重新测，那才是可对外引用的数字。

### 已知性能限制

| 限制 | 说明 |
|------|------|
| 关键词搜索走 `LIKE '%kw%'` | 前导通配符导致索引失效，数据量大时需换全文索引或 ES |
| 文章列表 `Preload` 两次额外查询 | 一页 10 篇 = 3 次 SQL，可接受；如需极致可改 JOIN |
| 通知轮询 30 秒一次 | 用户量大时会产生大量空请求，可换长轮询或 SSE |

---

## 监控

详见 [docs/monitoring.md](docs/monitoring.md)。分四层：

| 层 | 实现 |
|----|------|
| **存活** | `/healthz` 分级判断（数据库不可达 503，Redis 不可达仅标记 degraded）+ UptimeRobot 外部探测 |
| **日志** | 应用日志与访问日志落盘并按 10MB 轮转；访问日志包含时间、状态码、耗时、IP、路径五个字段 |
| **指标** | Prometheus 采集三类指标：请求总数（Counter）、耗时直方图（Histogram，可算 P95/P99）、当前并发数（Gauge） |
| **告警** | 10 条规则：应用不可达、5xx 错误率 > 1%、P95 > 500ms、磁盘 > 80%、可用内存 < 150MB 等 |

**一个关键设计**：指标标签用路径模板（`/articles/:id`）而非真实 ID，否则每个文章 ID 会产生独立时间序列，几千篇文章就能把 Prometheus 内存打爆。

启动监控栈：

```bash
docker compose -f docker-compose.prod.yml -f docker-compose.monitoring.yml up -d
```

> 2G 内存机器上监控栈约占用 220MB（Prometheus + node_exporter）。内存紧张时可不启，靠存活监控与日志排查。

---

## 项目结构

```
.
├── main.go                        # 入口：release 模式、优雅关闭、日志初始化
├── config/                        # 配置加载、DB/Redis 初始化、日志轮转
├── router/                        # 依赖装配 + 路由注册（唯一装配点）
├── controllers/                   # HTTP 层：绑定、调用 service、错误映射
│   └── error_handler.go           # 业务错误 → HTTP 状态码集中映射
├── services/                      # 业务规则层
│   └── *_test.go                  # 75 个单元测试 + mocks_test.go
├── repositories/                  # 数据访问层
│   ├── errors.go                  # 领域错误（ErrNotFound / ErrDuplicateKey）
│   └── *_test.go                  # 70 个集成测试 + setup_test.go
├── models/                        # GORM 模型
├── dto/                           # API 请求/响应形状 + 错误码
├── middleware/                    # 鉴权(强制/可选)、限流、请求体限制、Prometheus 指标
├── fetcher/                       # 汇率定时拉取任务
├── web/                           # 前端模板 + 静态资源（go:embed）
├── utils/                         # JWT、bcrypt
├── api/                           # Swagger 生成物（自动生成，勿手改）
├── docs/                          # 设计文档（人工编写）
├── deploy/                        # nginx 配置、部署/初始化/压测脚本、Prometheus 规则
├── Dockerfile                     # 多阶段构建
├── docker-compose.yml             # 本地开发编排
├── docker-compose.prod.yml        # 生产编排（内存限制 + MySQL/Redis 调优）
├── docker-compose.monitoring.yml  # 监控栈（Prometheus + node_exporter）
└── .github/workflows/ci.yml       # CI 流水线
```

---

## 文档

| 文档 | 内容 |
|------|------|
| [docs/README.md](docs/README.md) | 文档索引与阅读顺序 |
| [docs/requirements.md](docs/requirements.md) | 需求分析、功能清单、技术选型、验收标准 |
| [docs/architecture.md](docs/architecture.md) | 分层架构、数据库设计、API 设计、错误码、测试架构 |
| [docs/development-journal.md](docs/development-journal.md) | 开发进度、决策记录、会话记录 |
| [docs/troubleshooting.md](docs/troubleshooting.md) | **46 个问题档案**（现象 → 根因 → 解决 → 教训） |
| [docs/interview-notes.md](docs/interview-notes.md) | **49 个知识点**（概念 → 项目实践 → 面试话术） |
| [docs/frontend-api-guide.md](docs/frontend-api-guide.md) | 前端对接：36 个接口的请求/响应/错误处理 |
| [docs/deployment.md](docs/deployment.md) | 部署指南：服务器初始化、Docker、Nginx、HTTPS、运维 |
| [docs/monitoring.md](docs/monitoring.md) | 监控指南：存活监控、日志、Prometheus 指标、告警、排查命令 |

### 值得一看的问题档案

| # | 问题 |
|---|------|
| #1 | JWT Bearer 前缀不匹配导致鉴权完全失效 |
| #8 | GORM 未指定字段类型 → `longtext` 无法建索引（Error 1170） |
| #12 | IDOR：只校验「是否登录」不校验「是否有权操作该对象」 |
| #14 | Cache-Aside：为什么是「删除缓存」而非「更新缓存」 |
| #18 | 跨文章挂载：只校验父评论存在是不够的 |
| #31 | `float64` 存汇率导致精度丢失 |
| #32 | 外部依赖必须放在写入侧，否则第三方挂了我们就挂了 |
| #35 | mock 不忠实于真实实现，测试就成了自欺欺人 |
| #39 | GORM 关联推断错误：外键指向了错误的表 |
| #42 | 数据库密码泄露到 git 历史的完整处理流程 |
| #43 | Gin 默认信任所有代理，`X-Forwarded-For` 可伪造绕过限流 |
| #45 | 删除文章级联清理：三个外键坑 |

---

## 开发历程

项目分八个阶段推进，每个功能点独立提交（Conventional Commits）：

| 阶段 | 内容 | 关键产出 |
|------|------|---------|
| 0 | 地基修复 | 敏感配置外置、JWT 修复、AutoMigrate 前移 |
| 1 | 认证 + 文章 | 分层架构落地、统一响应、错误码体系 |
| 2 | 互动 | 点赞（Redis）、评论、收藏、关注（自关联） |
| 3 | 汇率 | decimal 精度、定时拉取、DECIMAL 存储 |
| 4 | 工程化 | 测试体系、Docker、Swagger、CI、README |
| 5 | 功能扩展 | 个人中心、通知系统、楼内互评 |
| 6 | 生产化 + 部署 | release 模式、限流、健康检查、日志落盘、Nginx、部署脚本 |
| 7 | 性能与监控 | 压测基线、Prometheus 指标与告警规则 |

---

## License

MIT
