package repositories

import (
	"exchangeapp/dto"
	"exchangeapp/models"

	"gorm.io/gorm"
)

// ArticleRepository 文章数据访问接口。
type ArticleRepository interface {
	Create(article *models.Article) error
	FindByID(id uint) (*models.Article, error)
	List(query dto.ArticleListQuery) ([]models.Article, int64, error)
	Update(article *models.Article) error
	Delete(id uint) error
}

type articleRepository struct {
	db *gorm.DB
}

func NewArticleRepository(db *gorm.DB) ArticleRepository {
	return &articleRepository{db: db}
}

func (r *articleRepository) Create(article *models.Article) error {
	return r.db.Create(article).Error
}

// FindByID 查询文章详情，同时预加载标签与作者。
func (r *articleRepository) FindByID(id uint) (*models.Article, error) {
	var article models.Article
	if err := r.db.Preload("Tags").Preload("Author").First(&article, id).Error; err != nil {
		return nil, err
	}
	return &article, nil
}

// List 分页查询文章，支持关键词搜索与标签筛选，返回列表与总数。
func (r *articleRepository) List(query dto.ArticleListQuery) ([]models.Article, int64, error) {
	var (
		articles []models.Article
		total    int64
	)

	db := r.db.Model(&models.Article{})

	// 关键词：标题或内容模糊匹配
	if query.Keyword != "" {
		kw := "%" + query.Keyword + "%"
		db = db.Where("title LIKE ? OR content LIKE ?", kw, kw)
	}

	// 标签筛选：先关联到中间表与标签表
	if query.Tag != "" {
		db = db.Joins("JOIN article_tags ON article_tags.article_id = articles.id").
			Joins("JOIN tags ON tags.id = article_tags.tag_id").
			Where("tags.name = ?", query.Tag)
	}

	// 先统计总数（在分页之前）
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 再分页查询
	offset := (query.Page - 1) * query.PageSize
	if err := db.Preload("Tags").
		Order("articles.created_at DESC").
		Offset(offset).
		Limit(query.PageSize).
		Find(&articles).Error; err != nil {
		return nil, 0, err
	}

	return articles, total, nil
}

func (r *articleRepository) Update(article *models.Article) error {
	return r.db.Save(article).Error
}

func (r *articleRepository) Delete(id uint) error {
	return r.db.Delete(&models.Article{}, id).Error
}
