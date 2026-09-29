# 架构设计

> 本文档描述项目的分层架构、目录结构与设计原则。
> 需求与技术栈见 [requirements.md](requirements.md)；开发过程见 [development-journal.md](development-journal.md)。

## 1. 设计原则

- **单一职责**：每层只做一件事。
- **依赖单向**：controller → service → repository → model，不反向依赖。
- **面向接口**：service 依赖 repository 的接口，便于 mock 测试与替换实现。
- **可测试性优先**：业务逻辑集中在 service，不依赖 HTTP 与具体存储。

## 2. 分层架构

```
router → controller → service → repository → model
```

| 层 | 职责 | 不该做什么 |
|----|------|-----------|
| router | 注册路由、挂中间件 | 写业务逻辑 |
| controller | 解析/校验参数、调用 service、组装响应 | 写业务逻辑、直接碰 DB |
| service | 业务逻辑（如点赞原子性、归属校验） | 关心 HTTP、直接写 SQL |
| repository | DB/Redis 读写 | 关心业务规则 |
| model | 数据结构定义 | 任何逻辑 |

### 2.1 数据流示例：注册

```
controller(ShouldBindJSON)
  → service(查重、哈希密码、生成 JWT)
    → repository(Insert user)
```

### 2.2 数据流示例：点赞

```
controller(取当前用户 + 文章 ID)
  → service(判断是否已赞、原子增减 Redis 计数、回写 DB)
    → repository(Redis INCR/DECR、DB update)
```

## 3. 目标目录结构

```
exchangeapp/
├── main.go
├── config/          # 配置加载（config.go, db.go, redis.go）
├── global/          # 全局依赖（Db, RedisDB）
├── router/          # 路由注册
├── middleware/      # 中间件（鉴权）
├── controllers/     # HTTP 层
├── services/        # 业务逻辑层（新增）
├── repositories/    # 数据访问层（新增）
├── models/          # 数据模型
├── dto/             # 请求/响应结构体（新增）
├── utils/           # 工具（JWT、密码）
└── docs/            # 文档
```

## 4. 关键决策

- **为什么引入 service 层**：把业务规则集中、可 mock 测试、存储替换只改 repository。
- **Redis 定位**：缓存与计数，不作为主存储；数据可重建的才放 Redis。
- **DTO 与 model 分离**：避免把数据库结构直接暴露给 API，请求/响应字段可独立演进。
- **middleware 单数命名**：Go 惯例用单数包名，从 `middlewares/` 统一为 `middleware/`。
