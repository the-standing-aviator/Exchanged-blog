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

// Register 注册
//
//	@Summary		注册
//	@Description	用户名唯一（3~32 字符），密码 6~64 字符。注册成功直接返回 token，无需二次登录。
//	@Tags			认证
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dto.RegisterRequest	true	"注册信息"
//	@Success		201		{object}	dto.Response{data=dto.AuthResponse}
//	@Failure		400		{object}	dto.Response	"参数校验失败"
//	@Failure		409		{object}	dto.Response	"用户名已存在"
//	@Router			/auth/register [post]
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

// Login 登录
//
//	@Summary		登录
//	@Description	用户名不存在与密码错误返回同一错误，防止用户名枚举。
//	@Tags			认证
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dto.LoginRequest	true	"登录信息"
//	@Success		200		{object}	dto.Response{data=dto.AuthResponse}
//	@Failure		400		{object}	dto.Response	"参数校验失败"
//	@Failure		401		{object}	dto.Response	"用户名或密码错误"
//	@Router			/auth/login [post]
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

// Me 当前用户
//
//	@Summary		当前用户
//	@Description	返回 token 对应的用户名，供前端校验登录态是否仍然有效。
//	@Tags			认证
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	dto.Response{data=object{username=string}}
//	@Failure		401	{object}	dto.Response	"未登录或 token 无效"
//	@Router			/auth/me [get]
func (c *AuthController) Me(ctx *gin.Context) {
	username := ctx.GetString("username")
	ctx.JSON(http.StatusOK, dto.OK(gin.H{"username": username}))
}
