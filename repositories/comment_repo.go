package repositories

import (
	"errors"
	"exchangeapp/models"

	"gorm.io/gorm"
)

// CommentRepository 评论数据访问接口。
type CommentRepository interface {
	Create(comment *models.Comment) error
	// FindByID 查单条评论（含已软删除的，用于归属校验）。
	FindByID(id uint) (*models.Comment, error)
	// ListTopLevel 分页查顶级评论，返回列表与总数（总数不含已删除）。
	ListTopLevel(articleID uint, offset, limit int) ([]models.Comment, int64, error)
	// ListReplies 批量查若干顶级评论下的所有回复（含已软删除的占位）。
	ListReplies(parentIDs []uint) ([]models.Comment, error)
	// Delete 软删除评论。
	Delete(id uint) error
	// ListArticleIDsByUser 分页查某人评论过的文章 ID（去重），按最近评论时间倒序。
	ListArticleIDsByUser(userID uint, offset, limit int) ([]uint, int64, error)
}

type commentRepository struct {
	db *gorm.DB
}

func NewCommentRepository(db *gorm.DB) CommentRepository {
	return &commentRepository{db: db}
}

func (r *commentRepository) Create(comment *models.Comment) error {
	return r.db.Create(comment).Error
}

// FindByID 用 Unscoped 连已删除的一起查：
// 归属校验需要知道「这条评论存在过、属于谁」，即使它已被软删除。
// 若用默认作用域，已删除的评论会返回 ErrNotFound，
// 导致用户重复删除时拿到 404 而非幂等成功。
func (r *commentRepository) FindByID(id uint) (*models.Comment, error) {
	var comment models.Comment
	if err := r.db.Unscoped().Preload("Author").Preload("ReplyTo.Author").First(&comment, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &comment, nil
}

// ListTopLevel 分页查顶级评论。
//
// 两个作用域刻意不同：
//   - 列表用 Unscoped：已删除的评论要作为占位返回，维持对话完整。
//   - 计数用默认作用域：已删除的不计入 total，否则「共 N 条」会虚高。
//
// 排序用 created_at DESC：新评论在前，符合社区习惯。
func (r *commentRepository) ListTopLevel(articleID uint, offset, limit int) ([]models.Comment, int64, error) {
	var (
		comments []models.Comment
		total    int64
	)

	if err := r.db.Model(&models.Comment{}).
		Where("article_id = ? AND parent_id IS NULL", articleID).
		Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := r.db.Unscoped().
		Preload("Author").
		Preload("ReplyTo.Author").
		Where("article_id = ? AND parent_id IS NULL", articleID).
		Order("created_at DESC").
		Offset(offset).
		Limit(limit).
		Find(&comments).Error; err != nil {
		return nil, 0, err
	}

	return comments, total, nil
}

// ListReplies 批量查回复，避免 N+1：
// 用 parent_id IN (?,?,...) 一次查完一页所有顶级评论的回复，
// 而不是每条顶级评论查一次。
func (r *commentRepository) ListReplies(parentIDs []uint) ([]models.Comment, error) {
	if len(parentIDs) == 0 {
		return []models.Comment{}, nil
	}

	var replies []models.Comment
	if err := r.db.Unscoped().
		Preload("Author").
		Preload("ReplyTo.Author").
		Where("parent_id IN ?", parentIDs).
		Order("created_at ASC"). // 回复按时间正序，符合对话阅读习惯
		Find(&replies).Error; err != nil {
		return nil, err
	}
	return replies, nil
}

func (r *commentRepository) Delete(id uint) error {
	// 软删除：GORM 自动写 deleted_at，行仍在库中
	result := r.db.Delete(&models.Comment{}, id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// ListArticleIDsByUser 分页查某人评论过的文章 ID。
//
// 用 GROUP BY 去重：同一个人在同一篇文章下可能评论多次，
// 「我评论过的文章」应该按文章计，不重复出现。
// MAX(created_at) 取最近一次评论时间用于排序——最近评论过的排前面。
//
// 排除已软删除的评论：用户删掉的评论不应再算作「我评论过」。
func (r *commentRepository) ListArticleIDsByUser(userID uint, offset, limit int) ([]uint, int64, error) {
	sub := r.db.Model(&models.Comment{}).
		Select("article_id").
		Where("user_id = ? AND deleted_at IS NULL", userID).
		Group("article_id")

	var total int64
	if err := r.db.Model(&models.Comment{}).
		Where("user_id = ? AND deleted_at IS NULL", userID).
		Distinct("article_id").
		Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var ids []uint
	if err := r.db.Model(&models.Comment{}).
		Select("article_id").
		Where("article_id IN (?)", sub).
		Group("article_id").
		Order("MAX(created_at) DESC").
		Offset(offset).Limit(limit).
		Pluck("article_id", &ids).Error; err != nil {
		return nil, 0, err
	}
	return ids, total, nil
}
