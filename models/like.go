package models

import "time"

// Like 点赞记录：一行代表「某个用户赞了某篇文章」。
//
// 设计要点：
//  1. 不用 gorm.Model，因为它自带 deleted_at 软删除。
//     点赞是「取消即删除」的语义，硬删除更合适——软删除会让
//     (user_id, article_id) 的唯一索引失效（取消后无法再点赞，
//     因为唯一索引仍认为记录存在）。这是很多人踩过的坑。
//  2. 联合唯一索引 (user_id, article_id) 是防重复点赞的唯一可靠手段。
//     应用层「先查再插」在并发下必然失效：两个请求同时查到「没点过」，
//     然后都执行插入，结果产生两行记录。
//  3. 计数不存这里。文章点赞总数是派生数据，存 Redis 缓存，
//     丢了可以用 SELECT COUNT(*) 重建。
type Like struct {
	ID        uint      `gorm:"primaryKey"`
	UserID    uint      `gorm:"not null;uniqueIndex:uk_user_article,priority:1"`
	ArticleID uint      `gorm:"not null;uniqueIndex:uk_user_article,priority:2;index"`
	CreatedAt time.Time `gorm:"index"` // 用于「我赞过的文章」按时间排序
}
