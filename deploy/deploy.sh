#!/usr/bin/env bash
# 部署 / 更新脚本 —— 每次发版执行
#
# 用法（在服务器上，项目目录内）：
#   ./deploy/deploy.sh
#
# 做什么：
#   1. 备份当前镜像（作回滚点）
#   2. 拉取最新代码
#   3. 构建新镜像
#   4. 重启应用容器并做健康检查
#   5. 失败时用备份镜像自动回滚

set -euo pipefail

cd "$(dirname "$0")/.."

COMPOSE="docker compose -f docker-compose.prod.yml"
# 与 docker-compose.prod.yml 的 app.image 保持一致。
# 必须是固定名，否则「目录名-服务名」这种默认命名会让回滚找不到镜像。
APP_IMAGE="exchanged-blog-app:latest"
PREV_IMAGE="exchanged-blog-app:previous"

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

# ---------- 备份当前镜像（用于回滚） ----------
# 直接检查镜像是否存在，而不是查运行中的容器——
# 服务没在跑时 compose images 拿不到东西，但旧镜像可能仍然存在。
if docker image inspect "$APP_IMAGE" >/dev/null 2>&1; then
  docker tag "$APP_IMAGE" "$PREV_IMAGE"
  log "已备份当前镜像为 $PREV_IMAGE"
else
  log "未找到现有镜像，本次为首次部署（无回滚点）"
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
  if docker image inspect "$PREV_IMAGE" >/dev/null 2>&1; then
    # 把备份镜像重新打回正式镜像名，compose 启动时就会用回旧版本
    docker tag "$PREV_IMAGE" "$APP_IMAGE"
    $COMPOSE up -d --no-deps app
    err "已回滚到上一个版本，请检查日志：$COMPOSE logs --tail=100 app"
  else
    err "没有可回滚的镜像（首次部署），请手动检查：$COMPOSE logs --tail=100 app"
  fi
  exit 1
fi

# ---------- 清理旧镜像 ----------
log "清理未使用的镜像..."
docker image prune -f --filter "until=168h" >/dev/null 2>&1 || true

log "完成。"
