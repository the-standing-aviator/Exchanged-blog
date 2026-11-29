package repositories_test

import (
	"exchangeapp/models"
	"os"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// setupTestDB 连接测试数据库并迁移表结构，返回 *gorm.DB。
//
// 为什么要用独立的 blogdb_test 而不是开发库 blogdb：
// 集成测试会写入、删除数据，绝不能污染开发数据。
//
// 为什么用真实 MySQL 而不是 SQLite 内存库：
// 本项目的核心测试点依赖 MySQL 的具体行为——
//   - 联合唯一索引的冲突错误（SQLite 的错误码不同）
//   - GREATEST() 函数（SQLite 没有）
//   - DECIMAL 精度（SQLite 用动态类型）
//   - 软删除与 Unscoped 的配合
//
// 用 SQLite 测出来的「通过」在 MySQL 上可能不成立。
//
// 为什么用 t.Skip 而不是 t.Fatal：
// 没配数据库的环境（如 CI 的快速检查任务）跑 go test ./... 时，
// 集成测试应被跳过而不是失败。配置了 TEST_DB_DSN 才会真正执行。
func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TEST_DB_DSN 未设置，跳过集成测试。设置方式见 docs/development-journal.md")
	}

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		// 与生产配置保持一致：把数据库错误翻译为 GORM 领域错误
		TranslateError: true,
		// 测试时不打印 SQL，除非测试失败
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("连接测试数据库失败: %v", err)
	}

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
		t.Fatalf("迁移表结构失败: %v", err)
	}

	// 每个测试结束后清空数据，保证测试之间互不影响。
	// 用 TRUNCATE 而非 DELETE：重置自增 ID，让每个测试从干净状态开始。
	t.Cleanup(func() {
		cleanAllTables(t, db)
	})

	// 测试开始前也清一次：防止上次测试异常中断留下脏数据
	cleanAllTables(t, db)

	return db
}

// cleanAllTables 清空所有业务表。
// 注意顺序：先清关联表（有外键的），再清主表。
func cleanAllTables(t *testing.T, db *gorm.DB) {
	t.Helper()

	// 关闭外键检查，避免删除顺序问题
	if err := db.Exec("SET FOREIGN_KEY_CHECKS = 0").Error; err != nil {
		t.Fatalf("关闭外键检查失败: %v", err)
	}
	defer func() {
		if err := db.Exec("SET FOREIGN_KEY_CHECKS = 1").Error; err != nil {
			t.Fatalf("恢复外键检查失败: %v", err)
		}
	}()

	tables := []string{
		"article_tags",
		"likes",
		"comments",
		"favorites",
		"follows",
		"notifications",
		"articles",
		"tags",
		"exchange_rates",
		"users",
	}
	for _, table := range tables {
		if err := db.Exec("TRUNCATE TABLE " + table).Error; err != nil {
			// 表可能还不存在（首次运行），忽略
			t.Logf("清空表 %s 失败（可忽略）: %v", table, err)
		}
	}
}

// seedUser 创建一个用户并返回。
func seedUser(t *testing.T, db *gorm.DB, username string) *models.User {
	t.Helper()

	user := &models.User{Username: username, Password: "hashed-placeholder"}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("创建用户 %s 失败: %v", username, err)
	}
	return user
}

// seedArticle 创建一篇文章并返回。
func seedArticle(t *testing.T, db *gorm.DB, userID uint, title string) *models.Article {
	t.Helper()

	article := &models.Article{
		Title:   title,
		Content: "内容",
		Preview: "摘要",
		UserID:  userID,
	}
	if err := db.Create(article).Error; err != nil {
		t.Fatalf("创建文章失败: %v", err)
	}
	return article
}
