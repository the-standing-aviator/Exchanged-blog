package models

import "gorm.io/gorm"

type User struct {
	gorm.Model
	// 显式指定 varchar：不指定时 GORM 在 MySQL 下会把 string 映射成 longtext，
	// 既浪费空间，也无法用于索引/排序。
	// 长度与 dto.RegisterRequest 的 max=32 保持一致。
	Username string `gorm:"type:varchar(32);uniqueIndex;not null"`
	// bcrypt 哈希固定 60 字符，留出余量给未来可能的算法升级（如 argon2 更长）。
	Password string `gorm:"type:varchar(255);not null"`
	// Bio 个人简介，可空。varchar(200) 足够一两句话，不做长文介绍。
	Bio string `gorm:"type:varchar(200)"`
}
