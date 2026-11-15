package models

import "gorm.io/gorm"

type Article struct {
	gorm.Model
	Title   string `gorm:"type:varchar(200);not null;index"`
	Content string `gorm:"type:text;not null"`
	// Preview 摘要：列表页展示，长度可控，用 varchar 便于未来做前缀检索。
	Preview string `gorm:"type:varchar(500)"`
	Likes   int    `gorm:"default:0"`
	// UserID 建索引：按作者查文章是高频查询（个人主页、我的文章）。
	UserID uint  `gorm:"index;not null"`
	Author User  `gorm:"foreignKey:UserID" json:"-"`
	Tags   []Tag `gorm:"many2many:article_tags;"`
}
