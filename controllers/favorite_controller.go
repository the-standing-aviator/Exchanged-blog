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

// Favorite POST /api/articles/:id/favorite（需登录）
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

// Unfavorite DELETE /api/articles/:id/favorite（需登录）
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

// Status GET /api/articles/:id/favorite（需登录）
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

// List GET /api/users/me/favorites（需登录）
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
