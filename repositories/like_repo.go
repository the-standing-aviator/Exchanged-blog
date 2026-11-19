package repositories

import (
	"errors"
	"exchangeapp/models"

	"gorm.io/gorm"
)

// LikeRepository 点赞数据访问接口。
//
// 数据分层（三个来源各司其职，不要混用）：
//   - likes 表          → 权威数据：「谁赞了哪篇」，丢了不可重建
//   - articles.likes 列 → 冗余计数：同事务更新，读取无需 COUNT
//   - Redis             → 读缓存：Cache-Aside，丢了从 articles.likes 重建
//
// 为什么是 CreateAndIncrement 而不是分开的 Create + Increment：
// 「插入点赞记录」和「计数 +1」必须原子完成，否则会出现
// 「记录有了但计数没加」的不一致。合成一个方法，事务边界在仓库内部，
// 调用方无法绕过。
type LikeRepository interface {
	// CreateAndIncrement 插入点赞记录并把 articles.likes 加一。
	// 已点过赞返回 ErrDuplicateKey；文章不存在返回 ErrNotFound。
	CreateAndIncrement(like *models.Like) error
	// DeleteAndDecrement 删除点赞记录并把 articles.likes 减一。
	// 记录不存在返回 ErrNotFound。
	DeleteAndDecrement(userID, articleID uint) error
	// Exists 判断用户是否已点赞某文章。
	Exists(userID, articleID uint) (bool, error)
	// GetCount 读取 articles.likes 冗余计数，用作缓存未命中时的重建源。
	GetCount(articleID uint) (int64, error)
	// CountByArticle 统计 likes 表的真实行数，用于校验冗余计数是否漂移。
	CountByArticle(articleID uint) (int64, error)
	// ListArticleIDsByUser 分页查某人点赞过的文章 ID，按点赞时间倒序。
	// 只返回 ID，文章详情由调用方批量取——这样分页和取详情互不干扰。
	ListArticleIDsByUser(userID uint, offset, limit int) ([]uint, int64, error)
}

type likeRepository struct {
	db *gorm.DB
}

func NewLikeRepository(db *gorm.DB) LikeRepository {
	return &likeRepository{db: db}
}

func (r *likeRepository) CreateAndIncrement(like *models.Like) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// 先插入记录：由联合唯一索引 (user_id, article_id) 原子裁决是否重复。
		// 并发下两个请求同时到达，MySQL 保证只有一个成功，另一个拿到 ErrDuplicatedKey。
		if err := tx.Create(like).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrDuplicateKey
			}
			return err
		}

		// UpdateColumn 而非 Update：
		//   1. UpdateColumn 不更新 updated_at。点赞不应改变文章的「最后更新时间」，
		//      否则按更新时间排序的文章列表会因点赞而错乱。
		//   2. likes + 1 交给数据库执行，天然并发安全。不要「先查出来再 +1 写回」，
		//      那会丢更新（两个请求都读到 100，都写 101，实际应为 102）。
		result := tx.Model(&models.Article{}).
			Where("id = ?", like.ArticleID).
			UpdateColumn("likes", gorm.Expr("likes + 1"))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			// 文章不存在。Like 未定义外键约束，所以必须在这里显式检查，
			// 否则会为不存在的文章留下一条孤儿点赞记录。
			return ErrNotFound
		}
		return nil
	})
}

func (r *likeRepository) DeleteAndDecrement(userID, articleID uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Where("user_id = ? AND article_id = ?", userID, articleID).
			Delete(&models.Like{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}

		// GREATEST(likes - 1, 0) 兜底：理论上不会减到负数，
		// 但若历史数据有偏差，也不能让计数变负。
		return tx.Model(&models.Article{}).
			Where("id = ?", articleID).
			UpdateColumn("likes", gorm.Expr("GREATEST(likes - 1, 0)")).Error
	})
}

func (r *likeRepository) Exists(userID, articleID uint) (bool, error) {
	var count int64
	if err := r.db.Model(&models.Like{}).
		Where("user_id = ? AND article_id = ?", userID, articleID).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *likeRepository) GetCount(articleID uint) (int64, error) {
	var article models.Article
	if err := r.db.Select("id", "likes").First(&article, articleID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	return int64(article.Likes), nil
}

func (r *likeRepository) CountByArticle(articleID uint) (int64, error) {
	var count int64
	if err := r.db.Model(&models.Like{}).
		Where("article_id = ?", articleID).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// ListArticleIDsByUser 分页查某人点赞过的文章 ID。
//
// 只查 ID 而不是 JOIN 文章表：分页在 likes 表上做（LIMIT/OFFSET 作用于点赞记录），
// 再把这一页的 ID 交给调用方批量取详情。
// 这样分页语义清晰——「我点赞的第 1~10 条」，不会因为 JOIN 产生行数变化。
func (r *likeRepository) ListArticleIDsByUser(userID uint, offset, limit int) ([]uint, int64, error) {
	var total int64
	if err := r.db.Model(&models.Like{}).
		Where("user_id = ?", userID).
		Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var ids []uint
	if err := r.db.Model(&models.Like{}).
		Where("user_id = ?", userID).
		Order("created_at DESC").
		Offset(offset).Limit(limit).
		Pluck("article_id", &ids).Error; err != nil {
		return nil, 0, err
	}
	return ids, total, nil
}
