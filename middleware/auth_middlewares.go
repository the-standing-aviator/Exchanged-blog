package middleware

import (
	"exchangeapp/config"
	"exchangeapp/dto"
	"exchangeapp/utils"
	"net/http"

	"github.com/gin-gonic/gin"
)

// usernameKey 是登录用户名的上下文键。抽成常量，避免各处手写字符串拼错。
const usernameKey = "username"

func AuthMiddleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		token := ctx.GetHeader("Authorization")
		if token == "" {
			// 响应格式与 controller 保持一致，前端只需写一套错误处理
			ctx.JSON(http.StatusUnauthorized, dto.Fail(dto.CodeUnauthorized, "缺少认证信息"))
			ctx.Abort() // 必须 Abort，否则会继续执行后面的 handler
			return
		}

		username, err := utils.ParseJWT(token, config.AppConfig.JWT.Secret)
		if err != nil {
			ctx.JSON(http.StatusUnauthorized, dto.Fail(dto.CodeUnauthorized, "认证信息无效或已过期"))
			ctx.Abort()
			return
		}

		// 把身份写入上下文，后续 handler 用 ctx.GetString("username") 取用
		ctx.Set(usernameKey, username)
		ctx.Next()
	}
}

// OptionalAuthMiddleware 可选鉴权：有 token 就解析，没有也放行。
//
// 用于「公开但登录后体验更好」的接口，如用户主页：
//   - 未登录：能看主页，但不知道「我是否已关注他」
//   - 已登录：额外返回 is_following
//
// 与 AuthMiddleware 的关键区别：token 无效时**不中断**，只是当作未登录。
// 这样即使 token 过期，用户仍能浏览公开内容，而不是被 401 挡住。
func OptionalAuthMiddleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		token := ctx.GetHeader("Authorization")
		if token == "" {
			ctx.Next()
			return
		}

		username, err := utils.ParseJWT(token, config.AppConfig.JWT.Secret)
		if err != nil {
			// token 无效不阻断请求，仅当作未登录
			ctx.Next()
			return
		}

		ctx.Set(usernameKey, username)
		ctx.Next()
	}
}
