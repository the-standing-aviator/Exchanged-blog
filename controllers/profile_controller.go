package controllers

import (
	"exchangeapp/dto"
	"exchangeapp/services"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ProfileController 个人资料与「我的内容」。
type ProfileController struct {
	profileService services.ProfileService
}

func NewProfileController(profileService services.ProfileService) *ProfileController {
	return &ProfileController{profileService: profileService}
}

// Me 我的资料
//
//	@Summary		我的完整资料
//	@Description	含各项统计：文章数、关注数、粉丝数、点赞数、收藏数。
//	@Tags			个人中心
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	dto.Response{data=dto.MyProfileResponse}
//	@Failure		401	{object}	dto.Response	"未登录"
//	@Router			/users/me [get]
func (c *ProfileController) Me(ctx *gin.Context) {
	resp, err := c.profileService.Me(ctx.GetString("username"))
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// UpdateMe 修改资料
//
//	@Summary		修改用户名与个人简介
//	@Description	改名后历史文章与评论会自动显示新名字（作者名是查询时关联出来的）。
//	@Description	新用户名若已被占用返回 409。
//	@Tags			个人中心
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.UpdateProfileRequest	true	"新资料"
//	@Success		200		{object}	dto.Response{data=dto.MyProfileResponse}
//	@Failure		400		{object}	dto.Response	"参数校验失败"
//	@Failure		401		{object}	dto.Response	"未登录"
//	@Failure		409		{object}	dto.Response	"用户名已被占用"
//	@Router			/users/me [put]
func (c *ProfileController) UpdateMe(ctx *gin.Context) {
	var req dto.UpdateProfileRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.profileService.UpdateMe(ctx.GetString("username"), req)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// MyArticles 我发布的文章
//
//	@Summary		我发布的文章
//	@Tags			个人中心
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page		query		int	false	"页码"
//	@Param			page_size	query		int	false	"每页条数"
//	@Success		200			{object}	dto.Response{data=dto.ArticleListResponse}
//	@Router			/users/me/articles [get]
func (c *ProfileController) MyArticles(ctx *gin.Context) {
	var query dto.ArticleListQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.profileService.MyArticles(ctx.GetString("username"), query)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// MyLiked 我点赞过的文章
//
//	@Summary		我点赞过的文章
//	@Description	按点赞时间倒序（不是文章发布时间）。
//	@Tags			个人中心
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page		query		int	false	"页码"
//	@Param			page_size	query		int	false	"每页条数"
//	@Success		200			{object}	dto.Response{data=dto.ArticleListResponse}
//	@Router			/users/me/likes [get]
func (c *ProfileController) MyLiked(ctx *gin.Context) {
	page, pageSize := parsePaging(ctx)
	resp, err := c.profileService.MyLikedArticles(ctx.GetString("username"), page, pageSize)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// MyCommented 我评论过的文章
//
//	@Summary		我评论过的文章
//	@Description	按最近评论时间倒序，同一篇文章只出现一次。
//	@Tags			个人中心
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page		query		int	false	"页码"
//	@Param			page_size	query		int	false	"每页条数"
//	@Success		200			{object}	dto.Response{data=dto.ArticleListResponse}
//	@Router			/users/me/comments [get]
func (c *ProfileController) MyCommented(ctx *gin.Context) {
	page, pageSize := parsePaging(ctx)
	resp, err := c.profileService.MyCommentedArticles(ctx.GetString("username"), page, pageSize)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// parsePaging 从查询串读取分页参数，失败时用 0 让 service 归一化。
// 这里不做 400 校验：分页参数非法不该阻断「我的内容」这种浏览操作，
// 由 service 的归一化逻辑兜底。
func parsePaging(ctx *gin.Context) (int, int) {
	var q dto.ArticleListQuery
	_ = ctx.ShouldBindQuery(&q)
	return q.Page, q.PageSize
}

// MyFollowing 我的关注
//
//	@Summary		我关注的人
//	@Tags			个人中心
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page		query		int	false	"页码"
//	@Param			page_size	query		int	false	"每页条数"
//	@Success		200			{object}	dto.Response{data=dto.FollowListResponse}
//	@Failure		401			{object}	dto.Response	"未登录"
//	@Router			/users/me/following [get]
func (c *ProfileController) MyFollowing(ctx *gin.Context) {
	var query dto.FollowListQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.profileService.MyFollowing(ctx.GetString("username"), query)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// MyFollowers 我的粉丝
//
//	@Summary		我的粉丝
//	@Tags			个人中心
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page		query		int	false	"页码"
//	@Param			page_size	query		int	false	"每页条数"
//	@Success		200			{object}	dto.Response{data=dto.FollowListResponse}
//	@Failure		401			{object}	dto.Response	"未登录"
//	@Router			/users/me/followers [get]
func (c *ProfileController) MyFollowers(ctx *gin.Context) {
	var query dto.FollowListQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.profileService.MyFollowers(ctx.GetString("username"), query)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, dto.OK(resp))
}
