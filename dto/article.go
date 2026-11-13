package dto

import "time"

// CreateArticleRequest 创建文章请求。
type CreateArticleRequest struct {
	Title   string   `json:"title" binding:"required"`
	Content string   `json:"content" binding:"required"`
	Preview string   `json:"preview"` // 摘要，可选
	Tags    []string `json:"tags"`    // 标签名列表，可选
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
type ArticleListQuery struct {
	Page     int    `form:"page" binding:"omitempty,min=1"`
	PageSize int    `form:"page_size" binding:"omitempty,min=1,max=100"`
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
