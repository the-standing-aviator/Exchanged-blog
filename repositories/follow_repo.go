package repositories

import (
	"errors"
	"exchangeapp/models"
	"time"

	"gorm.io/gorm"
)

// FollowRepository 关注关系数据访问接口。
type FollowRepository interface {
	// Create 创建关注。已关注返回 ErrDuplicateKey。
	Create(followerID, followingID uint) error
	// Delete 取消关注。未关注返回 ErrNotFound。
	Delete(followerID, followingID uint) error
	// Exists 判断 follower 是否关注了 following。
	Exists(followerID, followingID uint) (bool, error)
	// ListFollowing 分页查「某人关注的人」，按关注时间倒序。
	ListFollowing(userID uint, offset, limit int) ([]UserFollowRow, int64, error)
	// ListFollowers 分页查「某人的粉丝」，按关注时间倒序。
	ListFollowers(userID uint, offset, limit int) ([]UserFollowRow, int64, error)
	// CountFollowing 统计「他关注了多少人」。
	CountFollowing(userID uint) (int64, error)
	// CountFollowers 统计「多少人关注他」。
	CountFollowers(userID uint) (int64, error)
}

// UserFollowRow 关注/粉丝列表的一行：用户简要信息 + 关注时间。
type UserFollowRow struct {
	UserID     uint
	Username   string
	FollowedAt time.Time
}

type followRepository struct {
	db *gorm.DB
}

func NewFollowRepository(db *gorm.DB) FollowRepository {
	return &followRepository{db: db}
}

func (r *followRepository) Create(followerID, followingID uint) error {
	follow := &models.Follow{FollowerID: followerID, FollowingID: followingID}
	if err := r.db.Create(follow).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrDuplicateKey
		}
		return err
	}
	return nil
}

func (r *followRepository) Delete(followerID, followingID uint) error {
	result := r.db.Where("follower_id = ? AND following_id = ?", followerID, followingID).
		Delete(&models.Follow{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *followRepository) Exists(followerID, followingID uint) (bool, error) {
	var count int64
	if err := r.db.Model(&models.Follow{}).
		Where("follower_id = ? AND following_id = ?", followerID, followingID).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// ListFollowing 查「某人关注的人」。
//
// JOIN users 拿被关注者的用户名：
//
//	SELECT users.id, users.username, follows.created_at
//	FROM follows
//	JOIN users ON users.id = follows.following_id AND users.deleted_at IS NULL
//	WHERE follows.follower_id = ?
//	ORDER BY follows.created_at DESC
//
// 排除已软删除的用户：关注的人注销后不应出现在列表里。
func (r *followRepository) ListFollowing(userID uint, offset, limit int) ([]UserFollowRow, int64, error) {
	return r.listByDirection("following_id", "follower_id", userID, offset, limit)
}

// ListFollowers 查「某人的粉丝」。
// 与 ListFollowing 的唯一区别是 JOIN 的列和过滤的列互换。
func (r *followRepository) ListFollowers(userID uint, offset, limit int) ([]UserFollowRow, int64, error) {
	return r.listByDirection("follower_id", "following_id", userID, offset, limit)
}

// listByDirection 是关注/粉丝列表的公共实现。
//
// 两个方向的结构完全对称，只是「JOIN 哪一列」和「过滤哪一列」互换。
// 抽成一个函数避免两份几乎相同的 SQL —— 这类对称逻辑最容易出现
// 「改了一处忘了另一处」的 bug。
func (r *followRepository) listByDirection(joinCol, filterCol string, userID uint, offset, limit int) ([]UserFollowRow, int64, error) {
	var total int64
	if err := r.db.Table("follows").
		Joins("JOIN users ON users.id = follows."+joinCol+" AND users.deleted_at IS NULL").
		Where("follows."+filterCol+" = ?", userID).
		Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []UserFollowRow
	if err := r.db.Table("follows").
		Select("users.id AS user_id, users.username AS username, follows.created_at AS followed_at").
		Joins("JOIN users ON users.id = follows."+joinCol+" AND users.deleted_at IS NULL").
		Where("follows."+filterCol+" = ?", userID).
		Order("follows.created_at DESC").
		Offset(offset).
		Limit(limit).
		Scan(&rows).Error; err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

func (r *followRepository) CountFollowing(userID uint) (int64, error) {
	var count int64
	if err := r.db.Model(&models.Follow{}).
		Where("follower_id = ?", userID).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *followRepository) CountFollowers(userID uint) (int64, error) {
	var count int64
	if err := r.db.Model(&models.Follow{}).
		Where("following_id = ?", userID).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}
