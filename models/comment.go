package models

import "gorm.io/gorm"

// Comment 评论。采用「楼层 + 楼内互评」结构：
//
//	id=1  parent_id=NULL, reply_to_id=NULL  →  第一楼（楼主）
//	id=2  parent_id=1,    reply_to_id=NULL  →  回复楼主
//	id=3  parent_id=1,    reply_to_id=2     →  在同一楼里回复 #2（显示「回复 alice」）
//	id=4  parent_id=1,    reply_to_id=3     →  在同一楼里回复 #3（显示「回复 bob」）
//	id=5  parent_id=4,    reply_to_id=...   →  ❌ 不允许，楼里不能再起楼
//
// 两个字段的分工：
//   - ParentID 决定「属于哪一楼」。所有回复的 ParentID 都指向同一个顶级评论，
//     因此楼层不会嵌套，前端只需要渲染「楼 + 楼内平铺的回复」。
//   - ReplyToID 决定「回复的是楼里哪一条」，用于显示「回复 @某人」，
//     也用于给被回复者发通知。为空表示直接回复楼主。
//
// 为什么不用三层嵌套的 parent_id：
// 那样查询要递归，前端要处理无限缩进；而「楼内互评」在体验上已经足够——
// 所有对话都在同一楼里平铺展开，谁回复了谁一目了然。
//
// 删除策略：软删除 + 保留占位。
// 硬删除会让别人的回复指向不存在的评论，前端渲染出现空洞；
// 保留占位并显示「该评论已删除」，对话结构完整。
type Comment struct {
	gorm.Model
	// 联合索引 (article_id, parent_id)：服务「查某文章的顶级评论」
	// （WHERE article_id=? AND parent_id IS NULL，走最左前缀 + 第二列）。
	ArticleID uint   `gorm:"not null;index:idx_article_parent,priority:1"`
	UserID    uint   `gorm:"not null;index"`
	Content   string `gorm:"type:varchar(500);not null"`
	// ParentID 为 nil 表示自己就是楼（顶级评论）。用指针而非 uint，
	// 因为 0 无法区分「没有父评论」和「父评论 ID 是 0」。
	//
	// 单独建 index 而非只依赖联合索引：查回复是 WHERE parent_id IN (?)，
	// 跳过了联合索引的左列 article_id，违反最左前缀原则，用不上该索引。
	ParentID *uint `gorm:"index:idx_article_parent,priority:2;index"`
	// ReplyToID 指向被回复的那条评论（可以是楼主，也可以是楼内其他人）。
	// nil 表示直接回复楼主，前端不显示「回复 @某人」。
	// 被回复者收到一条 reply 类型通知。
	ReplyToID *uint `gorm:"index"`
	// Author 只读关联，json:"-" 防止序列化递归与密码泄露。
	Author User `gorm:"foreignKey:UserID" json:"-"`
	// ReplyTo 指向被回复的那条评论（自关联）。
	//
	// 类型必须是 *Comment 而不是 *User：字段名 ReplyTo + 类型 *User 会让
	// GORM 推断成「ReplyToID 指向 users.id」，建出错误的外键约束，
	// 插入时因 reply_to_id 不是合法 user id 而报外键错误。
	// 这里要的是「回复了哪条评论」，所以指向 comments 表自己。
	// 显示「回复 @某人」时用 ReplyTo.Author.Username。
	ReplyTo *Comment `gorm:"foreignKey:ReplyToID" json:"-"`
}
