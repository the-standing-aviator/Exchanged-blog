package controllers

import (
	"exchangeapp/dto"
	"exchangeapp/services"
	"net/http"

	"github.com/gin-gonic/gin"
)

// CommentController 评论接口。
type CommentController struct {
	commentService services.CommentService
}

func NewCommentController(commentService services.CommentService) *CommentController {
	return &CommentController{commentService: commentService}
}

// Create 发表评论
//
//	@Summary		发表评论或回复
//	@Description	带 parent_id 表示回复，不带则为顶级评论。只支持两级（不能回复回复）。
//	@Description	父评论必须属于同一篇文章，否则返回 400。
//	@Tags			评论
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int							true	"文章 ID"
//	@Param			body	body		dto.CreateCommentRequest	true	"评论内容"
//	@Success		201		{object}	dto.Response{data=dto.CommentResponse}
//	@Failure		400		{object}	dto.Response	"参数非法 / 三级嵌套 / 父评论跨文章"
//	@Failure		401		{object}	dto.Response	"未登录"
//	@Failure		404		{object}	dto.Response	"文章或评论不存在"
//	@Router			/articles/{id}/comments [post]
func (c *CommentController) Create(ctx *gin.Context) {
	articleID, ok := parseID(ctx)
	if !ok {
		return
	}

	var req dto.CreateCommentRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.commentService.Create(ctx.GetString("username"), articleID, req)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusCreated, dto.OK(resp))
}

// List 评论列表
//
//	@Summary		评论列表
//	@Description	分页针对顶级评论，回复随顶级评论一起返回。已删除的评论保留占位
//	@Description	（content 为空、deleted=true），但不计入 total。
//	@Tags			评论
//	@Produce		json
//	@Param			id			path		int	true	"文章 ID"
//	@Param			page		query		int	false	"页码，默认 1"
//	@Param			page_size	query		int	false	"每页条数，默认 10，上限 100"
//	@Success		200			{object}	dto.Response{data=dto.CommentListResponse}
//	@Router			/articles/{id}/comments [get]
func (c *CommentController) List(ctx *gin.Context) {
	articleID, ok := parseID(ctx)
	if !ok {
		return
	}

	var query dto.CommentListQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.commentService.List(articleID, query)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// Delete 删除评论
//
//	@Summary		删除评论
//	@Description	软删除，保留占位以维持对话完整。幂等：重复删除返回成功。仅作者本人可操作。
//	@Tags			评论
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"评论 ID"
//	@Success		200	{object}	dto.Response
//	@Failure		401	{object}	dto.Response	"未登录"
//	@Failure		403	{object}	dto.Response	"无权操作该资源"
//	@Failure		404	{object}	dto.Response	"评论不存在"
//	@Router			/comments/{id} [delete]
func (c *CommentController) Delete(ctx *gin.Context) {
	commentID, ok := parseID(ctx)
	if !ok {
		return
	}

	if err := c.commentService.Delete(ctx.GetString("username"), commentID); err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(nil))
}
