package dto

import "time"

// FavoriteResponse 收藏/取消收藏后的状态。
type FavoriteResponse struct {
	Favorited bool `json:"favorited"`
}

// FavoriteListQuery 我的收藏列表查询参数。
type FavoriteListQuery struct {
	Page     int `form:"page" binding:"min=0"`
	PageSize int `form:"page_size" binding:"min=0"`
}

// FavoriteItem 收藏列表项：文章摘要 + 收藏时间。
//
// 复用 ArticleSummary 的字段形状，只额外带 favorited_at。
// 排序按收藏时间（而非文章发布时间）——用户想看「最近收藏的」。
type FavoriteItem struct {
	ArticleSummary
	FavoritedAt time.Time `json:"favorited_at"`
}

// FavoriteListResponse 我的收藏列表。
type FavoriteListResponse struct {
	List     []FavoriteItem `json:"list"`
	Total    int64          `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
}
