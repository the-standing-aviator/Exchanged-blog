# 部署指南 / Deployment Guide

> 面向：把这个项目部署到一台 2 核 2G 的云服务器，用域名 + HTTPS 对外提供服务。
> 全程约 30 分钟。每一步都可以复制粘贴执行。

## 目录

- [0. 架构与前置条件](#0-架构与前置条件)
- [1. 服务器初始化](#1-服务器初始化)
- [2. 部署应用](#2-部署应用)
- [3. 配置 Nginx 与 HTTPS](#3-配置-nginx--https)
- [4. 日常运维](#4-日常运维)
- [5. 故障排查](#5-故障排查)
- [6. 上线检查清单](#6-上线检查清单)

---

## 0. 架构与前置条件

### 架构

```
用户浏览器
    ↓ HTTPS :443
┌──────────────────────────────────┐
│  Nginx（宿主机）                  │
│  · SSL 终止（Let's Encrypt 自动续期）│
│  · gzip 压缩、静态资源缓存         │
│  · 边缘限流 30r/s                 │
└───────────────┬──────────────────┘
                ↓ HTTP 127.0.0.1:3000
┌──────────────────────────────────┐
│  Docker Compose                  │
│  ├── app    Go 二进制（300M 上限） │
│  ├── mysql  MySQL 8（700M 上限）  │
│  └── redis  Redis 7（200M 上限）  │
└──────────────────────────────────┘
```

**关键设计**：应用和数据库都**不直接暴露公网**，所有流量必须经过 Nginx。

### 前置条件

| 项 | 要求 |
|----|------|
| 服务器 | 2 核 2G，Ubuntu 22.04 / 24.04（Debian 也适用） |
| 域名 | 已添加 A 记录指向服务器公网 IP |
| 本地 | 能把代码 push 到 GitHub（服务器从 GitHub 拉代码） |

**DNS 配置**（在域名服务商控制台操作）：

本项目用**根域名** `chatbrutuce.xyz`，需要一条指向服务器的 **A 记录**：

| 记录类型 | 主机记录 | 记录值 | TTL |
|---------|---------|--------|-----|
| A | `@`（或留空，代表根域名） | 你的服务器公网 IP | 600 |

> 已经有根域名 A 记录的话不用重复添加。certbot 申请证书前会验证域名确实指向这台服务器。

**验证域名解析**（在本地执行）：

```bash
ping -n 1 chatbrutuce.xyz     # Windows
dig +short chatbrutuce.xyz    # Linux / macOS
# 应该输出你的服务器公网 IP
```

### 内存预算

2G 内存要同时跑三个服务，必须严格限制：

| 服务 | 上限 | 说明 |
|------|------|------|
| MySQL | 700M | 最大的消耗者，已调小 buffer pool |
| Redis | 200M | 设置 maxmemory + LRU 淘汰 |
| app | 300M | Go 本身很省，300M 绰绰有余 |
| **合计** | **1200M** | 留 800M 给系统和 Nginx |
| swap | 2G | 最后一道保险，防止 OOM killer |

---

## 1. 服务器初始化

### 1.1 登录服务器

```bash
ssh root@你的服务器IP
```

### 1.2 执行初始化脚本

```bash
# 方式一：先 clone 再执行
git clone https://github.com/the-standing-aviator/Exchanged-blog.git ~/blog
cd ~/blog
sudo bash deploy/setup-server.sh

# 方式二：直接下载执行
curl -fsSL https://raw.githubusercontent.com/the-standing-aviator/Exchanged-blog/main/deploy/setup-server.sh | sudo bash
```

**脚本会做这些事**：

1. 更新系统包
2. 安装 Docker + Compose
3. 创建非 root 用户 `deploy` 并加入 docker 组
4. 配置防火墙（只开 22/80/443）
5. 创建 2G swap
6. 安装 Nginx + Certbot

**执行完会提示后续步骤。**

### 1.3 切换到部署用户

```bash
su - deploy
```

> **为什么不用 root**：容器里跑 root 是安全风险。日常操作用普通用户 + docker 组权限就够了。

---

## 2. 部署应用

### 2.1 准备代码

```bash
# 如果用 deploy 用户，重新 clone 一份到自己的 home
git clone https://github.com/the-standing-aviator/Exchanged-blog.git ~/blog
cd ~/blog
```

### 2.2 配置环境变量

```bash
cp .env.example .env
```

**生成强密码**：

```bash
# JWT 签名密钥
openssl rand -hex 32

# 数据库密码
openssl rand -base64 24 | tr -d '/+=' | head -c 32
```

**编辑 `.env`**：

```bash
vim .env
```

```ini
DB_PASSWORD=上面生成的数据库密码
JWT_SECRET=上面生成的JWT密钥
DB_NAME=blogdb
REDIS_PASSWORD=
```

> ⚠️ **`.env` 绝不能提交进 git**。项目已在 `.gitignore` 里排除。

### 2.3 启动服务

```bash
docker compose -f docker-compose.prod.yml up -d --build
```

**首次构建约 3-5 分钟**（下载基础镜像 + 编译）。

**查看启动日志**：

```bash
docker compose -f docker-compose.prod.yml logs -f app
```

**期望看到**：

```
[info] server listening on :3000 (mode=release)
[info] exchange rate fetcher started, interval=1h0m0s
[info] exchange rates fetched: 29 new, 0 skipped
```

### 2.4 验证服务

```bash
# 健康检查
curl http://127.0.0.1:3000/healthz
# {"database":"ok","redis":"ok","status":"ok","time":"..."}

# 业务接口
curl http://127.0.0.1:3000/api/articles
# {"code":0,"message":"success","data":{...}}
```

**两个都正常才继续。**

---

## 3. 配置 Nginx 与 HTTPS

### 3.1 配置站点

```bash
# 复制配置（里面已经写好了 chatbrutuce.xyz，无需修改）
sudo cp deploy/nginx.conf /etc/nginx/sites-available/blog.conf

# 启用站点
sudo ln -s /etc/nginx/sites-available/blog.conf /etc/nginx/sites-enabled/

# 删除默认站点（否则可能抢占 80 端口）
sudo rm -f /etc/nginx/sites-enabled/default

# 测试配置语法
sudo nginx -t

# 重载
sudo systemctl reload nginx
```

### 3.2 申请 HTTPS 证书

```bash
sudo certbot --nginx -d chatbrutuce.xyz
```

**交互提示**：

| 提示 | 选择 |
|------|------|
| 输入邮箱 | 你的邮箱（用于证书过期提醒） |
| 同意条款 | `A` |
| 是否接收邮件 | 随意 |
| 是否重定向 HTTP→HTTPS | `2`（重定向） |

**certbot 会自动**：
1. 申请 Let's Encrypt 证书
2. 修改 nginx 配置写入证书路径
3. 设置自动续期（systemd timer）

**验证自动续期**：

```bash
sudo certbot renew --dry-run
```

### 3.3 验证 HTTPS

在本地浏览器访问：

```
https://chatbrutuce.xyz
```

**检查项**：
- [ ] 地址栏显示锁图标
- [ ] 首页正常渲染（文章列表、汇率速览）
- [ ] `https://chatbrutuce.xyz/api/articles` 返回 JSON
- [ ] HTTP 自动跳转到 HTTPS

---

## 4. 日常运维

### 4.1 更新部署

```bash
cd ~/blog
./deploy/deploy.sh
```

**脚本会**：拉代码 → 构建 → 重启 → 健康检查 → **失败自动回滚**。

### 4.2 常用命令

```bash
COMPOSE="docker compose -f docker-compose.prod.yml"

# 查看服务状态
$COMPOSE ps

# 查看应用日志（实时）
$COMPOSE logs -f app

# 查看最近 100 行
$COMPOSE logs --tail=100 app

# 查看应用日志文件（持久化在宿主机）
tail -f logs/app.log

# 重启单个服务
$COMPOSE restart app

# 停止全部
$COMPOSE down

# 停止并删除数据（⚠️ 会丢数据）
$COMPOSE down -v
```

### 4.3 数据库备份

**每天自动备份**（加到 crontab）：

```bash
crontab -e
```

```cron
# 每天凌晨 3 点备份，保留 7 天
0 3 * * * docker exec blog-mysql mysqldump -uroot -p$DB_PASSWORD blogdb | gzip > ~/backup/blogdb-$(date +\%F).sql.gz && find ~/backup -name "*.sql.gz" -mtime +7 -delete
```

> 注意：`$DB_PASSWORD` 需要在 crontab 里显式写，或从 `.env` source 进来。

**手动备份**：

```bash
mkdir -p ~/backup
docker exec blog-mysql mysqldump -uroot -p"$(grep DB_PASSWORD .env | cut -d= -f2)" blogdb \
  | gzip > ~/backup/blogdb-$(date +%F-%H%M).sql.gz
```

**恢复**：

```bash
gunzip < ~/backup/blogdb-2026-11-26.sql.gz \
  | docker exec -i blog-mysql mysql -uroot -p"密码" blogdb
```

### 4.4 资源监控

```bash
# 容器资源占用
docker stats --no-stream

# 磁盘
df -h

# 内存
free -h
```

**关注点**：
- 磁盘使用率 > 80% 要清理（`docker system prune`）
- 内存可用 < 200M 要警惕 OOM

### 4.5 日志清理

日志已经自动轮转（10MB × 5 个），但容器日志也要清理：

```bash
# 清理 7 天前的镜像
docker image prune -f --filter "until=168h"

# 清理停止的容器
docker container prune -f
```

---

## 5. 故障排查

### 5.1 应用起不来

```bash
$COMPOSE logs --tail=100 app
```

| 日志内容 | 原因 | 解决 |
|---------|------|------|
| `Failed to initialise database` | 数据库连不上 | 检查 `.env` 密码、MySQL 是否 healthy |
| `JWT_SECRET environment variable is not set` | 缺环境变量 | `.env` 里补 `JWT_SECRET` |
| `bind: address already in use` | 3000 端口被占 | `sudo lsof -i:3000` 找进程 |

### 5.2 502 Bad Gateway

Nginx 连不上应用：

```bash
# 1. 应用是否在跑
docker ps | grep blog-app

# 2. 应用是否健康
curl http://127.0.0.1:3000/healthz

# 3. Nginx 错误日志
sudo tail -50 /var/log/nginx/blog_error.log
```

### 5.3 数据库连接数耗尽

```bash
docker exec blog-mysql mysql -uroot -p"密码" -e "SHOW PROCESSLIST;"
```

**排查是否有连接泄漏**：应用层用连接池（`maxOpenConns=114`），正常不会耗尽。

### 5.4 内存不足 / OOM

```bash
# 看是否有容器被 OOM killer 杀掉
dmesg | grep -i "killed process"

# 看容器内存占用
docker stats --no-stream
```

**解决**：调小 `docker-compose.prod.yml` 里的 `innodb-buffer-pool-size`。

### 5.5 证书过期

```bash
# 检查证书有效期
sudo certbot certificates

# 手动续期
sudo certbot renew
```

**自动续期应该已经生效**，如果没生效：

```bash
sudo systemctl status certbot.timer
```

---

## 6. 上线检查清单

部署完成后逐项确认：

### 安全

- [ ] `.env` 在服务器上，权限 `chmod 600`，未进 git
- [ ] 数据库密码是强随机值（不是默认密码）
- [ ] `JWT_SECRET` 是强随机值（`openssl rand -hex 32`）
- [ ] 防火墙只开 22/80/443
- [ ] 数据库端口 3306 **没有**暴露公网
- [ ] HTTPS 正常工作，HTTP 自动跳转
- [ ] 应用层限流生效（连续登录 11 次返回 429）
- [ ] `GIN_MODE=release`（日志里显示 `mode=release`）

### 功能

- [ ] 首页正常渲染
- [ ] 注册/登录可用
- [ ] 发文章、评论、点赞、收藏、关注可用
- [ ] 个人中心六个页签有数据
- [ ] 通知铃铛能显示红点
- [ ] 汇率列表有数据（定时任务已拉取）
- [ ] 货币换算结果正确

### 运维

- [ ] `docker compose ps` 三个服务都 healthy
- [ ] 健康检查 `/healthz` 返回 `status: ok`
- [ ] 日志写入 `logs/app.log`
- [ ] 数据库备份 cron 已配置
- [ ] 证书自动续期已验证（`certbot renew --dry-run`）

### 性能

- [ ] `docker stats` 内存占用在限制内
- [ ] 磁盘使用率 < 80%
- [ ] 首页加载 < 1 秒

---

## 附：为什么这样设计

| 决策 | 理由 |
|------|------|
| **Nginx 前置** | 应用只监听 127.0.0.1，不暴露公网；HTTPS/gzip/缓存集中在边缘层 |
| **容器内存限制** | 2G 机器不限制的话 MySQL 会吃 1G+，直接 OOM |
| **swap 2G** | 不能替代内存，但能防止 OOM killer 直接杀进程 |
| **数据库不暴露端口** | 只有同网络的 app 能访问，攻击面最小 |
| **两层限流** | Nginx 粗粒度（30r/s）+ 应用层细粒度（Redis 计数，按接口区分） |
| **日志落盘 + 轮转** | 容器重启后 stdout 丢失，线上排查必须靠文件 |
| **部署脚本带回滚** | 健康检查失败自动退回上一版，避免发版即事故 |
| **可信代理配置** | 不配置的话 `X-Forwarded-For` 可伪造，限流被绕过 |
