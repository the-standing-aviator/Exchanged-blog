package repositories

import (
	"errors"
	"exchangeapp/models"

	"gorm.io/gorm"
)

// TagRepository 标签数据访问接口。
type TagRepository interface {
	// FindOrCreateByNames 按名称查找标签，不存在的自动创建，返回全部标签。
	FindOrCreateByNames(names []string) ([]models.Tag, error)
}

type tagRepository struct {
	db *gorm.DB
}

func NewTagRepository(db *gorm.DB) TagRepository {
	return &tagRepository{db: db}
}

func (r *tagRepository) FindOrCreateByNames(names []string) ([]models.Tag, error) {
	if len(names) == 0 {
		return []models.Tag{}, nil
	}

	// 去重，避免同一请求里重复的标签名
	unique := make(map[string]struct{}, len(names))
	for _, name := range names {
		if name != "" {
			unique[name] = struct{}{}
		}
	}

	names = names[:0]
	for name := range unique {
		names = append(names, name)
	}

	// 一次查出已存在的标签，避免逐个查询（N+1）
	var existing []models.Tag
	if err := r.db.Where("name IN ?", names).Find(&existing).Error; err != nil {
		return nil, err
	}

	found := make(map[string]models.Tag, len(existing))
	for _, tag := range existing {
		found[tag.Name] = tag
	}

	// 创建缺失的标签；并发下可能撞唯一索引，此时回查即可
	result := make([]models.Tag, 0, len(names))
	for _, name := range names {
		if tag, ok := found[name]; ok {
			result = append(result, tag)
			continue
		}

		tag := models.Tag{Name: name}
		if err := r.db.Create(&tag).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				// 其他请求抢先创建了同名标签，回查拿到它
				if err := r.db.Where("name = ?", name).First(&tag).Error; err != nil {
					return nil, err
				}
				result = append(result, tag)
				continue
			}
			return nil, err
		}
		result = append(result, tag)
	}

	return result, nil
}
