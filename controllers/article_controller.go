package controllers

import (
	"exchangeapp/dto"
	"exchangeapp/services"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// ArticleController 持有文章业务依赖。
type ArticleController struct {
	articleService services.ArticleService
}

func NewArticleController(articleService services.ArticleService) *ArticleController {
	return &ArticleController{articleService: articleService}
}

// Create POST /api/articles（需登录）
func (c *ArticleController) Create(ctx *gin.Context) {
	var req dto.CreateArticleRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		respondBindError(ctx, err)
		return
	}

	// username 由 AuthMiddleware 在鉴权通过后写入，是可信的；不要从请求体里取作者。
	username := ctx.GetString("username")

	resp, err := c.articleService.Create(username, req)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusCreated, dto.OK(resp))
}

// List GET /api/articles?page=1&page_size=10&keyword=xx&tag=yy（无需登录）
func (c *ArticleController) List(ctx *gin.Context) {
	var query dto.ArticleListQuery
	// ShouldBindQuery 绑定 URL 查询串；binding 标签负责 page>=1、page_size<=100 的校验
	if err := ctx.ShouldBindQuery(&query); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.articleService.List(query)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// GetByID GET /api/articles/:id（无需登录）
func (c *ArticleController) GetByID(ctx *gin.Context) {
	id, ok := parseID(ctx)
	if !ok {
		return
	}

	resp, err := c.articleService.GetByID(id)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// Update PUT /api/articles/:id（需登录且为作者本人）
func (c *ArticleController) Update(ctx *gin.Context) {
	id, ok := parseID(ctx)
	if !ok {
		return
	}

	var req dto.UpdateArticleRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.articleService.Update(ctx.GetString("username"), id, req)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// Delete DELETE /api/articles/:id（需登录且为作者本人）
func (c *ArticleController) Delete(ctx *gin.Context) {
	id, ok := parseID(ctx)
	if !ok {
		return
	}

	if err := c.articleService.Delete(ctx.GetString("username"), id); err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(nil))
}

// parseID 解析路径参数 :id。解析失败时已写好 400 响应，调用方直接 return 即可。
func parseID(ctx *gin.Context) (uint, bool) {
	raw := ctx.Param("id")
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		// 不把 strconv 的原始错误抛给客户端，用户看不懂也不该看
		ctx.JSON(http.StatusBadRequest, dto.Fail(dto.CodeBadRequest, "无效的文章 ID"))
		return 0, false
	}
	return uint(id), true
}
