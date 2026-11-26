package main

import (
	"context"
	"errors"
	"exchangeapp/config"
	"exchangeapp/router"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

// 全局 API 元信息。swag init 会读取这些注解生成 docs/swagger.json。
//
//	@title			Exchanged-blog API
//	@version		1.0
//	@description	内容社区 + 汇率工具的 RESTful 后端服务。
//	@description
//	@description	统一响应格式：{code, message, data}，code=0 表示成功。
//	@description	错误码前三位对齐 HTTP 状态码（40000/40100/40300/40400/40900/50000）。
//	@description
//	@description	认证方式：请求头带 Authorization: Bearer <token>，
//	@description	token 由 /api/auth/register 或 /api/auth/login 获取。
//
//	@contact.name	the-standing-aviator
//
//	@host		localhost:3000
//	@BasePath	/api
//
//	@schemes	http
//
//	@securityDefinitions.apikey	BearerAuth
//	@in					header
//	@name				Authorization
//	@description		格式为 "Bearer <token>"，token 从登录接口获取
func main() {
	// 1. 运行模式。生产环境必须设 GIN_MODE=release：
	//    debug 模式会打印所有路由、记录详细请求日志，既拖慢性能，
	//    也把内部结构暴露给能看日志的人。
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	// 日志落盘 + 轮转。放在配置加载之前，这样配置阶段的错误也能被记录。
	// 日志目录可通过 LOG_DIR 覆盖，容器里通常挂载到 /app/logs。
	logDir := os.Getenv("LOG_DIR")
	if logDir == "" {
		logDir = "./logs"
	}
	closeLogger, err := config.InitLogger(logDir)
	if err != nil {
		log.Fatalf("init logger failed: %v", err)
	}
	defer closeLogger()

	config.InitConfig()

	// 2. 装配路由（内部会启动汇率定时拉取任务）
	r := router.SetupRouter()

	port := config.AppConfig.App.Port
	if port == "" {
		port = ":3000"
	}

	srv := &http.Server{
		Addr:    port,
		Handler: r,
		// 读超时：防止慢速请求（Slowloris 攻击）长期占用连接
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// 写超时：给导出类接口留足时间，但也不能无限等
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// 3. 优雅关闭：收到 SIGTERM/SIGINT 时先停止接收新请求，
	//    再等正在处理的请求完成（最多 15 秒），最后退出。
	//
	//    为什么重要：docker compose restart 或发版时会发 SIGTERM。
	//    不做优雅关闭的话，正在写库的请求会被硬切断，用户看到错误，
	//    严重时还可能留下不完整的数据。
	go func() {
		log.Printf("[info] server listening on %s (mode=%s)", port, gin.Mode())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server failed: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	log.Printf("[info] received signal %v, shutting down gracefully...", sig)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("[warn] graceful shutdown failed: %v", err)
	}
	log.Println("[info] server stopped")
}
