package models

import "time"

// Favorite 收藏记录：一行代表「某个用户收藏了某篇文章」。
//
// 与 Like 的对比（为什么设计不同）：
//   - Like 需要公开展示计数，所以额外维护 articles.likes 与 Redis 缓存；
//   - Favorite 不公开展示计数（文章上不显示「被收藏 N 次」），
//     唯一查询是「我的收藏列表」，属低频且必须查库拿文章详情，
//     因此不加缓存——加了只有复杂度没有收益。
//
// 同样不用 gorm.Model：软删除会让 (user_id, article_id) 唯一索引失效，
// 取消收藏后就无法再次收藏。
type Favorite struct {
	ID        uint      `gorm:"primaryKey"`
	UserID    uint      `gorm:"not null;uniqueIndex:uk_user_article_fav,priority:1"`
	ArticleID uint      `gorm:"not null;uniqueIndex:uk_user_article_fav,priority:2;index"`
	// CreatedAt 既是「收藏时间」，也是收藏列表的排序依据。
	CreatedAt time.Time `gorm:"index"`
}
