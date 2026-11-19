package dto

import "time"

// CreateCommentRequest 发表评论/回复。
//
// 两种用法：
//   - 直接评论文章：两个字段都不传
//   - 回复某条评论：只传 ReplyToID，服务端自动推导 ParentID（所在楼层）
//
// 也兼容只传 ParentID 的老用法（等价于回复楼主）。
type CreateCommentRequest struct {
	Content string `json:"content" binding:"required,min=1,max=500"`
	// ParentID 楼层 ID（顶级评论）。客户端通常不需要传，
	// 传 ReplyToID 后服务端会自动推导。
	ParentID *uint `json:"parent_id"`
	// ReplyToID 被回复的评论 ID。可以是楼主，也可以是楼内其他人的评论。
	// 传了它，前端会显示「回复 @某人」，被回复者也会收到通知。
	ReplyToID *uint `json:"reply_to_id"`
}

// CommentResponse 单条评论。
// 已删除的评论 content 为空、deleted=true，但保留结构以维持对话完整性。
type CommentResponse struct {
	ID         uint   `json:"id"`
	Content    string `json:"content"`
	Deleted    bool   `json:"deleted"`
	AuthorID   uint   `json:"author_id"`
	AuthorName string `json:"author_name"`
	ParentID   *uint  `json:"parent_id"`
	// ReplyToID / ReplyToName 被回复的评论与作者，用于显示「回复 @某人」。
	// 直接回复楼主时为 null。
	ReplyToID   *uint             `json:"reply_to_id"`
	ReplyToName string            `json:"reply_to_name,omitempty"`
	CreatedAt   time.Time         `json:"created_at"`
	Replies     []CommentResponse `json:"replies,omitempty"` // 仅顶级评论带回复
}

// CommentListResponse 评论列表。分页针对顶级评论，回复随顶级评论一起返回。
type CommentListResponse struct {
	List     []CommentResponse `json:"list"`
	Total    int64             `json:"total"` // 顶级评论总数
	Page     int               `json:"page"`
	PageSize int               `json:"page_size"`
}

// CommentListQuery 评论列表查询参数。
type CommentListQuery struct {
	Page     int `form:"page" binding:"min=0"`
	PageSize int `form:"page_size" binding:"min=0"`
}
