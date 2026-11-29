package router

import (
	"exchangeapp/controllers"
	"exchangeapp/fetcher"
	"exchangeapp/global"
	"exchangeapp/middleware"
	"exchangeapp/repositories"
	"exchangeapp/services"
	"exchangeapp/web"
	"fmt"
	"log"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	// 匿名导入以注册 swagger 文档（swag init 生成）
	_ "exchangeapp/api"
)

// SetupRouter 组装依赖并注册路由。
// 这里是整个应用唯一的「依赖装配点」：仓库 → 服务 → 控制器，
// 各层之间只认接口，所以更换实现只需改这一处。
func SetupRouter() *gin.Engine {
	// 用 gin.New() 而非 gin.Default()：
	// Default 会挂上 gin.Logger()，它写 os.Stdout，而我们的日志是
	// log.SetOutput 到文件的，两者不互通——访问日志会散落在两处。
	// 改用 gin.New() + 自己指定 Logger 的输出，让访问日志也进 app.log。
	r := gin.New()

	// Recovery 必须保留：handler panic 时返回 500 而不是让整个进程崩溃。
	r.Use(gin.Recovery())

	// 访问日志：写到标准库 log（已被 InitLogger 重定向到文件）。
	// 格式精简为「方法 路径 状态码 耗时 IP」，去掉 gin 默认的彩色输出
	// （文件里不需要颜色码）。
	r.Use(gin.LoggerWithFormatter(func(param gin.LogFormatterParams) string {
		return fmt.Sprintf("%s | %3d | %8s | %-15s | %-6s %s\n",
			param.TimeStamp.Format("2006-01-02 15:04:05"),
			param.StatusCode,
			param.Latency,
			param.ClientIP,
			param.Method,
			param.Path,
		)
	}))

	// Prometheus 指标采集中间件：放在最外层，确保所有请求都被记录。
	// 它会自动跳过 /metrics 和 /healthz，避免监控抓取污染业务指标。
	r.Use(middleware.PrometheusMetrics())

	// 可信代理配置。
	//
	// 这是安全关键：Gin 的 ctx.ClientIP() 会读 X-Forwarded-For，
	// 而默认信任所有来源。这意味着客户端只要自己伪造一个
	// X-Forwarded-For 头，就能让限流认为「每次都是不同 IP」，
	// 从而完全绕过限流。
	//
	// 正确做法：只信任我们自己的反向代理（Nginx 跑在本机）。
	// 部署在别的机器上时，把下面的地址换成代理的内网 IP。
	if err := r.SetTrustedProxies([]string{"127.0.0.1", "::1"}); err != nil {
		log.Printf("[warn] set trusted proxies failed: %v", err)
	}

	pageController := controllers.NewPageController()
	healthController := controllers.NewHealthController()

	// Prometheus 抓取端点。
	//
	// 安全考虑：这个端点会暴露所有路由和指标结构，
	// 生产环境应该只允许 Prometheus 服务器访问（Nginx 层加 IP 白名单），
	// 或者改到内网端口。当前配置只监听 127.0.0.1:3000，外网访问不到。
	r.GET("/metrics", gin.WrapH(promhttp.Handler()))

	// 健康检查放在最前面，且不加任何中间件：
	// 它要足够轻、足够快，供编排系统高频探测。
	r.GET("/healthz", healthController.Health)

	// Swagger UI：http://localhost:3000/swagger/index.html
	// 只在开发/演示环境暴露。生产环境应通过配置关闭或加访问限制，
	// 因为 API 文档会暴露所有接口结构，是攻击者的侦察信息源。
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	// 前端静态资源。路径 /static/app.css 命中 embed 里的 static/app.css。
	r.StaticFS("/static", web.StaticFS)

	// 前端首页。前端用 hash 路由（#/article/1），
	// 所有页面请求都落到同一个 HTML 外壳，由 JS 决定渲染什么。
	r.GET("/", pageController.Index)

	// ---- 依赖装配 ----
	userRepo := repositories.NewUserRepository(global.Db)
	articleRepo := repositories.NewArticleRepository(global.Db)
	tagRepo := repositories.NewTagRepository(global.Db)
	likeRepo := repositories.NewLikeRepository(global.Db)
	commentRepo := repositories.NewCommentRepository(global.Db)
	favoriteRepo := repositories.NewFavoriteRepository(global.Db)
	followRepo := repositories.NewFollowRepository(global.Db)
	rateRepo := repositories.NewExchangeRateRepository(global.Db)
	notifyRepo := repositories.NewNotificationRepository(global.Db)

	authService := controllers.NewAuthServiceFromConfig(userRepo)
	articleService := services.NewArticleService(articleRepo, tagRepo, userRepo)

	// 通知服务先建：评论/点赞/关注都要用它发通知。
	notifyService := services.NewNotificationService(notifyRepo, userRepo)

	likeService := services.NewLikeService(likeRepo, userRepo, articleRepo, global.RedisDB, notifyService)
	favoriteService := services.NewFavoriteService(favoriteRepo, articleRepo, userRepo)
	followService := services.NewFollowService(followRepo, userRepo, notifyService)
	rateService := services.NewExchangeRateService(rateRepo, global.RedisDB)

	// 评论服务注入 notifier：发评论时触发通知。
	commentService := services.NewCommentService(commentRepo, articleRepo, userRepo, notifyService)

	profileService := services.NewProfileService(
		userRepo, articleRepo, likeRepo, commentRepo, favoriteRepo, followRepo,
	)

	authController := controllers.NewAuthController(authService)
	articleController := controllers.NewArticleController(articleService)
	likeController := controllers.NewLikeController(likeService)
	commentController := controllers.NewCommentController(commentService)
	favoriteController := controllers.NewFavoriteController(favoriteService)
	followController := controllers.NewFollowController(followService)
	rateController := controllers.NewExchangeRateController(rateService)
	profileController := controllers.NewProfileController(profileService)
	notifyController := controllers.NewNotificationController(notifyService)

	// 启动汇率定时拉取任务。
	// 放在路由装配之后、路由注册之前——任务本身是异步的，
	// 不会阻塞服务启动。
	fetcher.NewRateFetcher(rateRepo, time.Hour).Start()

	// ---- 公开路由 ----
	// 全局请求体限制 1MB：足够放几万字的文章，同时挡住恶意大包。
	api := r.Group("/api", middleware.MaxBodySize(1<<20))
	{
		// 认证接口加严格限流：这两个接口是暴力破解和批量注册的主要目标。
		// 每 IP 每分钟 10 次——正常用户不可能一分钟登录 10 次以上，
		// 但足以让撞库攻击变得不划算。
		auth := api.Group("/auth", middleware.RateLimit(10, time.Minute))
		{
			auth.POST("/register", authController.Register)
			auth.POST("/login", authController.Login)
		}

		// 文章列表与详情无需登录：未注册用户也能浏览，这是内容社区的基本要求
		api.GET("/articles", articleController.List)
		api.GET("/articles/:id", articleController.GetByID)

		// 评论列表公开：游客也应能阅读讨论
		api.GET("/articles/:id/comments", commentController.List)

		// 关注/粉丝列表公开：社交产品的核心就是让人看到连接关系
		api.GET("/users/:id/following", followController.Following)
		api.GET("/users/:id/followers", followController.Followers)

		// 用户主页：公开，但登录后额外返回 is_following
		// 用 OptionalAuth 而非 AuthMiddleware：token 过期时仍能浏览，不被 401 挡住
		api.GET("/users/:id", middleware.OptionalAuthMiddleware(), followController.Profile)

		// 汇率：查询与换算公开，游客可用
		// 路径用短横线（kebab-case），符合 REST 惯例，与 /articles、/users 风格一致
		api.GET("/exchange-rates", rateController.List)
		api.GET("/exchange-rates/convert", rateController.Convert)
	}

	// ---- 需要登录的路由 ----
	// 用独立的 Group 而非 api.Use：api.Use 会作用于整个 api 分组，
	// 那样上面公开的 GET 也会被要求带 token。
	authed := api.Group("")
	authed.Use(middleware.AuthMiddleware())
	{
		authed.GET("/auth/me", authController.Me)

		// 写操作加宽松限流：每 IP 每分钟 60 次。
		// 正常用户发不出这么快，但能挡住脚本批量发文章/评论/点赞。
		// 只作用于写接口，读接口不限流（读是主要使用场景，且成本低）。
		write := authed.Group("", middleware.RateLimit(60, time.Minute))
		{
			write.POST("/articles", articleController.Create)
			write.PUT("/articles/:id", articleController.Update)
			write.DELETE("/articles/:id", articleController.Delete)
		}

		// 点赞：RESTful 三件套，均需登录（要知道「我」是否点过赞）
		authed.POST("/articles/:id/like", likeController.Like)
		authed.DELETE("/articles/:id/like", likeController.Unlike)
		authed.GET("/articles/:id/like", likeController.Status)

		// 评论：发表与删除需登录，列表公开（见上）
		authed.POST("/articles/:id/comments", commentController.Create)
		authed.DELETE("/comments/:id", commentController.Delete)

		// 收藏：全部需登录（收藏是私人数据）
		authed.POST("/articles/:id/favorite", favoriteController.Favorite)
		authed.DELETE("/articles/:id/favorite", favoriteController.Unfavorite)
		authed.GET("/articles/:id/favorite", favoriteController.Status)
		// 用 me 而非 :id：服务端自己决定查谁，从路径上消除越权面
		authed.GET("/users/me/favorites", favoriteController.List)

		// 关注/取关需登录（必须有「我」这个主体）
		authed.POST("/users/:id/follow", followController.Follow)
		authed.DELETE("/users/:id/follow", followController.Unfollow)

		// 汇率录入需登录；定时任务已自动拉取，此接口用于手工补录兜底
		authed.POST("/exchange-rates", rateController.Create)

		// 个人中心
		authed.GET("/users/me", profileController.Me)
		authed.PUT("/users/me", profileController.UpdateMe)
		authed.GET("/users/me/articles", profileController.MyArticles)
		authed.GET("/users/me/likes", profileController.MyLiked)
		authed.GET("/users/me/comments", profileController.MyCommented)
		// 关注/粉丝列表必须用不带 :id 的路径：
		// /users/me/following 会命中 /users/:id/following，把 "me" 当 ID 解析失败。
		authed.GET("/users/me/following", profileController.MyFollowing)
		authed.GET("/users/me/followers", profileController.MyFollowers)

		// 通知
		authed.GET("/notifications", notifyController.List)
		authed.GET("/notifications/unread-count", notifyController.UnreadCount)
		authed.PUT("/notifications/read-all", notifyController.MarkAllRead)
		authed.PUT("/notifications/:id/read", notifyController.MarkRead)
	}

	return r
}
