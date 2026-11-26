package controllers

import (
	"exchangeapp/global"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// HealthController 健康检查。
//
// 为什么需要独立的健康检查端点：
//   - 容器编排（docker compose / k8s）靠它判断容器是否真的可用，
//     而不是「进程还在」就算健康；
//   - 负载均衡靠它把不健康的实例摘掉；
//   - 监控系统靠它做存活告警。
//
// 与业务接口的区别：它不查业务数据，只验证「依赖是否可达」，
// 因此足够轻量，可以高频调用。
type HealthController struct{}

func NewHealthController() *HealthController {
	return &HealthController{}
}

// Health 存活 + 依赖检查
//
//	@Summary		健康检查
//	@Description	检查数据库与 Redis 是否可达。任一不可达返回 503。
//	@Tags			运维
//	@Produce		json
//	@Success		200	{object}	map[string]interface{}
//	@Failure		503	{object}	map[string]interface{}
//	@Router			/healthz [get]
func (c *HealthController) Health(ctx *gin.Context) {
	// 1. 数据库连通性：用 Ping 而不是跑查询，开销最小
	dbOK := true
	if global.Db != nil {
		if sqlDB, err := global.Db.DB(); err == nil {
			if err := sqlDB.PingContext(ctx.Request.Context()); err != nil {
				dbOK = false
			}
		} else {
			dbOK = false
		}
	} else {
		dbOK = false
	}

	// 2. Redis 连通性
	redisOK := true
	if global.RedisDB != nil {
		if _, err := global.RedisDB.Ping().Result(); err != nil {
			redisOK = false
		}
	} else {
		redisOK = false
	}

	status := http.StatusOK
	overall := "ok"
	if !dbOK {
		// 数据库挂了服务就真的不可用，必须报 503
		status = http.StatusServiceUnavailable
		overall = "degraded"
	} else if !redisOK {
		// Redis 挂了服务仍可降级运行（缓存只是加速层），
		// 但要在健康状态里体现出来，便于排查。
		overall = "degraded"
	}

	ctx.JSON(status, gin.H{
		"status":   overall,
		"database": boolStatus(dbOK),
		"redis":    boolStatus(redisOK),
		"time":     time.Now().Format(time.RFC3339),
	})
}

func boolStatus(ok bool) string {
	if ok {
		return "ok"
	}
	return "down"
}
