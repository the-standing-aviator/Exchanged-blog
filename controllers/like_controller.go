package controllers

import (
	"exchangeapp/dto"
	"exchangeapp/services"
	"net/http"

	"github.com/gin-gonic/gin"
)

// LikeController 点赞接口。
//
// API 设计为 RESTful 而非 toggle：
//
//	POST   /api/articles/:id/like  点赞（幂等：点两次结果仍是「已点赞」）
//	DELETE /api/articles/:id/like  取消（幂等：取消两次结果仍是「未点赞」）
//	GET    /api/articles/:id/like  查询状态
//
// 为什么不用 POST /like 做 toggle：
// toggle 非幂等——用户双击、网络重试、前端防抖失效时，结果会翻来覆去，
// 最终状态取决于请求次数的奇偶性，不可预测。而幂等接口无论重复多少次，
// 结果都一致。这是 REST 用 PUT/DELETE 表达状态变更、而非用 POST 做动作的核心原因。
type LikeController struct {
	likeService services.LikeService
}

func NewLikeController(likeService services.LikeService) *LikeController {
	return &LikeController{likeService: likeService}
}

// Like 点赞
//
//	@Summary		点赞
//	@Description	幂等：重复点赞返回成功，计数不重复增加。采用 PUT 语义而非 toggle，
//	@Description	避免用户双击或网络重试导致状态反复。
//	@Tags			点赞
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"文章 ID"
//	@Success		200	{object}	dto.Response{data=dto.LikeResponse}
//	@Failure		401	{object}	dto.Response	"未登录"
//	@Failure		404	{object}	dto.Response	"文章不存在"
//	@Router			/articles/{id}/like [post]
func (c *LikeController) Like(ctx *gin.Context) {
	id, ok := parseID(ctx)
	if !ok {
		return
	}

	resp, err := c.likeService.Like(ctx.GetString("username"), id)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// Unlike 取消点赞
//
//	@Summary		取消点赞
//	@Description	幂等：未点赞时取消也返回成功。
//	@Tags			点赞
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"文章 ID"
//	@Success		200	{object}	dto.Response{data=dto.LikeResponse}
//	@Failure		401	{object}	dto.Response	"未登录"
//	@Router			/articles/{id}/like [delete]
func (c *LikeController) Unlike(ctx *gin.Context) {
	id, ok := parseID(ctx)
	if !ok {
		return
	}

	resp, err := c.likeService.Unlike(ctx.GetString("username"), id)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// Status 点赞状态
//
//	@Summary		查询点赞状态
//	@Description	返回当前用户是否已点赞以及文章的总点赞数。计数优先读 Redis 缓存。
//	@Tags			点赞
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"文章 ID"
//	@Success		200	{object}	dto.Response{data=dto.LikeStatusResponse}
//	@Failure		401	{object}	dto.Response	"未登录"
//	@Failure		404	{object}	dto.Response	"文章不存在"
//	@Router			/articles/{id}/like [get]
func (c *LikeController) Status(ctx *gin.Context) {
	id, ok := parseID(ctx)
	if !ok {
		return
	}

	resp, err := c.likeService.GetStatus(ctx.GetString("username"), id)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}
