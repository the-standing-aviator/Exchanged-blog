package controllers

import (
	"errors"
	"exchangeapp/dto"
	"exchangeapp/services"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

// 错误码与 HTTP 状态码的映射集中在这里，handler 里不再出现 magic number。
// 分层原则：service 只说「业务出了什么问题」，controller 负责翻译成 HTTP 语义。
func respondError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrUserExists):
		ctx.JSON(http.StatusConflict, dto.Fail(dto.CodeConflict, "用户名已存在"))

	case errors.Is(err, services.ErrUsernameTaken):
		ctx.JSON(http.StatusConflict, dto.Fail(dto.CodeConflict, "该用户名已被占用，请换一个"))

	case errors.Is(err, services.ErrNotificationNotFound):
		ctx.JSON(http.StatusNotFound, dto.Fail(dto.CodeNotFound, "通知不存在"))

	case errors.Is(err, services.ErrInvalidCredentials):
		ctx.JSON(http.StatusUnauthorized, dto.Fail(dto.CodeUnauthorized, "用户名或密码错误"))

	case errors.Is(err, services.ErrArticleNotFound):
		ctx.JSON(http.StatusNotFound, dto.Fail(dto.CodeNotFound, "文章不存在"))

	case errors.Is(err, services.ErrCommentNotFound):
		ctx.JSON(http.StatusNotFound, dto.Fail(dto.CodeNotFound, "评论不存在"))

	case errors.Is(err, services.ErrNestedTooDeep):
		ctx.JSON(http.StatusBadRequest, dto.Fail(dto.CodeBadRequest, "评论最多支持两级回复"))

	case errors.Is(err, services.ErrParentMismatch):
		// 用 400 而非 404：父评论确实存在，只是不属于这篇文章，
		// 属于「请求参数不合法」而不是「资源不存在」。
		ctx.JSON(http.StatusBadRequest, dto.Fail(dto.CodeBadRequest, "父评论不属于该文章"))

	case errors.Is(err, services.ErrUserNotFound):
		ctx.JSON(http.StatusNotFound, dto.Fail(dto.CodeNotFound, "用户不存在"))

	case errors.Is(err, services.ErrCannotFollowSelf):
		// 用 400 而非 403：这不是权限问题，是请求本身不合法
		// （就像「不能给自己的文章点赞」一样，属于业务规则约束）。
		ctx.JSON(http.StatusBadRequest, dto.Fail(dto.CodeBadRequest, "不能关注自己"))

	case errors.Is(err, services.ErrRateNotFound):
		ctx.JSON(http.StatusNotFound, dto.Fail(dto.CodeNotFound, "该币种对的汇率不存在"))

	case errors.Is(err, services.ErrInvalidAmount):
		ctx.JSON(http.StatusBadRequest, dto.Fail(dto.CodeBadRequest, "金额格式非法或为负数"))

	case errors.Is(err, services.ErrInvalidRate):
		ctx.JSON(http.StatusBadRequest, dto.Fail(dto.CodeBadRequest, "汇率格式非法或必须为正数"))

	case errors.Is(err, services.ErrSameCurrency):
		ctx.JSON(http.StatusBadRequest, dto.Fail(dto.CodeBadRequest, "源币种与目标币种不能相同"))

	case errors.Is(err, services.ErrForbidden):
		ctx.JSON(http.StatusForbidden, dto.Fail(dto.CodeForbidden, "无权操作该资源"))

	default:
		// 未预期的错误：详细信息只进日志，绝不返回给客户端，
		// 否则可能泄露 SQL、表结构、文件路径等内部信息。
		log.Printf("[error] unhandled: %v", err)
		ctx.JSON(http.StatusInternalServerError, dto.Fail(dto.CodeInternal, "服务器内部错误"))
	}
}

// respondBindError 处理参数校验失败（ShouldBindJSON / ShouldBindQuery 返回的错误）。
func respondBindError(ctx *gin.Context, err error) {
	ctx.JSON(http.StatusBadRequest, dto.Fail(dto.CodeBadRequest, err.Error()))
}
