package dto

// LikeResponse 点赞/取消点赞后的状态。
// 同时返回「是否已赞」和「最新总数」，前端拿到响应就能直接更新 UI，
// 不需要再发一次查询请求。
type LikeResponse struct {
	Liked bool  `json:"liked"` // true=已点赞，false=未点赞
	Likes int64 `json:"likes"` // 该文章当前点赞总数
}

// LikeStatusResponse 查询点赞状态。
type LikeStatusResponse struct {
	Liked bool  `json:"liked"`
	Likes int64 `json:"likes"`
}
