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
