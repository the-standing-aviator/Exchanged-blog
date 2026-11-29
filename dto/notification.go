package dto

import "time"

// NotificationResponse 单条通知。
//
// Actor 与 Article 是可选的：关注类通知没有文章，
// 若触发者或文章已被删除，对应字段为 null，前端需要能处理。
type NotificationResponse struct {
	ID   uint   `json:"id"`
	Type string `json:"type"` // comment / reply / like / follow
	Read bool   `json:"read"`

	// ActorName 触发者用户名。前端显示「alice 评论了你的文章」。
	ActorName string `json:"actor_name"`

	// ArticleID / ArticleTitle 关联文章。关注类通知为 null。
	ArticleID    *uint  `json:"article_id"`
	ArticleTitle string `json:"article_title,omitempty"`
	// ArticleDeleted 文章已被作者删除。前端据此不渲染「查看原文」链接，
	// 避免用户点进去 404。关注类通知没有文章，此字段为 false。
	ArticleDeleted bool `json:"article_deleted,omitempty"`

	// CommentID 关联评论，便于前端点击跳转到对应楼。
	CommentID *uint `json:"comment_id"`
	// CommentPreview 评论内容摘要（截断），前端可直接展示。
	CommentPreview string `json:"comment_preview,omitempty"`

	CreatedAt time.Time `json:"created_at"`
}

// NotificationListQuery 通知列表查询参数。
type NotificationListQuery struct {
	Page     int `form:"page" binding:"min=0"`
	PageSize int `form:"page_size" binding:"min=0"`
	// UnreadOnly 只看未读。前端「未读」筛选页签使用。
	UnreadOnly bool `form:"unread_only"`
}

// NotificationListResponse 通知列表。
type NotificationListResponse struct {
	List     []NotificationResponse `json:"list"`
	Total    int64                  `json:"total"`
	Page     int                    `json:"page"`
	PageSize int                    `json:"page_size"`
	// UnreadCount 未读总数。每次拉列表都带上，
	// 前端不必再单独请求一次未读数。
	UnreadCount int64 `json:"unread_count"`
}

// UnreadCountResponse 未读数。前端轮询这个接口更新红点。
type UnreadCountResponse struct {
	Count int64 `json:"count"`
}
