package controllers

import (
	"exchangeapp/dto"
	"exchangeapp/services"
	"net/http"

	"github.com/gin-gonic/gin"
)

// NotificationController 通知接口。
type NotificationController struct {
	notifyService services.NotificationService
}

func NewNotificationController(notifyService services.NotificationService) *NotificationController {
	return &NotificationController{notifyService: notifyService}
}

// List 通知列表
//
//	@Summary		我的通知
//	@Description	按时间倒序。响应里的 unread_count 是未读总数，前端不必再单独请求。
//	@Tags			通知
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page		query		int		false	"页码"
//	@Param			page_size	query		int		false	"每页条数"
//	@Param			unread_only	query		bool	false	"只看未读"
//	@Success		200			{object}	dto.Response{data=dto.NotificationListResponse}
//	@Failure		401			{object}	dto.Response	"未登录"
//	@Router			/notifications [get]
func (c *NotificationController) List(ctx *gin.Context) {
	var query dto.NotificationListQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.notifyService.List(ctx.GetString("username"), query)
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// UnreadCount 未读数
//
//	@Summary		未读通知数
//	@Description	前端轮询这个接口更新红点，建议 30 秒一次。
//	@Tags			通知
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	dto.Response{data=dto.UnreadCountResponse}
//	@Failure		401	{object}	dto.Response	"未登录"
//	@Router			/notifications/unread-count [get]
func (c *NotificationController) UnreadCount(ctx *gin.Context) {
	count, err := c.notifyService.UnreadCount(ctx.GetString("username"))
	if err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, dto.OK(dto.UnreadCountResponse{Count: count}))
}

// MarkRead 标记单条已读
//
//	@Summary		标记单条通知已读
//	@Description	只能标记自己的通知；标记别人的返回 404。
//	@Tags			通知
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"通知 ID"
//	@Success		200	{object}	dto.Response
//	@Failure		401	{object}	dto.Response	"未登录"
//	@Failure		404	{object}	dto.Response	"通知不存在"
//	@Router			/notifications/{id}/read [put]
func (c *NotificationController) MarkRead(ctx *gin.Context) {
	id, ok := parseID(ctx)
	if !ok {
		return
	}

	if err := c.notifyService.MarkRead(ctx.GetString("username"), id); err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, dto.OK(nil))
}

// MarkAllRead 全部已读
//
//	@Summary		全部标记已读
//	@Tags			通知
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	dto.Response
//	@Failure		401	{object}	dto.Response	"未登录"
//	@Router			/notifications/read-all [put]
func (c *NotificationController) MarkAllRead(ctx *gin.Context) {
	if err := c.notifyService.MarkAllRead(ctx.GetString("username")); err != nil {
		respondError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, dto.OK(nil))
}
