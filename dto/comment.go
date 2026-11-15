package dto

import "time"

// CreateCommentRequest 发表评论/回复。
// ParentID 为空表示顶级评论；非空表示回复该评论。
type CreateCommentRequest struct {
	Content  string `json:"content" binding:"required,min=1,max=500"`
	ParentID *uint  `json:"parent_id"` // 指针：区分「没传」和「传了 0」
}

// CommentResponse 单条评论。
// 已删除的评论 content 为空、deleted=true，但保留结构以维持对话完整性。
type CommentResponse struct {
	ID         uint              `json:"id"`
	Content    string            `json:"content"`
	Deleted    bool              `json:"deleted"`
	AuthorID   uint              `json:"author_id"`
	AuthorName string            `json:"author_name"`
	ParentID   *uint             `json:"parent_id"`
	CreatedAt  time.Time         `json:"created_at"`
	Replies    []CommentResponse `json:"replies,omitempty"` // 仅顶级评论带回复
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
