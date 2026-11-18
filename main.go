package main

import (
	"exchangeapp/config"
	"exchangeapp/router"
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
	config.InitConfig()
	r := router.SetupRouter()

	port := config.AppConfig.App.Port

	if port == "" {
		port = ":8080"
	}
	r.Run(port) // listen and serve on 0.0.0.0:8080
}
