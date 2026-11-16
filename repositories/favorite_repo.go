package repositories

import (
	"errors"
	"exchangeapp/models"
	"time"

	"gorm.io/gorm"
)

// FavoriteRepository 收藏数据访问接口。
type FavoriteRepository interface {
	// Create 创建收藏。已收藏时返回 ErrDuplicateKey；文章不存在返回 ErrNotFound。
	Create(userID, articleID uint) error
	// Delete 取消收藏。未收藏时返回 ErrNotFound。
	Delete(userID, articleID uint) error
	// Exists 判断是否已收藏。
	Exists(userID, articleID uint) (bool, error)
	// ListByUser 分页查某用户的收藏，按收藏时间倒序。
	// 返回文章列表、对应的收藏时间（一一对应）、以及总数。
	ListByUser(userID uint, offset, limit int) ([]models.Article, []time.Time, int64, error)
}

type favoriteRepository struct {
	db *gorm.DB
}

func NewFavoriteRepository(db *gorm.DB) FavoriteRepository {
	return &favoriteRepository{db: db}
}

func (r *favoriteRepository) Create(userID, articleID uint) error {
	// 先确认文章存在（且未被软删除），避免为不存在的文章留下孤儿收藏记录。
	// 这里不能只依赖外键：ArticleID 未声明外键约束。
	var count int64
	if err := r.db.Model(&models.Article{}).Where("id = ?", articleID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return ErrNotFound
	}

	fav := &models.Favorite{UserID: userID, ArticleID: articleID}
	if err := r.db.Create(fav).Error; err != nil {
		// 并发下两个请求同时收藏，唯一索引裁决只有一个成功
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrDuplicateKey
		}
		return err
	}
	return nil
}

func (r *favoriteRepository) Delete(userID, articleID uint) error {
	result := r.db.Where("user_id = ? AND article_id = ?", userID, articleID).
		Delete(&models.Favorite{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *favoriteRepository) Exists(userID, articleID uint) (bool, error) {
	var count int64
	if err := r.db.Model(&models.Favorite{}).
		Where("user_id = ? AND article_id = ?", userID, articleID).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// ListByUser 分页查收藏列表。
//
// 三个设计要点：
//
//  1. JOIN articles 一次查完，而不是「先查收藏 ID，再批量查文章」。
//     两步的问题在于：第二步的 IN 查询无法正确分页——你必须先对收藏表分页
//     拿到 10 个 ID，再查这 10 篇文章，但排序和总数都在收藏表上，
//     代码会变得很绕。JOIN 一次搞定，且分页、排序、计数都在同一条 SQL 语义内。
//
//  2. 按 favorites.created_at 排序，而非 articles.created_at。
//     用户想看「最近收藏的」，不是「最近发布的」。
//
//  3. JOIN 条件里带 articles.deleted_at IS NULL：文章被作者软删除后，
//     不应再出现在任何人的收藏列表里。否则用户点进去会看到 404。
//
// 用 Scan 而非 Find：查询结果包含 articles.* 和 favorites.created_at 两个来源的列，
// 需要映射到一个同时包含两者的临时结构。返回两个平行切片而不是把 favorited_at
// 塞进 models.Article——它是查询产生的派生字段，不属于文章实体。
func (r *favoriteRepository) ListByUser(userID uint, offset, limit int) ([]models.Article, []time.Time, int64, error) {
	var total int64
	if err := r.db.Table("favorites").
		Joins("JOIN articles ON articles.id = favorites.article_id AND articles.deleted_at IS NULL").
		Where("favorites.user_id = ?", userID).
		Count(&total).Error; err != nil {
		return nil, nil, 0, err
	}

	// 临时行结构：嵌入 Article 拿到全部文章字段，再加 favorited_at
	var rows []struct {
		models.Article
		FavoritedAt time.Time
	}
	if err := r.db.Table("favorites").
		Select("articles.*, favorites.created_at AS favorited_at").
		Joins("JOIN articles ON articles.id = favorites.article_id AND articles.deleted_at IS NULL").
		Where("favorites.user_id = ?", userID).
		Order("favorites.created_at DESC").
		Offset(offset).
		Limit(limit).
		Scan(&rows).Error; err != nil {
		return nil, nil, 0, err
	}

	articles := make([]models.Article, 0, len(rows))
	favoritedAt := make([]time.Time, 0, len(rows))
	for _, row := range rows {
		articles = append(articles, row.Article)
		favoritedAt = append(favoritedAt, row.FavoritedAt)
	}

	return articles, favoritedAt, total, nil
}
