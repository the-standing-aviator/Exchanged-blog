package middleware

import (
	"exchangeapp/dto"
	"exchangeapp/global"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// RateLimit 基于 Redis 的固定窗口限流。
//
// 为什么用 Redis 而不是内存计数器：
//   - 多实例部署时，内存计数器各算各的，实际限额会被放大 N 倍；
//   - Redis 的 INCR 是原子操作，天然并发安全；
//   - 项目已有 Redis，不引入新依赖。
//
// 固定窗口 vs 滑动窗口：
// 固定窗口实现简单（一个 INCR + EXPIRE），代价是窗口边界可能有
// 最多 2 倍的瞬时突刺。对「防暴力破解」这个目标完全够用。
// 真需要精确控制时再换滑动窗口或令牌桶。
//
// limit: 窗口内允许的请求数；window: 窗口长度。
func RateLimit(limit int, window time.Duration) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		// Redis 不可用时限流降级为「放行」而不是拒绝。
		// 理由：限流是保护措施，不是核心功能。Redis 挂掉时
		// 让服务继续可用，比让所有人都访问不了更重要。
		if global.RedisDB == nil {
			ctx.Next()
			return
		}

		// 按「客户端 IP + 路由」限流：同一 IP 访问不同接口互不影响。
		// 用 FullPath 而非 Request.URL.Path，避免把 /articles/1 和
		// /articles/2 当成不同 key 导致限额被绕过。
		key := fmt.Sprintf("ratelimit:%s:%s", ctx.ClientIP(), ctx.FullPath())
		windowSec := int64(window.Seconds())
		if windowSec < 1 {
			windowSec = 1
		}

		count, err := global.RedisDB.Incr(key).Result()
		if err != nil {
			log.Printf("[warn] ratelimit incr failed: %v, allow request", err)
			ctx.Next()
			return
		}

		// 第一次请求时设置过期时间。放在 INCR 之后是为了让窗口
		// 从第一次访问开始计时，而不是每次请求都重置。
		if count == 1 {
			global.RedisDB.Expire(key, window)
		}

		if count > int64(limit) {
			// 告诉客户端多久后可以重试，这是 HTTP 标准做法
			ttl, _ := global.RedisDB.TTL(key).Result()
			retryAfter := int(ttl.Seconds())
			if retryAfter < 1 {
				retryAfter = 1
			}
			ctx.Header("Retry-After", strconv.Itoa(retryAfter))
			ctx.JSON(http.StatusTooManyRequests,
				dto.Fail(dto.CodeTooManyRequests, "请求过于频繁，请稍后再试"))
			ctx.Abort()
			return
		}

		ctx.Next()
	}
}
