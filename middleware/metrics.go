package middleware

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Prometheus 指标采集。
//
// 采集三类指标，对应排查问题的三个方向：
//  1. Counter（计数器）→ 「发生了多少次」：请求总数、错误数
//  2. Histogram（直方图）→ 「耗时分布」：能算出 P50/P95/P99
//  3. Gauge（瞬时值）→ 「当前是多少」：正在处理的请求数
//
// 为什么延迟用 Histogram 而不是 Summary：
// Histogram 的桶在客户端定义，服务端可聚合（多个实例的桶可以相加）；
// Summary 的分位数在客户端计算，无法跨实例聚合。
// 生产环境多实例部署时，Histogram 是正确选择。
var (
	// httpRequestsTotal 请求总数，按「方法/路径/状态码」三个维度切分。
	//
	// 标签（label）的选择原则：能区分问题，但基数不能太高。
	// 用 FullPath（如 /articles/:id）而不是 URL.Path（如 /articles/123），
	// 否则每个 ID 都产生一个新指标，内存会被打爆——
	// 这是 Prometheus 使用中最常见的错误。
	httpRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "HTTP 请求总数，按方法、路径、状态码分组",
		},
		[]string{"method", "path", "status"},
	)

	// httpRequestDuration 请求耗时直方图。
	//
	// 桶的边界按本项目实测延迟设定（P50 约 2-8ms，P99 约 30ms）：
	// 1ms / 5ms / 10ms / 25ms / 50ms / 100ms / 250ms / 500ms / 1s / 2.5s / 5s
	// 桶要覆盖真实分布，否则大量请求落在同一桶里，分位数算不准。
	httpRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP 请求耗时（秒）",
			Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
		},
		[]string{"method", "path"},
	)

	// httpRequestsInFlight 当前正在处理的请求数。
	//
	// 这个指标能反映「服务是否被压垮」：
	// 正常情况下应该是个小数字（几十），如果持续增长到几百上千，
	// 说明请求堆积，后端处理不过来。
	httpRequestsInFlight = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "http_requests_in_flight",
			Help: "当前正在处理的 HTTP 请求数",
		},
	)
)

// PrometheusMetrics 采集 HTTP 指标的中间件。
//
// 放在路由最外层（全局），确保所有请求都被记录。
// 注意要排除 /metrics 自身，否则监控抓取会污染指标。
func PrometheusMetrics() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		// 不记录 /metrics 和 /healthz：
		// 前者是监控抓取（每 15 秒一次），后者是健康探测，
		// 记录它们会让「业务 QPS」虚高，干扰判断。
		path := ctx.FullPath()
		if path == "" || path == "/metrics" || path == "/healthz" {
			ctx.Next()
			return
		}

		start := time.Now()
		httpRequestsInFlight.Inc()

		ctx.Next()

		httpRequestsInFlight.Dec()

		// 用 defer 不现实（要拿状态码），这里在 Next 之后统一记录。
		// 注意：如果 handler 里 panic，Recovery 中间件会处理，
		// 这里的代码仍会执行（gin 的 Recovery 是 recover 后继续）。
		status := strconv.Itoa(ctx.Writer.Status())
		httpRequestsTotal.WithLabelValues(ctx.Request.Method, path, status).Inc()
		httpRequestDuration.WithLabelValues(ctx.Request.Method, path).
			Observe(time.Since(start).Seconds())
	}
}
