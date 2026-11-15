package controllers

import (
	"exchangeapp/config"
	"exchangeapp/dto"
	"exchangeapp/repositories"
	"exchangeapp/services"
	"net/http"

	"github.com/gin-gonic/gin"
)

// AuthController 持有认证业务依赖，不再直接操作数据库。
// 依赖的是 services.AuthService 接口，便于单测时替换成 mock。
type AuthController struct {
	authService services.AuthService
}

func NewAuthController(authService services.AuthService) *AuthController {
	return &AuthController{authService: authService}
}

// NewAuthServiceFromConfig 组装认证服务所需的依赖（仓库 + JWT 配置）。
func NewAuthServiceFromConfig(userRepo repositories.UserRepository) services.AuthService {
	return services.NewAuthService(
		userRepo,
		config.AppConfig.JWT.Secret,
		config.AppConfig.JWT.ExpireHours,
	)
}

// Register POST /api/auth/register
func (c *AuthController) Register(ctx *gin.Context) {
	var req dto.RegisterRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.authService.Register(req)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusCreated, dto.OK(resp))
}

// Login POST /api/auth/login
func (c *AuthController) Login(ctx *gin.Context) {
	var req dto.LoginRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.authService.Login(req)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// Me GET /api/auth/me —— 返回当前 token 对应的用户名，供前端校验登录态是否有效。
func (c *AuthController) Me(ctx *gin.Context) {
	username := ctx.GetString("username")
	ctx.JSON(http.StatusOK, dto.OK(gin.H{"username": username}))
}
