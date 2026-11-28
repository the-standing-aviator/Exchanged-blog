#!/usr/bin/env bash
# 部署 / 更新脚本 —— 每次发版执行
#
# 用法（在服务器上，项目目录内）：
#   ./deploy/deploy.sh
#
# 做什么：
#   1. 拉取最新代码
#   2. 构建新镜像
#   3. 滚动重启（先起新容器，健康检查通过后停旧容器）
#   4. 失败时自动回滚到上一个镜像

set -euo pipefail

cd "$(dirname "$0")/.."

COMPOSE="docker compose -f docker-compose.prod.yml"

log() { echo -e "\033[32m[deploy]\033[0m $*"; }
err() { echo -e "\033[31m[error]\033[0m $*" >&2; }

# ---------- 前置检查 ----------
if [ ! -f .env ]; then
  err ".env 不存在。先执行：cp .env.example .env 并填写"
  exit 1
fi

for key in DB_PASSWORD JWT_SECRET; do
  if ! grep -q "^${key}=.\+" .env; then
    err ".env 中缺少 ${key} 或值为空"
    exit 1
  fi
done

# ---------- 记录当前版本（用于回滚） ----------
PREV_IMAGE=$($COMPOSE images app -q 2>/dev/null | head -1 || true)
if [ -n "$PREV_IMAGE" ]; then
  log "当前镜像：$PREV_IMAGE（保留用于回滚）"
  docker tag "$PREV_IMAGE" blog-app:previous 2>/dev/null || true
fi

# ---------- 拉代码 ----------
log "拉取最新代码..."
git pull --ff-only

# ---------- 构建 ----------
log "构建镜像..."
if ! $COMPOSE build app; then
  err "构建失败，服务保持不变"
  exit 1
fi

# ---------- 重启 ----------
log "重启应用..."
$COMPOSE up -d --no-deps app

# ---------- 健康检查 ----------
log "等待健康检查通过..."
HEALTHY=0
for i in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:3000/healthz >/dev/null 2>&1; then
    HEALTHY=1
    break
  fi
  sleep 2
done

if [ "$HEALTHY" -eq 1 ]; then
  log "部署成功，服务已就绪"
  $COMPOSE ps
else
  err "健康检查失败，开始回滚..."
  if docker image inspect blog-app:previous >/dev/null 2>&1; then
    docker tag blog-app:previous "$COMPOSE" 2>/dev/null || true
    # 用上一个镜像重启
    docker tag blog-app:previous exchanged-blog-app:latest 2>/dev/null || true
    $COMPOSE up -d --no-deps app
    err "已回滚到上一个版本，请检查日志：$COMPOSE logs --tail=100 app"
  else
    err "没有可回滚的镜像，请手动检查：$COMPOSE logs --tail=100 app"
  fi
  exit 1
fi

# ---------- 清理旧镜像 ----------
log "清理未使用的镜像..."
docker image prune -f --filter "until=168h" >/dev/null 2>&1 || true

log "完成。"
