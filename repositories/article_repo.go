package repositories

import (
	"errors"
	"exchangeapp/dto"
	"exchangeapp/models"

	"gorm.io/gorm"
)

// ArticleRepository 文章数据访问接口。
type ArticleRepository interface {
	// CreateWithTags 在同一事务内创建文章并关联标签，保证两者要么都成功、要么都失败。
	CreateWithTags(article *models.Article, tags []models.Tag) error
	FindByID(id uint) (*models.Article, error)
	// FindByIDs 批量查文章并预加载标签与作者。
	// 用于收藏列表等「先按关联表拿到一批 ID，再取文章完整信息」的场景。
	FindByIDs(ids []uint) ([]models.Article, error)
	List(query dto.ArticleListQuery) ([]models.Article, int64, error)
	// ListByAuthor 分页查某作者的文章，按发布时间倒序。
	ListByAuthor(authorID uint, offset, limit int) ([]models.Article, int64, error)
	// ListByIDsOrdered 按给定顺序返回文章，预加载标签与作者。
	// 用于「我点赞的 / 我评论的」这类先有 ID 顺序、再取详情的场景。
	ListByIDsOrdered(ids []uint) ([]models.Article, error)
	// UpdateWithTags 在同一事务内更新文章字段并替换标签关联。
	UpdateWithTags(article *models.Article, tags []models.Tag) error
	// Delete 软删除文章，并在同一事务内清理它的关联数据。
	//
	// 为什么必须清理：文章删了但点赞/评论/收藏还留着，会成为孤儿数据——
	// 点赞数统计会虚高、评论列表通过已知 URL 仍可访问、收藏表持续膨胀。
	Delete(id uint) error
}

type articleRepository struct {
	db *gorm.DB
}

func NewArticleRepository(db *gorm.DB) ArticleRepository {
	return &articleRepository{db: db}
}

func (r *articleRepository) CreateWithTags(article *models.Article, tags []models.Tag) error {
	// 事务内所有操作必须使用 tx，用 r.db 会另开连接、脱离事务，回滚不到。
	return r.db.Transaction(func(tx *gorm.DB) error {
		// Omit 掉关联：GORM 的 Create/Save 默认会级联保存关联对象。
		// Tags 由下面的 Association 统一写中间表；Author 是只读关联，绝不能被回写。
		if err := tx.Omit("Tags", "Author").Create(article).Error; err != nil {
			return err
		}
		if len(tags) == 0 {
			return nil
		}
		return tx.Model(article).Association("Tags").Replace(tags)
	})
}

// FindByID 查询文章详情，同时预加载标签与作者。
func (r *articleRepository) FindByID(id uint) (*models.Article, error) {
	var article models.Article
	if err := r.db.Preload("Tags").Preload("Author").First(&article, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &article, nil
}

// FindByIDs 批量查文章并预加载标签与作者。
// Preload 会为整批 ID 发 2 条额外 SQL（WHERE article_id IN ?），不是 N+1。
func (r *articleRepository) FindByIDs(ids []uint) ([]models.Article, error) {
	if len(ids) == 0 {
		return []models.Article{}, nil
	}
	var articles []models.Article
	if err := r.db.Preload("Tags").Preload("Author").
		Where("id IN ?", ids).
		Find(&articles).Error; err != nil {
		return nil, err
	}
	return articles, nil
}

// ListByIDsOrdered 按传入的 ids 顺序返回文章。
//
// WHERE id IN (?) 不保证返回顺序（SQL 没有 ORDER BY 就没有顺序保证），
// 所以查完要按 ids 的顺序重排。调用方依赖这个顺序表达「最近点赞在前」之类的语义。
func (r *articleRepository) ListByIDsOrdered(ids []uint) ([]models.Article, error) {
	if len(ids) == 0 {
		return []models.Article{}, nil
	}

	var found []models.Article
	if err := r.db.Preload("Tags").Preload("Author").
		Where("id IN ?", ids).
		Find(&found).Error; err != nil {
		return nil, err
	}

	byID := make(map[uint]models.Article, len(found))
	for _, a := range found {
		byID[a.ID] = a
	}

	ordered := make([]models.Article, 0, len(ids))
	for _, id := range ids {
		if a, ok := byID[id]; ok {
			ordered = append(ordered, a)
		}
	}
	return ordered, nil
}

// ListByAuthor 分页查某作者的文章。
// 走 articles.user_id 索引；按创建时间倒序。
func (r *articleRepository) ListByAuthor(authorID uint, offset, limit int) ([]models.Article, int64, error) {
	var (
		articles []models.Article
		total    int64
	)

	base := r.db.Model(&models.Article{}).Where("user_id = ?", authorID)
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := base.Preload("Tags").Preload("Author").
		Order("created_at DESC").
		Offset(offset).Limit(limit).
		Find(&articles).Error; err != nil {
		return nil, 0, err
	}
	return articles, total, nil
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

	// 再分页查询；Preload 是批量查询（WHERE id IN ?），整页只多两次 SQL，不会 N+1
	offset := (query.Page - 1) * query.PageSize
	if err := db.Preload("Tags").Preload("Author").
		Order("articles.created_at DESC").
		Offset(offset).
		Limit(query.PageSize).
		Find(&articles).Error; err != nil {
		return nil, 0, err
	}

	return articles, total, nil
}

func (r *articleRepository) UpdateWithTags(article *models.Article, tags []models.Tag) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// 同样必须 Omit 关联：Save 会全字段更新并级联保存 Author，可能误改 users 表。
		// 改用 Select 只更新可编辑字段，避免零值被 GORM 忽略的问题。
		if err := tx.Model(article).Select("title", "content", "preview").Updates(article).Error; err != nil {
			return err
		}
		// Replace 语义：用这批标签替换原有全部关联，传空切片即清空。
		return tx.Model(article).Association("Tags").Replace(tags)
	})
}

// Delete 软删除文章，并清理关联数据。
//
// 清理策略：
//   - 点赞 / 收藏 / 评论 / 标签关联 → 硬删除
//     这些都是「文章附属物」，文章没了它们没有独立价值。
//     评论硬删而不是软删：文章本身都不可见了，评论占位毫无意义。
//   - 通知 → 保留记录但把 article_id 置 NULL
//     通知是「用户的历史消息」，不该因为文章被删就消失；
//     但要让前端知道原文已不可访问（article_id 为 null 时不渲染跳转链接）。
//
// 全部放在一个事务里：任何一步失败都整体回滚，
// 避免出现「文章删了但点赞还在」的中间状态。
func (r *articleRepository) Delete(id uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// 1. 先确认文章存在且未被删除，避免对已删除文章重复清理
		var count int64
		if err := tx.Model(&models.Article{}).Where("id = ?", id).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return ErrNotFound
		}

		// 2. 通知：保留记录，但先断开文章与评论的引用。
		//    必须放在最前面：notifications 有外键指向 articles 和 comments，
		//    不先置空的话，下面删评论/文章会因外键 RESTRICT 而失败。
		//    用 UpdateColumn 而非 Update，避免触发模型的钩子。
		if err := tx.Model(&models.Notification{}).
			Where("article_id = ?", id).
			UpdateColumn("article_id", nil).Error; err != nil {
			return err
		}
		// 通知里的评论也要断开：评论即将被硬删除。
		// 用子查询会触发 MySQL Error 1093（不能 UPDATE 和 FROM 同一张表
		// 的不同目标），这里查的是 comments、改的是 notifications，
		// 是两张表，所以子查询是安全的。
		if err := tx.Model(&models.Notification{}).
			Where("comment_id IN (SELECT id FROM comments WHERE article_id = ?)", id).
			UpdateColumn("comment_id", nil).Error; err != nil {
			return err
		}

		// 3. 清理点赞记录（硬删除）+ 重置冗余计数。
		//    点赞记录删了，articles.likes 也必须归零——否则文章若被恢复，
		//    计数会与 likes 表漂移（审查发现的历史遗留问题）。
		if err := tx.Where("article_id = ?", id).Delete(&models.Like{}).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.Article{}).
			Where("id = ?", id).
			UpdateColumn("likes", 0).Error; err != nil {
			return err
		}

		// 4. 清理收藏记录（硬删除）
		if err := tx.Where("article_id = ?", id).Delete(&models.Favorite{}).Error; err != nil {
			return err
		}

		// 5. 清理评论（硬删除）。
		//    注意用 Unscoped：否则软删除的评论仍留在库里，成为孤儿。
		//
		//    外键坑：评论有自关联 fk_comments_reply_to（reply_to_id 指向
		//    另一条评论），删除时若被引用的评论先删会外键冲突。
		//    所以先查出这批评论 ID，断开它们之间的 reply_to_id 引用，再删除。
		//
		//    用 Go 切片而非子查询传参：MySQL 不允许在 UPDATE 的 WHERE
		//    里用子查询引用同一张表（Error 1093）。
		var commentIDs []uint
		if err := tx.Model(&models.Comment{}).
			Unscoped().
			Where("article_id = ?", id).
			Pluck("id", &commentIDs).Error; err != nil {
			return err
		}

		if len(commentIDs) > 0 {
			// 先断开这些评论之间的 reply_to_id 引用
			if err := tx.Model(&models.Comment{}).
				Where("reply_to_id IN ?", commentIDs).
				UpdateColumn("reply_to_id", nil).Error; err != nil {
				return err
			}
		}

		if err := tx.Unscoped().Where("article_id = ?", id).Delete(&models.Comment{}).Error; err != nil {
			return err
		}

		// 6. 清理标签关联（中间表）
		if err := tx.Exec("DELETE FROM article_tags WHERE article_id = ?", id).Error; err != nil {
			return err
		}

		// 7. 最后软删除文章本身
		return tx.Delete(&models.Article{}, id).Error
	})
}
