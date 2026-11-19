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
	// UpdateProfile 更新用户名与个人简介。
	// 只更新这两个字段（用 Select 限定），避免误改密码。
	// 用户名冲突时返回 ErrDuplicateKey。
	UpdateProfile(id uint, username, bio string) error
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

// UpdateProfile 更新用户名与简介。
//
// 用 Select 显式限定字段，而不是 Save 整个对象：
//   - Save 会写回所有字段，包括 Password——如果调用方传的是不含密码的对象，
//     密码会被覆盖成空字符串，用户就再也登录不上了；
//   - Select 让「允许改什么」在代码里一目了然。
//
// 用户名改了要撞唯一索引，翻译成 ErrDuplicateKey 供 service 判断。
func (r *userRepository) UpdateProfile(id uint, username, bio string) error {
	err := r.db.Model(&models.User{}).
		Where("id = ?", id).
		Select("username", "bio").
		Updates(models.User{Username: username, Bio: bio}).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrDuplicateKey
	}
	return err
}
