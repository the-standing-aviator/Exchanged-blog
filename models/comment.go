package models

import "gorm.io/gorm"

// Comment 评论。采用两级「楼中楼」结构：
//
//	id=1  parent_id=NULL  →  顶级评论（楼）
//	id=2  parent_id=1     →  回复
//	id=3  parent_id=2     →  ❌ 不允许（三级），service 层会拒绝
//
// 为什么限制两级：
//   - 两级只需两次查询（顶级一次 + 回复按 parent_id IN 批量一次），
//     无限嵌套需要递归 CTE 或闭包表，查询复杂度大幅上升。
//   - 移动端屏幕宽度不足以展示深层缩进，产品上也不需要。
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
	// ParentID 为 nil 表示顶级评论。用指针而非 uint，
	// 因为 0 无法区分「没有父评论」和「父评论 ID 是 0」。
	//
	// 单独建 index 而非只依赖联合索引：查回复是 WHERE parent_id IN (?)，
	// 跳过了联合索引的左列 article_id，违反最左前缀原则，用不上该索引。
	ParentID *uint `gorm:"index:idx_article_parent,priority:2;index"`
	// Author 只读关联，json:"-" 防止序列化递归与密码泄露。
	Author User `gorm:"foreignKey:UserID" json:"-"`
}
