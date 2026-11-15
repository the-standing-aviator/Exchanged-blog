package models

import "gorm.io/gorm"

type Tag struct {
	gorm.Model
	// 标签名必须显式指定 varchar(32)：GORM 默认把 string 映射为 longtext，
	// 而 MySQL 不允许对 longtext 整列建唯一索引（Error 1170）。
	Name string `gorm:"type:varchar(32);uniqueIndex;not null"`
	// 反向关联加 json:"-"：Tag→Articles→Tags 会无限递归，序列化时直接死循环。
	Articles []Article `gorm:"many2many:article_tags;" json:"-"`
}
