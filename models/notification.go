package models

import "time"

// 通知类型常量。用字符串而非数字枚举：
//   - 数据库里可读，排查问题时不用查映射表；
//   - 前端可直接按类型字符串分支，无需维护枚举字典。
const (
	NotifyComment = "comment" // 我的文章被评论
	NotifyReply   = "reply"   // 我的评论被回复
	NotifyLike    = "like"    // 我的文章被点赞
	NotifyFollow  = "follow"  // 我被关注
)

// Notification 通知。
//
// 设计要点：
//   - RecipientID 收件人，ActorID 触发者。两者分开，便于前端显示「alice 评论了你的文章」。
//   - 关联字段用指针：不同类型的通知关联的对象不同。
//     评论类通知有 ArticleID + CommentID，关注类通知两者都为空。
//   - 不使用 gorm.Model：通知不需要软删除，已读用 IsRead 表达。
//     软删除会让「清理旧通知」变得复杂，而通知本身就是可丢弃的。
type Notification struct {
	ID uint `gorm:"primaryKey"`
	// 联合索引 (recipient_id, is_read)：服务「查我的未读数」这个最高频查询。
	RecipientID uint `gorm:"not null;index:idx_recipient_read,priority:1"`
	IsRead      bool `gorm:"not null;default:false;index:idx_recipient_read,priority:2"`
	// 联合索引 (recipient_id, created_at)：服务「查我的通知列表，按时间倒序」。
	// 与上面的索引配合，两个高频查询都能走索引。
	CreatedAt time.Time `gorm:"index:idx_recipient_created,priority:2"`
	ActorID   uint      `gorm:"not null;index"` // 触发者
	Type      string    `gorm:"type:varchar(16);not null"`

	// ArticleID 关联文章。评论、点赞类通知有值，关注类为空。
	ArticleID *uint `gorm:"index"`
	// CommentID 关联评论。评论、回复类通知有值。
	CommentID *uint `gorm:"index"`

	// 只读关联，用于列表展示「谁触发的」「哪篇文章」。
	// 注意不加 json:"-"，但 API 输出走 DTO，不会直接序列化 model。
	Actor   User     `gorm:"foreignKey:ActorID" json:"-"`
	Article *Article `gorm:"foreignKey:ArticleID" json:"-"`
	Comment *Comment `gorm:"foreignKey:CommentID" json:"-"`
}
