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

// Create 创建文章
//
//	@Summary		创建文章
//	@Description	标签会自动去重并创建不存在的标签。文章与标签的写入在同一事务内完成。
//	@Tags			文章
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.CreateArticleRequest	true	"文章内容"
//	@Success		201		{object}	dto.Response{data=dto.ArticleResponse}
//	@Failure		400		{object}	dto.Response	"参数校验失败"
//	@Failure		401		{object}	dto.Response	"未登录"
//	@Router			/articles [post]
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

// List 文章列表
//
//	@Summary		文章列表
//	@Description	支持分页、关键词搜索（标题+内容）、标签筛选。列表项不含正文以减少传输量。
//	@Description	page_size 超过 100 会被截断为 100。
//	@Tags			文章
//	@Produce		json
//	@Param			page		query		int		false	"页码，默认 1"
//	@Param			page_size	query		int		false	"每页条数，默认 10，上限 100"
//	@Param			keyword		query		string	false	"标题或内容关键词"
//	@Param			tag			query		string	false	"标签名筛选"
//	@Success		200			{object}	dto.Response{data=dto.ArticleListResponse}
//	@Router			/articles [get]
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

// GetByID 文章详情
//
//	@Summary		文章详情
//	@Description	返回文章全文、标签与作者信息。
//	@Tags			文章
//	@Produce		json
//	@Param			id	path		int	true	"文章 ID"
//	@Success		200	{object}	dto.Response{data=dto.ArticleResponse}
//	@Failure		400	{object}	dto.Response	"无效的文章 ID"
//	@Failure		404	{object}	dto.Response	"文章不存在"
//	@Router			/articles/{id} [get]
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

// Update 更新文章
//
//	@Summary		更新文章
//	@Description	整体替换语义（PUT）：未传的字段会被置空。仅作者本人可操作。
//	@Tags			文章
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int							true	"文章 ID"
//	@Param			body	body		dto.UpdateArticleRequest	true	"新内容"
//	@Success		200		{object}	dto.Response{data=dto.ArticleResponse}
//	@Failure		400		{object}	dto.Response	"参数校验失败"
//	@Failure		401		{object}	dto.Response	"未登录"
//	@Failure		403		{object}	dto.Response	"无权操作该资源"
//	@Failure		404		{object}	dto.Response	"文章不存在"
//	@Router			/articles/{id} [put]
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

// Delete 删除文章
//
//	@Summary		删除文章
//	@Description	软删除。仅作者本人可操作。
//	@Tags			文章
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"文章 ID"
//	@Success		200	{object}	dto.Response
//	@Failure		401	{object}	dto.Response	"未登录"
//	@Failure		403	{object}	dto.Response	"无权操作该资源"
//	@Failure		404	{object}	dto.Response	"文章不存在"
//	@Router			/articles/{id} [delete]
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
