# 监控指南 / Monitoring Guide

> 上线之后，你需要知道三件事：**服务活着吗、用户在遇到错误吗、服务器快撑不住了吗**。
> 本文档说明这个项目怎么回答这三个问题。

## 目录

- [0. 监控分层](#0-监控分层)
- [1. 第一层：存活监控（必做）](#1-第一层存活监控必做)
- [2. 第二层：日志](#2-第二层日志)
- [3. 第三层：指标（Prometheus）](#3-第三层指标prometheus)
- [4. 第四层：告警](#4-第四层告警)
- [5. 常用排查命令](#5-常用排查命令)
- [6. 面试怎么讲](#6-面试怎么讲)

---

## 0. 监控分层

```
第 4 层  告警     ← 出事了主动通知你
第 3 层  指标     ← QPS、延迟、错误率、资源占用
第 2 层  日志     ← 出了事能查原因
第 1 层  存活     ← 服务是不是还活着
```

**这四层缺一不可，但优先级是倒过来的**：先保证第 1 层（不然服务挂了都不知道），再做第 3 层（不然知道挂了也不知道为什么）。

---

## 1. 第一层：存活监控（必做）

### 1.1 外部存活监控

**为什么必须用外部服务**：如果服务器整个宕机，跑在服务器上的监控也一起挂了，没人通知你。

推荐（都有免费额度）：

| 服务 | 免费额度 | 特点 |
|------|---------|------|
| [UptimeRobot](https://uptimerobot.com) | 50 个监控，5 分钟间隔 | 最常用，配置简单 |
| [BetterStack](https://betterstack.com) | 10 个监控，3 分钟间隔 | 界面好看 |
| 阿里云云监控 | 基础免费 | 服务器在同一家云时最方便 |

**配置步骤**：

1. 注册后添加监控
2. 监控类型选 **HTTP(s)**
3. URL 填 `https://chatbrutuce.xyz/healthz`
4. 间隔选 **5 分钟**
5. 告警方式勾选**邮件**（有微信/短信更好）
6. 高级设置里加一条：**响应内容包含 `"status":"ok"`**

**为什么最后一条重要**：如果应用挂了但 Nginx 还在返回 502 页面，只看状态码可能误判。检查响应内容能确保是**应用本身**健康。

### 1.2 应用内健康检查

项目已有 `/healthz`，且做了**分级判断**：

```json
{"database":"ok","redis":"ok","status":"ok","time":"2026-11-29T17:42:36+08:00"}
```

| 情况 | HTTP | status | 含义 |
|------|------|--------|------|
| 全部正常 | 200 | ok | — |
| **数据库挂** | **503** | degraded | 服务真的不可用，外部监控会告警 |
| Redis 挂 | 200 | degraded | 仍可降级运行，不触发告警 |

**这个分级很关键**：Redis 挂了不该让负载均衡把实例摘掉，因为服务还能用（缓存只是加速层）。

### 1.3 Docker 健康检查

生产 compose 已配置：

```yaml
healthcheck:
  test: ["CMD", "wget", "--spider", "http://localhost:3000/healthz"]
  interval: 30s
  retries: 3
```

配合 `restart: unless-stopped`，容器不健康会被自动重启。

**查看健康状态**：

```bash
docker compose -f docker-compose.prod.yml ps
# STATUS 列显示 "Up 2 hours (healthy)"
```

---

## 2. 第二层：日志

### 2.1 日志在哪

| 日志 | 位置 | 内容 |
|------|------|------|
| 应用日志 | `logs/app.log` | 启动信息、汇率拉取、错误 |
| 访问日志 | `logs/app.log` | 每个请求：时间 / 状态码 / 耗时 / IP / 路径 |
| Nginx 访问日志 | `/var/log/nginx/blog_access.log` | 所有请求（含静态资源） |
| Nginx 错误日志 | `/var/log/nginx/blog_error.log` | 502、超时等 |
| 容器日志 | `docker compose logs` | 容器层面（stdout） |

### 2.2 日志格式

**访问日志**（每行一个请求）：

```
2026-11-29 17:42:56 | 200 | 4.3283ms | 1.2.3.4 | GET /api/articles
2026-11-29 17:42:56 | 404 | 1.2165ms | 1.2.3.4 | GET /api/articles/999999
```

**这五个字段是排查的基础**：

| 字段 | 排查用途 |
|------|---------|
| 时间 | 定位「几点开始出问题」 |
| 状态码 | 区分 4xx（客户端问题）和 5xx（服务端问题） |
| 耗时 | 找出慢请求 |
| IP | 找出异常来源（爬虫、攻击） |
| 路径 | 定位是哪个接口 |

### 2.3 常用日志查询

```bash
# 看实时日志
tail -f logs/app.log

# 只看 5xx 错误
grep "| 5[0-9][0-9] |" logs/app.log

# 只看 4xx
grep "| 4[0-9][0-9] |" logs/app.log

# 找慢请求（耗时 > 100ms，注意格式是 "123.4567ms"）
awk -F'|' '$3+0 > 100' logs/app.log

# 统计各接口的请求数
awk -F'|' '{print $5}' logs/app.log | sort | uniq -c | sort -rn | head -10

# 找访问最频繁的 IP（可能是爬虫）
awk -F'|' '{print $4}' logs/app.log | sort | uniq -c | sort -rn | head -10

# 按小时统计请求量
awk -F'|' '{print substr($1,1,13)}' logs/app.log | sort | uniq -c
```

### 2.4 日志轮转

已自动配置：单文件 10MB，保留 5 个历史（`app.log.1` ~ `app.log.5`）。

**手动清理**（如果磁盘紧张）：

```bash
# 保留最近 3 天
find logs/ -name "app.log.*" -mtime +3 -delete
```

---

## 3. 第三层：指标（Prometheus）

### 3.1 启动监控栈

```bash
# 与主服务一起启动
docker compose -f docker-compose.prod.yml -f docker-compose.monitoring.yml up -d

# 查看状态
docker compose -f docker-compose.prod.yml -f docker-compose.monitoring.yml ps
```

**内存占用**：Prometheus ~200M + node_exporter ~20M = **约 220M**。

> ⚠️ 2G 机器上这是额外负担。如果主服务已经很紧张，可以先不启监控，
> 用第一层的存活监控 + 日志排查。

### 3.2 应用暴露的指标

访问 `http://127.0.0.1:3000/metrics` 能看到：

| 指标 | 类型 | 含义 |
|------|------|------|
| `http_requests_total` | Counter | 请求总数，按 方法/路径/状态码 分组 |
| `http_request_duration_seconds` | Histogram | 请求耗时分布，可算 P50/P95/P99 |
| `http_requests_in_flight` | Gauge | 当前正在处理的请求数 |

**实际输出示例**：

```
http_requests_total{method="GET",path="/api/articles",status="200"} 1234
http_requests_total{method="GET",path="/api/articles/:id",status="404"} 5
http_request_duration_seconds_bucket{method="GET",path="/api/articles",le="0.005"} 890
http_requests_in_flight 3
```

**注意 `path` 用的是 `:id` 模板而不是真实 ID**。这是 Prometheus 使用中最常见的错误——如果用 `/api/articles/123`，每个文章 ID 都会产生一个新的时间序列，几千篇文章就会把内存打爆。

### 3.3 常用查询（PromQL）

在 Prometheus UI（`http://chatbrutuce.xyz/prometheus/`）的查询框里输入：

```promql
# 每秒请求数（QPS）
sum(rate(http_requests_total[5m]))

# 按接口分组的 QPS
sum by (path) (rate(http_requests_total[5m]))

# 5xx 错误率
sum(rate(http_requests_total{status=~"5.."}[5m]))
/
sum(rate(http_requests_total[5m]))

# P95 延迟（秒）
histogram_quantile(0.95, sum(rate(http_request_duration_seconds_bucket[5m])) by (le))

# 按接口分组的 P95 延迟
histogram_quantile(0.95, sum by (path, le) (rate(http_request_duration_seconds_bucket[5m])))

# 当前并发请求数
http_requests_in_flight

# 内存可用（字节）
node_memory_MemAvailable_bytes

# 磁盘使用率
1 - node_filesystem_avail_bytes{mountpoint="/"} / node_filesystem_size_bytes{mountpoint="/"}

# CPU 使用率（%）
100 - (avg(rate(node_cpu_seconds_total{mode="idle"}[5m])) * 100)
```

### 3.4 访问 Prometheus UI

已配置 Nginx 反向代理，但**加了基础认证**：

```bash
# 首次配置密码
sudo apt install apache2-utils
sudo htpasswd -c /etc/nginx/.htpasswd admin
sudo systemctl reload nginx
```

访问 `https://chatbrutuce.xyz/prometheus/`，输入账号密码。

> **为什么加认证**：Prometheus UI 能查所有指标，暴露了接口结构和流量模式，是侦察信息源。

---

## 4. 第四层：告警

### 4.1 已配置的告警规则

见 `deploy/alert-rules.yml`：

| 告警 | 条件 | 级别 |
|------|------|------|
| `AppDown` | 应用抓取失败 1 分钟 | critical |
| `NodeDown` | 主机抓取失败 2 分钟 | critical |
| `HighErrorRate` | 5xx 错误率 > 1%（5 分钟） | critical |
| `High4xxRate` | 4xx 错误率 > 20%（10 分钟） | warning |
| `HighLatencyP95` | P95 > 500ms（5 分钟） | warning |
| `HighLatencyP99` | P99 > 2s（5 分钟） | warning |
| `DiskUsageHigh` | 磁盘 > 80% | warning |
| `MemoryLow` | 可用内存 < 150MB | critical |
| `CPUHigh` | CPU > 85%（10 分钟） | warning |
| `RequestsInFlightHigh` | 并发请求 > 100（5 分钟） | warning |

### 4.2 查看告警状态

Prometheus UI → **Alerts** 标签页，能看到每条规则的状态：

- 🟢 **Inactive** — 正常
- 🟡 **Pending** — 条件已满足，但还没到 `for` 指定的持续时间
- 🔴 **Firing** — 正在告警

### 4.3 告警通知（可选）

Prometheus 自身不发通知，需要 **Alertmanager**。

**但 2G 机器上不建议再装**（又要 50M+）。两个替代方案：

| 方案 | 做法 |
|------|------|
| **简单版** | 用 Prometheus 的 `--web.enable-lifecycle` + 一个定时脚本查 `/api/v1/alerts`，有 firing 就发邮件 |
| **云端版** | 用 [Grafana Cloud](https://grafana.com/products/cloud/) 免费版，配置 remote_write 推送到云端，由它发告警 |

**最务实的做法**：告警只靠第一层的 UptimeRobot（存活）+ 定期手动看 Prometheus（资源）。等真的出过问题、知道该监控什么了，再上 Alertmanager。

---

## 5. 常用排查命令

### 5.1 服务是否正常

```bash
# 健康检查
curl -s https://chatbrutuce.xyz/healthz | jq

# 容器状态
docker compose -f docker-compose.prod.yml ps

# 应用日志最近 50 行
docker compose -f docker-compose.prod.yml logs --tail=50 app
```

### 5.2 资源占用

```bash
# 容器资源实时占用
docker stats --no-stream

# 内存
free -h

# 磁盘
df -h

# 是否有容器被 OOM 杀掉
dmesg | grep -i "killed process" | tail -5
```

### 5.3 性能问题

```bash
# 从外部压测（在你本地电脑执行）
./deploy/benchmark.sh https://chatbrutuce.xyz

# 看当前 QPS（Prometheus）
# sum(rate(http_requests_total[1m]))

# 找慢接口（Prometheus）
# histogram_quantile(0.95, sum by (path, le) (rate(http_request_duration_seconds_bucket[5m])))
```

### 5.4 数据库问题

```bash
# 当前连接数
docker exec blog-mysql mysql -uroot -p"密码" -e "SHOW PROCESSLIST;"

# 慢查询（需要开启 slow query log）
docker exec blog-mysql mysql -uroot -p"密码" -e "SHOW VARIABLES LIKE 'slow_query%';"
```

### 5.5 Redis 问题

```bash
# 内存占用
docker exec blog-redis redis-cli INFO memory | grep used_memory_human

# 命中率
docker exec blog-redis redis-cli INFO stats | grep keyspace

# 被淘汰的 key 数（如果持续增长，说明 maxmemory 设小了）
docker exec blog-redis redis-cli INFO stats | grep evicted_keys
```

---

## 6. 面试怎么讲

**不要只说「我配了监控」，要说清楚监控什么、为什么这样设计。**

> 「我分了四层。
>
> **第一层是存活监控**，用 UptimeRobot 每 5 分钟检查 `/healthz`。这里必须用外部服务——如果服务器整个宕机，跑在服务器上的监控也一起挂了，没人通知你。`/healthz` 我做了分级：数据库不可达返回 503 触发告警，Redis 不可达只标记 degraded 但返回 200，因为缓存只是加速层，服务还能降级运行。
>
> **第二层是日志**。应用日志和访问日志都落盘并按 10MB 轮转，访问日志格式是「时间 | 状态码 | 耗时 | IP | 路径」，这五个字段是排查的基础。容器重启后 stdout 会丢，所以必须落盘。
>
> **第三层是指标**。应用暴露 `/metrics`，用 Prometheus 采集。三类指标：Counter 记请求总数、Histogram 记耗时分布（能算 P95/P99）、Gauge 记当前并发数。这里有个坑：标签必须用路径模板 `/articles/:id` 而不是真实 ID，否则每个 ID 产生一个时间序列，几千篇文章就把内存打爆了。
>
> **第四层是告警**。配了十条规则：应用不可达、5xx 错误率超 1%、P95 超 500ms、磁盘超 80%、可用内存低于 150MB。2G 机器上我没装 Alertmanager，用 UptimeRobot 兜底存活告警，资源告警定期手动看——等真出过问题知道该监控什么了再上。」

**追问：为什么用 Histogram 不用 Summary？**
> 「Histogram 的桶在客户端定义，多个实例的桶可以相加，能跨实例聚合；Summary 的分位数在客户端算，无法聚合。多实例部署时 Histogram 是正确选择。」

**追问：指标多了会怎样？**
> 「内存会爆。Prometheus 每个时间序列都要占内存，标签基数（label cardinality）是主要风险。所以我把路径标签用 `:id` 模板，不用真实 ID。这是最常见的错误。」

**追问：怎么发现性能问题？**
> 「看延迟分布的形状。P50 低但 P99 高，说明有偶发慢请求，通常是数据库锁或 GC。整体都慢，看 CPU 和连接池。如果 `http_requests_in_flight` 持续增长，说明请求堆积，后端处理不过来。」
