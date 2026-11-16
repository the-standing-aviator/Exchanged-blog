package controllers

import (
	"exchangeapp/dto"
	"exchangeapp/services"
	"net/http"

	"github.com/gin-gonic/gin"
)

// FollowController 关注接口。
//
// 权限划分：
//   - 关注/取关需登录（必须有「我」这个主体）
//   - 关注列表、粉丝列表、用户主页公开（社交产品的核心是让人看到连接关系）
type FollowController struct {
	followService services.FollowService
}

func NewFollowController(followService services.FollowService) *FollowController {
	return &FollowController{followService: followService}
}

// Follow POST /api/users/:id/follow（需登录）
func (c *FollowController) Follow(ctx *gin.Context) {
	targetID, ok := parseID(ctx)
	if !ok {
		return
	}

	resp, err := c.followService.Follow(ctx.GetString("username"), targetID)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// Unfollow DELETE /api/users/:id/follow（需登录）
func (c *FollowController) Unfollow(ctx *gin.Context) {
	targetID, ok := parseID(ctx)
	if !ok {
		return
	}

	resp, err := c.followService.Unfollow(ctx.GetString("username"), targetID)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// Following GET /api/users/:id/following（公开）
func (c *FollowController) Following(ctx *gin.Context) {
	targetID, ok := parseID(ctx)
	if !ok {
		return
	}

	var query dto.FollowListQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.followService.ListFollowing(targetID, query)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// Followers GET /api/users/:id/followers（公开）
func (c *FollowController) Followers(ctx *gin.Context) {
	targetID, ok := parseID(ctx)
	if !ok {
		return
	}

	var query dto.FollowListQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.followService.ListFollowers(targetID, query)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// Profile GET /api/users/:id（公开）
//
// 未登录也能访问：主页是公开数据。若请求带了有效 token，
// 中间件会写入 username，此时额外返回「我是否已关注他」。
// 用 OptionalAuth 而非 AuthMiddleware，见路由配置。
func (c *FollowController) Profile(ctx *gin.Context) {
	targetID, ok := parseID(ctx)
	if !ok {
		return
	}

	// 未登录时 GetString 返回空字符串，service 据此跳过 IsFollowing 查询
	resp, err := c.followService.Profile(targetID, ctx.GetString("username"))
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}
