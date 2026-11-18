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

// Follow 关注
//
//	@Summary		关注用户
//	@Description	幂等。不能关注自己（400）。目标用户必须存在（404）。
//	@Tags			关注
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"用户 ID"
//	@Success		200	{object}	dto.Response{data=dto.FollowResponse}
//	@Failure		400	{object}	dto.Response	"不能关注自己"
//	@Failure		401	{object}	dto.Response	"未登录"
//	@Failure		404	{object}	dto.Response	"用户不存在"
//	@Router			/users/{id}/follow [post]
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

// Unfollow 取消关注
//
//	@Summary		取消关注
//	@Description	幂等：未关注时取消也返回成功。
//	@Tags			关注
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"用户 ID"
//	@Success		200	{object}	dto.Response{data=dto.FollowResponse}
//	@Failure		401	{object}	dto.Response	"未登录"
//	@Router			/users/{id}/follow [delete]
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

// Following 关注列表
//
//	@Summary		某人关注的人
//	@Description	公开数据，无需登录。已注销用户不会出现。
//	@Tags			关注
//	@Produce		json
//	@Param			id			path		int	true	"用户 ID"
//	@Param			page		query		int	false	"页码，默认 1"
//	@Param			page_size	query		int	false	"每页条数，默认 10，上限 100"
//	@Success		200			{object}	dto.Response{data=dto.FollowListResponse}
//	@Failure		404			{object}	dto.Response	"用户不存在"
//	@Router			/users/{id}/following [get]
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

// Followers 粉丝列表
//
//	@Summary		某人的粉丝
//	@Description	公开数据，无需登录。
//	@Tags			关注
//	@Produce		json
//	@Param			id			path		int	true	"用户 ID"
//	@Param			page		query		int	false	"页码，默认 1"
//	@Param			page_size	query		int	false	"每页条数，默认 10，上限 100"
//	@Success		200			{object}	dto.Response{data=dto.FollowListResponse}
//	@Failure		404			{object}	dto.Response	"用户不存在"
//	@Router			/users/{id}/followers [get]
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

// Profile 用户主页
//
//	@Summary		用户主页
//	@Description	公开数据，未登录也能访问。带有效 token 时额外返回 is_following。
//	@Description	使用 OptionalAuth 中间件：token 无效时不返回 401，而是降级为未登录。
//	@Tags			关注
//	@Produce		json
//	@Param			id	path		int	true	"用户 ID"
//	@Success		200	{object}	dto.Response{data=dto.UserProfileResponse}
//	@Failure		404	{object}	dto.Response	"用户不存在"
//	@Router			/users/{id} [get]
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
