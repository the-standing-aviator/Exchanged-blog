package router

import (
	"exchangeapp/controllers"
	"exchangeapp/global"
	"exchangeapp/middleware"
	"exchangeapp/repositories"
	"exchangeapp/services"

	"github.com/gin-gonic/gin"
)

// SetupRouter 组装依赖并注册路由。
// 这里是整个应用唯一的「依赖装配点」：仓库 → 服务 → 控制器，
// 各层之间只认接口，所以更换实现只需改这一处。
func SetupRouter() *gin.Engine {
	r := gin.Default()

	// ---- 依赖装配 ----
	userRepo := repositories.NewUserRepository(global.Db)
	articleRepo := repositories.NewArticleRepository(global.Db)
	tagRepo := repositories.NewTagRepository(global.Db)

	authService := controllers.NewAuthServiceFromConfig(userRepo)
	articleService := services.NewArticleService(articleRepo, tagRepo, userRepo)

	authController := controllers.NewAuthController(authService)
	articleController := controllers.NewArticleController(articleService)

	// ---- 公开路由 ----
	api := r.Group("/api")
	{
		auth := api.Group("/auth")
		{
			auth.POST("/register", authController.Register)
			auth.POST("/login", authController.Login)
		}

		// 文章列表与详情无需登录：未注册用户也能浏览，这是内容社区的基本要求
		api.GET("/articles", articleController.List)
		api.GET("/articles/:id", articleController.GetByID)

		api.GET("/exchangeRates", controllers.GetExchangeRates)
	}

	// ---- 需要登录的路由 ----
	// 用独立的 Group 而非 api.Use：api.Use 会作用于整个 api 分组，
	// 那样上面公开的 GET 也会被要求带 token。
	authed := api.Group("")
	authed.Use(middleware.AuthMiddleware())
	{
		authed.GET("/auth/me", authController.Me)

		authed.POST("/articles", articleController.Create)
		authed.PUT("/articles/:id", articleController.Update)
		authed.DELETE("/articles/:id", articleController.Delete)

		authed.POST("/exchangeRates", controllers.CreateExchangeRate)
	}

	return r
}
