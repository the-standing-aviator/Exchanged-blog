# ============================================================
# 多阶段构建
#
# 为什么要多阶段：
#   单阶段构建会把整个 Go 工具链（~800MB）打进镜像，
#   而运行时只需要一个二进制文件（~20MB）。
#   多阶段构建用 builder 阶段编译，runtime 阶段只拷二进制，
#   镜像体积从 800MB+ 降到 20MB 左右。
# ============================================================

# ---------- 阶段 1：编译 ----------
FROM golang:1.26-alpine AS builder

WORKDIR /build

# 先只拷依赖清单并下载依赖。
# 这是 Docker 层缓存的经典优化：只要 go.mod/go.sum 没变，
# 修改源码后重新构建时这一层会命中缓存，不用重新下载依赖。
COPY go.mod go.sum ./
RUN go mod download

# 再拷源码并编译
COPY . .

# CGO_ENABLED=0：静态链接，不依赖 glibc。
#   这样二进制可以直接跑在 scratch/alpine 上，不需要额外装库。
# -ldflags="-s -w"：去掉符号表和调试信息，二进制体积减少约 30%。
# -trimpath：去掉编译路径信息，避免泄露本地目录结构，也让构建可复现。
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w" \
    -trimpath \
    -o /build/server .

# ---------- 阶段 2：运行 ----------
FROM alpine:3.20

# ca-certificates：HTTPS 请求需要根证书（汇率拉取走 HTTPS）。
#   没有它，fetcher 会报 "x509: certificate signed by unknown authority"。
# tzdata：容器默认 UTC 时区，装上才能正确解析 Asia/Shanghai。
#   项目里 DSN 用了 loc=Local，没有时区数据会报错。
RUN apk add --no-cache ca-certificates tzdata

# 设置时区，与本地开发环境一致
ENV TZ=Asia/Shanghai

# 创建非 root 用户运行应用。
# 容器内用 root 运行是安全风险：一旦应用被攻破，攻击者直接拿到 root。
RUN addgroup -S app && adduser -S app -G app

WORKDIR /app

# 从 builder 阶段拷贝二进制（--from=builder 是多阶段构建的关键）
COPY --from=builder /build/server .
# 拷贝配置文件：程序启动时从 ./config/config.yml 读取
COPY --from=builder /build/config ./config

# 切换到非 root 用户
USER app

EXPOSE 3000

# 健康检查：容器编排时用来判断服务是否真的可用。
# 注意这里用 wget 而非 curl：alpine 默认不带 curl，装了会增大镜像。
# 检查的是公开接口，不需要认证。
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:3000/api/articles || exit 1

# 直接执行二进制（不用 go run，那需要工具链）
CMD ["./server"]
