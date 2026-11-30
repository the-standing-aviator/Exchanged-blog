#!/usr/bin/env bash
# 压测脚本
#
# 用法：
#   ./deploy/benchmark.sh                    # 压本地 127.0.0.1:3000
#   ./deploy/benchmark.sh https://chatbrutuce.xyz    # 压远程服务器
#
# 前置：
#   go install github.com/rakyll/hey@latest
#
# ⚠️ 重要：压测机不要和被压测的服务在同一台机器上，
#    否则两者抢 CPU，数字严重偏低且没有参考价值。
#    本地压本地只能做「改代码前后」的相对比较。

set -euo pipefail

TARGET="${1:-http://127.0.0.1:3000}"
CONCURRENCY="${CONCURRENCY:-50}"
REQUESTS="${REQUESTS:-3000}"

# hey 安装在 GOPATH/bin
export PATH="$PATH:$(go env GOPATH)/bin"

if ! command -v hey >/dev/null 2>&1; then
  echo "缺少 hey，请先执行：go install github.com/rakyll/hey@latest" >&2
  exit 1
fi

log() { echo -e "\033[36m[bench]\033[0m $*"; }

# 检查服务是否可达
if ! curl -fsS "${TARGET}/healthz" >/dev/null 2>&1; then
  echo "服务不可达：${TARGET}/healthz" >&2
  exit 1
fi

log "目标：${TARGET}"
log "并发：${CONCURRENCY}，总请求：${REQUESTS}"
echo ""

# 预热：让连接池、数据库缓存、Redis 缓存就绪
# 不做预热的话，前几百个请求会明显偏慢，污染结果
log "预热中..."
hey -n 200 -c 10 "${TARGET}/api/articles" >/dev/null 2>&1 || true

run() {
  local name="$1"
  local url="$2"
  shift 2
  echo "─────────────────────────────────────────"
  echo "【${name}】"
  echo "  ${url}"
  echo ""
  # 只取关键指标：QPS、三个延迟分位、状态码分布。
  # 用 sed 去掉直方图（以数字开头的柱状行），避免刷屏。
  hey -n "$REQUESTS" -c "$CONCURRENCY" "$@" "$url" 2>&1 \
    | grep -E "Requests/sec|^\s+(50|95|99)%|Status code distribution|^\s+\[[0-9]+\]"
  echo ""
}

# ---------- 1. 文章列表（分页 + Preload 关联，无缓存）----------
run "文章列表（无缓存，Preload 标签与作者）" \
    "${TARGET}/api/articles?page_size=10"

# ---------- 2. 文章详情 ----------
run "文章详情（单条查询 + 关联）" \
    "${TARGET}/api/articles/2"

# ---------- 3. 汇率列表（无缓存，每次查库）----------
run "汇率列表（无缓存）" \
    "${TARGET}/api/exchange-rates?page_size=10"

# ---------- 4. 汇率换算（有 Redis 缓存）----------
# 先请求一次让缓存回填，否则测的是「缓存未命中」路径
curl -fsS "${TARGET}/api/exchange-rates/convert?from=USD&to=CNY&amount=100" >/dev/null 2>&1 || true
run "汇率换算（命中 Redis 缓存）" \
    "${TARGET}/api/exchange-rates/convert?from=USD&to=CNY&amount=100"

echo "─────────────────────────────────────────"
echo "解读："
echo "  · Requests/sec = QPS，每秒处理的请求数"
echo "  · 50%/95%/99% = 延迟分位，99% 是长尾指标"
echo "  · 对比「汇率列表（无缓存）」与「汇率换算（有缓存）」，"
echo "    差值就是缓存带来的收益"
echo ""
echo "注意：如果压测机与服务在同一台机器，数字会偏高（不经过网络），"
echo "      只适合做「改代码前后」的相对比较，不适合写进简历。"
