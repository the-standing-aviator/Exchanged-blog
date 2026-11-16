package models

import "time"

// Follow 关注关系：一行代表「follower 关注了 following」。
//
// 为什么不用 GORM 的 many2many 自关联：
//   - many2many 生成的中间表两个外键列都叫 user_id，需要额外配置列名；
//   - 更重要的是我们需要「方向性」：A 关注 B 与 B 关注 A 是两条独立记录，
//     不是同一条关系的两个方向。显式中间表模型让语义一目了然。
//
// 同样不用 gorm.Model：软删除会让 (follower_id, following_id) 唯一索引失效，
// 取关后无法再次关注。
type Follow struct {
	ID uint `gorm:"primaryKey"`
	// FollowerID 关注者（主动方）
	FollowerID uint `gorm:"not null;uniqueIndex:uk_follow,priority:1"`
	// FollowingID 被关注者（被动方）
	// 单独 index 服务「查某人的粉丝」（WHERE following_id = ?），
	// 该查询跳过联合索引左列 follower_id，违反最左前缀。
	FollowingID uint      `gorm:"not null;uniqueIndex:uk_follow,priority:2;index"`
	CreatedAt   time.Time `gorm:"index"` // 关注时间，列表排序依据
}
