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

// Like POST /api/articles/:id/like（需登录）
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

// Unlike DELETE /api/articles/:id/like（需登录）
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

// Status GET /api/articles/:id/like（需登录，因为要判断「我」是否点过赞）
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
