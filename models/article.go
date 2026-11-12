package models

import "gorm.io/gorm"

// Article 文章。字段只关心数据库约束，API 形状由 dto 层负责。
type Article struct {
	gorm.Model
	Title   string `gorm:"not null"`
	Content string `gorm:"not null;type:text"`
	Preview string
	Likes   int    `gorm:"default:0"`
	UserID  uint   `gorm:"index;not null"` // 作者 ID，外键指向 users.id
	Author  User   `gorm:"foreignKey:UserID" json:"-"`
	Tags    []Tag  `gorm:"many2many:article_tags;"`
}
