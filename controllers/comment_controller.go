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

// Create POST /api/articles/:id/comments（需登录）
// 请求体带 parent_id 时为回复，不带则为顶级评论。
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

// List GET /api/articles/:id/comments（无需登录，游客可浏览）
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

// Delete DELETE /api/comments/:id（需登录且为评论作者）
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
