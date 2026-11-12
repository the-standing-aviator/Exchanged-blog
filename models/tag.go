package models

import "gorm.io/gorm"

// Tag 文章标签。与 Article 是多对多关系，通过中间表 article_tags 关联。
type Tag struct {
	gorm.Model
	Name     string    `gorm:"uniqueIndex;not null"`
	Articles []Article `gorm:"many2many:article_tags;" json:"-"`
}
