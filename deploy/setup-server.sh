#!/usr/bin/env bash
# 服务器初始化脚本 —— 只需执行一次
#
# 用法（在服务器上，用 root 或 sudo 执行）：
#   curl -fsSL https://raw.githubusercontent.com/.../deploy/setup-server.sh | bash
# 或先把仓库 clone 下来：
#   sudo bash deploy/setup-server.sh
#
# 做什么：
#   1. 更新系统包
#   2. 安装 Docker + Compose 插件
#   3. 创建非 root 部署用户
#   4. 配置防火墙（只开 22/80/443）
#   5. 安装 Nginx + Certbot
#   6. 创建 swap（2G 内存机器强烈建议）

set -euo pipefail

DEPLOY_USER="${DEPLOY_USER:-deploy}"

log() { echo -e "\033[32m[setup]\033[0m $*"; }
warn() { echo -e "\033[33m[warn]\033[0m $*"; }

if [ "$(id -u)" -ne 0 ]; then
  echo "请用 root 或 sudo 执行本脚本" >&2
  exit 1
fi

# ---------- 1. 系统更新 ----------
log "更新系统包..."
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get upgrade -y -qq

# ---------- 2. 安装基础工具 ----------
log "安装基础工具..."
apt-get install -y -qq curl ca-certificates gnupg lsb-release ufw

# ---------- 3. 安装 Docker ----------
if command -v docker >/dev/null 2>&1; then
  log "Docker 已安装，跳过"
else
  log "安装 Docker..."
  curl -fsSL https://get.docker.com | sh
fi

# 启动并设置开机自启
systemctl enable --now docker

# ---------- 4. 创建部署用户 ----------
if id "$DEPLOY_USER" >/dev/null 2>&1; then
  log "用户 $DEPLOY_USER 已存在，跳过"
else
  log "创建部署用户 $DEPLOY_USER..."
  adduser --disabled-password --gecos "" "$DEPLOY_USER"
fi

# 加入 docker 组：这样不用 sudo 就能跑 docker 命令
usermod -aG docker "$DEPLOY_USER"

# ---------- 5. 配置防火墙 ----------
log "配置防火墙（只开 22/80/443）..."
ufw --force reset >/dev/null
ufw default deny incoming
ufw default allow outgoing
ufw allow 22/tcp   comment 'SSH'
ufw allow 80/tcp   comment 'HTTP'
ufw allow 443/tcp  comment 'HTTPS'
ufw --force enable

# ---------- 6. 创建 swap ----------
# 2G 内存跑 MySQL + Redis + app 偏紧，swap 是最后一道保险。
# 注意：swap 不能替代内存，只是防止 OOM killer 直接杀进程。
if swapon --show | grep -q .; then
  log "swap 已存在，跳过"
else
  log "创建 2G swap..."
  fallocate -l 2G /swapfile
  chmod 600 /swapfile
  mkswap /swapfile
  swapon /swapfile
  # 开机自动挂载
  grep -q '/swapfile' /etc/fstab || echo '/swapfile none swap sw 0 0' >> /etc/fstab
  # 降低 swap 倾向：内存够用时尽量不用 swap
  sysctl vm.swappiness=10
  grep -q 'vm.swappiness' /etc/sysctl.conf || echo 'vm.swappiness=10' >> /etc/sysctl.conf
fi

# ---------- 7. 安装 Nginx + Certbot ----------
if command -v nginx >/dev/null 2>&1; then
  log "Nginx 已安装，跳过"
else
  log "安装 Nginx..."
  apt-get install -y -qq nginx
fi

if command -v certbot >/dev/null 2>&1; then
  log "Certbot 已安装，跳过"
else
  log "安装 Certbot..."
  apt-get install -y -qq certbot python3-certbot-nginx
fi

systemctl enable --now nginx

log "服务器初始化完成。"
echo ""
echo "下一步："
echo "  1. 切换到部署用户：su - $DEPLOY_USER"
echo "  2. clone 项目：git clone <你的仓库地址> ~/blog"
echo "  3. 配置环境变量：cd ~/blog && cp .env.example .env && vim .env"
echo "  4. 启动服务：docker compose -f docker-compose.prod.yml up -d --build"
echo "  5. 配置 Nginx：sudo cp deploy/nginx.conf /etc/nginx/sites-available/blog.conf"
echo "  6. 申请证书：sudo certbot --nginx -d chatbrutuce.xyz"
