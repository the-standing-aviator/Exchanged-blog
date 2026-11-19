package dto

import "time"

// UpdateProfileRequest 修改个人资料。
//
// Username 必填（当前不支持只改简介——前端总是提交完整表单，
// 避免「字段没传就保持不变」这种需要区分零值的语义）。
// Bio 可空，传空字符串表示清空简介。
type UpdateProfileRequest struct {
	Username string `json:"username" binding:"required,min=3,max=32" example:"alice"`
	Bio      string `json:"bio" binding:"max=200" example:"关注分布式系统与汇率市场"`
}

// MyProfileResponse 当前登录用户的完整资料，用于个人中心页。
type MyProfileResponse struct {
	ID             uint      `json:"id"`
	Username       string    `json:"username"`
	Bio            string    `json:"bio"`
	ArticleCount   int64     `json:"article_count"`
	FollowingCount int64     `json:"following_count"`
	FollowerCount  int64     `json:"follower_count"`
	LikeCount      int64     `json:"like_count"`     // 我点赞过的文章数
	FavoriteCount  int64     `json:"favorite_count"` // 我收藏的文章数
	CreatedAt      time.Time `json:"created_at"`
}

// PublicProfileResponse 他人主页的公开资料。
//
// 与 MyProfileResponse 的区别：
//   - 不含 CreatedAt（注册时间属于隐私）
//   - 含 IsFollowing（当前用户是否已关注他）
type PublicProfileResponse struct {
	ID             uint   `json:"id"`
	Username       string `json:"username"`
	Bio            string `json:"bio"`
	ArticleCount   int64  `json:"article_count"`
	FollowingCount int64  `json:"following_count"`
	FollowerCount  int64  `json:"follower_count"`
	IsFollowing    bool   `json:"is_following"`
}
