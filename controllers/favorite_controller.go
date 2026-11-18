package controllers

import (
	"exchangeapp/dto"
	"exchangeapp/services"
	"net/http"

	"github.com/gin-gonic/gin"
)

// FavoriteController 收藏接口。
//
// 路径设计：POST/DELETE /api/articles/:id/favorite 是「对文章的操作」，
// GET /api/users/me/favorites 是「我的私人列表」。
//
// 「我的收藏」用 me 而不是 :id，是为了从路径上消除越权面：
// 收藏属于私人数据，若做成 /users/:id/favorites 就必须额外校验
// id == 当前用户，漏掉就是越权。用 me 则服务端自己决定查谁，
// 客户端无从干预。
type FavoriteController struct {
	favoriteService services.FavoriteService
}

func NewFavoriteController(favoriteService services.FavoriteService) *FavoriteController {
	return &FavoriteController{favoriteService: favoriteService}
}

// Favorite 收藏
//
//	@Summary		收藏文章
//	@Description	幂等：重复收藏返回成功。
//	@Tags			收藏
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"文章 ID"
//	@Success		200	{object}	dto.Response{data=dto.FavoriteResponse}
//	@Failure		401	{object}	dto.Response	"未登录"
//	@Failure		404	{object}	dto.Response	"文章不存在"
//	@Router			/articles/{id}/favorite [post]
func (c *FavoriteController) Favorite(ctx *gin.Context) {
	id, ok := parseID(ctx)
	if !ok {
		return
	}

	resp, err := c.favoriteService.Favorite(ctx.GetString("username"), id)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// Unfavorite 取消收藏
//
//	@Summary		取消收藏
//	@Description	幂等：未收藏时取消也返回成功。
//	@Tags			收藏
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"文章 ID"
//	@Success		200	{object}	dto.Response{data=dto.FavoriteResponse}
//	@Failure		401	{object}	dto.Response	"未登录"
//	@Router			/articles/{id}/favorite [delete]
func (c *FavoriteController) Unfavorite(ctx *gin.Context) {
	id, ok := parseID(ctx)
	if !ok {
		return
	}

	resp, err := c.favoriteService.Unfavorite(ctx.GetString("username"), id)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// Status 收藏状态
//
//	@Summary		查询收藏状态
//	@Tags			收藏
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"文章 ID"
//	@Success		200	{object}	dto.Response{data=dto.FavoriteResponse}
//	@Failure		401	{object}	dto.Response	"未登录"
//	@Router			/articles/{id}/favorite [get]
func (c *FavoriteController) Status(ctx *gin.Context) {
	id, ok := parseID(ctx)
	if !ok {
		return
	}

	resp, err := c.favoriteService.Status(ctx.GetString("username"), id)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// List 我的收藏
//
//	@Summary		我的收藏列表
//	@Description	按收藏时间倒序（非文章发布时间）。已删除的文章不会出现。
//	@Description	路径用 me 而非 :id，从设计上消除越权面。
//	@Tags			收藏
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page		query		int	false	"页码，默认 1"
//	@Param			page_size	query		int	false	"每页条数，默认 10，上限 100"
//	@Success		200			{object}	dto.Response{data=dto.FavoriteListResponse}
//	@Failure		401			{object}	dto.Response	"未登录"
//	@Router			/users/me/favorites [get]
func (c *FavoriteController) List(ctx *gin.Context) {
	var query dto.FavoriteListQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.favoriteService.List(ctx.GetString("username"), query)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}
