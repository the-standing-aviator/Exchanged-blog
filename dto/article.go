package dto

import "time"

// CreateArticleRequest 创建文章请求。
type CreateArticleRequest struct {
	Title   string   `json:"title" binding:"required" example:"Go 并发入门"`
	Content string   `json:"content" binding:"required" example:"goroutine 与 channel 的基本用法"`
	Preview string   `json:"preview" example:"并发基础"` // 摘要，可选
	Tags    []string `json:"tags" example:"Go,并发"`    // 标签名列表，可选
}

// UpdateArticleRequest 更新文章请求（整体替换可编辑字段）。
type UpdateArticleRequest struct {
	Title   string   `json:"title"`
	Content string   `json:"content"`
	Preview string   `json:"preview"`
	Tags    []string `json:"tags"`
}

// ArticleResponse 文章详情（含全文）。
type ArticleResponse struct {
	ID         uint      `json:"id"`
	Title      string    `json:"title"`
	Content    string    `json:"content"`
	Preview    string    `json:"preview"`
	Likes      int       `json:"likes"`
	Tags       []string  `json:"tags"`
	AuthorID   uint      `json:"author_id"`
	AuthorName string    `json:"author_name"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// ArticleSummary 文章列表项（不含全文，减少列表接口的数据传输量）。
type ArticleSummary struct {
	ID         uint      `json:"id"`
	Title      string    `json:"title"`
	Preview    string    `json:"preview"`
	Likes      int       `json:"likes"`
	Tags       []string  `json:"tags"`
	AuthorName string    `json:"author_name"`
	CreatedAt  time.Time `json:"created_at"`
}

// ArticleListQuery 文章列表查询参数（来自 URL 查询串）。
//
// 校验分工：dto 只拦「明显非法」的输入（负数、非数字），
// 「没传 → 用默认值」「太大 → 截断到上限」这类归一化交给 service，
// 因为那是业务策略而非格式问题。两处都写会产生语义冲突
// （binding 报 400，service 的截断逻辑永远走不到）。
// 注意不要用 omitempty：它会把 0 当作「没传」而跳过校验。
type ArticleListQuery struct {
	Page     int    `form:"page" binding:"min=0"`
	PageSize int    `form:"page_size" binding:"min=0"`
	Keyword  string `form:"keyword"` // 标题/内容关键词搜索
	Tag      string `form:"tag"`     // 按标签筛选
}

// ArticleListResponse 文章列表响应。
type ArticleListResponse struct {
	List     []ArticleSummary `json:"list"`
	Total    int64            `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"page_size"`
}
