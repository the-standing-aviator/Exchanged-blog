package repositories

import (
	"errors"
	"exchangeapp/models"

	"gorm.io/gorm"
)

// UserRepository 用户数据访问接口。service 层依赖此接口而非具体实现，便于 mock 测试。
type UserRepository interface {
	Create(user *models.User) error
	FindByUsername(username string) (*models.User, error)
	// FindByID 按主键查用户。关注、查看他人主页等场景需要。
	FindByID(id uint) (*models.User, error)
}

// userRepository 是接口的实现，持有数据库连接。
type userRepository struct {
	db *gorm.DB
}

// NewUserRepository 构造函数：通过依赖注入传入数据库连接。
func NewUserRepository(db *gorm.DB) UserRepository {
	return &userRepository{db: db}
}

func (r *userRepository) Create(user *models.User) error {
	err := r.db.Create(user).Error
	// 把 GORM 的唯一键冲突翻译为仓库层领域错误，避免上层感知具体数据库
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrDuplicateKey
	}
	return err
}

func (r *userRepository) FindByUsername(username string) (*models.User, error) {
	var user models.User
	if err := r.db.Where("username = ?", username).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &user, nil
}

func (r *userRepository) FindByID(id uint) (*models.User, error) {
	var user models.User
	if err := r.db.First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &user, nil
}
