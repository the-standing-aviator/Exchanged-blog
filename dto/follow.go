package dto

import "time"

// FollowResponse 关注/取关后的状态。
type FollowResponse struct {
	Following bool `json:"following"`
}

// UserBrief 用户简要信息，用于关注/粉丝列表。
// 绝不包含 password 等敏感字段——这是 DTO 与 model 分离的价值。
type UserBrief struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
}

// FollowListQuery 关注/粉丝列表查询参数。
type FollowListQuery struct {
	Page     int `form:"page" binding:"min=0"`
	PageSize int `form:"page_size" binding:"min=0"`
}

// FollowItem 关注/粉丝列表项：用户简要信息 + 关注时间。
type FollowItem struct {
	UserBrief
	FollowedAt time.Time `json:"followed_at"`
}

// FollowListResponse 关注/粉丝列表。
type FollowListResponse struct {
	List     []FollowItem `json:"list"`
	Total    int64        `json:"total"`
	Page     int          `json:"page"`
	PageSize int          `json:"page_size"`
}

// UserProfileResponse 用户主页信息：基本信息 + 关注/粉丝数 + 我是否已关注。
type UserProfileResponse struct {
	ID             uint   `json:"id"`
	Username       string `json:"username"`
	FollowingCount int64  `json:"following_count"` // 他关注了多少人
	FollowerCount  int64  `json:"follower_count"`  // 多少人关注他
	// IsFollowing 当前登录用户是否已关注他。未登录时为 false。
	IsFollowing bool `json:"is_following"`
}
