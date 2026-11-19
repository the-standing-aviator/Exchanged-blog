package config

import (
	"exchangeapp/global"
	"exchangeapp/models"
	"fmt"
	"log"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func initDB() {
	// 密码来自环境变量，其余连接信息来自配置文件
	dsn := fmt.Sprintf(
		"%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		AppConfig.Database.User,
		getEnv("DB_PASSWORD", ""),
		AppConfig.Database.Host,
		AppConfig.Database.Port,
		AppConfig.Database.Name,
	)

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		// 将各数据库驱动的错误统一翻译为 GORM 领域错误（如唯一键冲突 → ErrDuplicatedKey）
		TranslateError: true,
	})
	if err != nil {
		log.Fatalf("Failed to initialise database, got error: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("Failed to configure database, got error: %v", err)
	}
	sqlDB.SetMaxIdleConns(AppConfig.Database.MaxIdleConns)
	sqlDB.SetMaxOpenConns(AppConfig.Database.MaxOpenConns)
	sqlDB.SetConnMaxLifetime(time.Hour)

	global.Db = db

	// 启动时执行一次自动迁移，避免在每次请求里做 DDL
	if err := db.AutoMigrate(
		&models.User{},
		&models.Article{},
		&models.Tag{},
		&models.Like{},
		&models.Comment{},
		&models.Favorite{},
		&models.Follow{},
		&models.Notification{},
		&models.ExchangeRate{},
	); err != nil {
		log.Fatalf("Failed to migrate database, got error: %v", err)
	}
}
