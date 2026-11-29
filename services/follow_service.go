package services

import (
	"errors"
	"exchangeapp/dto"
	"exchangeapp/models"
	"exchangeapp/repositories"
)

// 关注业务错误。
var (
	// ErrCannotFollowSelf 不能关注自己。
	// 前端禁用按钮只是体验优化，服务端必须兜底——客户端可绕过一切前端校验。
	ErrCannotFollowSelf = errors.New("cannot follow yourself")
	// ErrUserNotFound 目标用户不存在。
	ErrUserNotFound = errors.New("user not found")
)

// FollowService 关注业务接口。
type FollowService interface {
	Follow(username string, targetID uint) (*dto.FollowResponse, error)
	Unfollow(username string, targetID uint) (*dto.FollowResponse, error)
	// ListFollowing 查某人关注的人。公开数据，无需登录。
	ListFollowing(targetID uint, query dto.FollowListQuery) (*dto.FollowListResponse, error)
	// ListFollowers 查某人的粉丝。公开数据，无需登录。
	ListFollowers(targetID uint, query dto.FollowListQuery) (*dto.FollowListResponse, error)
	// Profile 用户主页信息。viewer 为空表示未登录。
	Profile(targetID uint, viewer string) (*dto.UserProfileResponse, error)
}

type followService struct {
	followRepo repositories.FollowRepository
	userRepo   repositories.UserRepository
	// notifier 可选：为 nil 时不发通知（测试里可以不注入）。
	notifier NotificationCreator
}

func NewFollowService(
	followRepo repositories.FollowRepository,
	userRepo repositories.UserRepository,
	notifier NotificationCreator,
) FollowService {
	return &followService{
		followRepo: followRepo,
		userRepo:   userRepo,
		notifier:   notifier,
	}
}

// Follow 关注某人。
//
// 三道校验：
//  1. 不能关注自己（数据污染：能给自己刷粉丝数）
//  2. 目标用户必须存在
//  3. 重复关注幂等成功（与点赞、收藏一致）
func (s *followService) Follow(username string, targetID uint) (*dto.FollowResponse, error) {
	me, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	// 1. 不能关注自己
	if me.ID == targetID {
		return nil, ErrCannotFollowSelf
	}

	// 2. 目标用户必须存在（否则会留下指向不存在用户的关注记录）
	if _, err := s.userRepo.FindByID(targetID); err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	// 3. 创建关注；已关注时幂等成功
	err = s.followRepo.Create(me.ID, targetID)
	if err != nil {
		if errors.Is(err, repositories.ErrDuplicateKey) {
			// 重复关注：幂等成功，但不再发一次通知（否则反复关注刷爆通知）
		} else {
			return nil, err
		}
	} else {
		// 真正的新关注才通知被关注者。
		// 关注类通知没有文章/评论，articleID 和 commentID 都传 nil。
		if s.notifier != nil {
			s.notifier.Notify(targetID, me.ID, models.NotifyFollow, nil, nil)
		}
	}

	return &dto.FollowResponse{Following: true}, nil
}

// Unfollow 取消关注。幂等：未关注时也返回成功。
func (s *followService) Unfollow(username string, targetID uint) (*dto.FollowResponse, error) {
	me, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	err = s.followRepo.Delete(me.ID, targetID)
	// ErrNotFound 表示本来就没关注，幂等成功
	if err != nil && !errors.Is(err, repositories.ErrNotFound) {
		return nil, err
	}

	return &dto.FollowResponse{Following: false}, nil
}

// ListFollowing 查某人关注的人。
// 先校验目标用户存在——否则查一个不存在的 ID 会返回空列表，
// 客户端无法区分「这个人不存在」和「这个人没关注任何人」。
func (s *followService) ListFollowing(targetID uint, query dto.FollowListQuery) (*dto.FollowListResponse, error) {
	if _, err := s.userRepo.FindByID(targetID); err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	page, pageSize := normalizePaging(query.Page, query.PageSize)
	offset := (page - 1) * pageSize

	rows, total, err := s.followRepo.ListFollowing(targetID, offset, pageSize)
	if err != nil {
		return nil, err
	}

	return toFollowListResponse(rows, total, page, pageSize), nil
}

// ListFollowers 查某人的粉丝。
func (s *followService) ListFollowers(targetID uint, query dto.FollowListQuery) (*dto.FollowListResponse, error) {
	if _, err := s.userRepo.FindByID(targetID); err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	page, pageSize := normalizePaging(query.Page, query.PageSize)
	offset := (page - 1) * pageSize

	rows, total, err := s.followRepo.ListFollowers(targetID, offset, pageSize)
	if err != nil {
		return nil, err
	}

	return toFollowListResponse(rows, total, page, pageSize), nil
}

// Profile 用户主页：基本信息 + 关注/粉丝数 + 我是否已关注。
//
// viewer 为空表示未登录，此时 IsFollowing 恒为 false。
// 未登录也应该能看主页——这是社交产品的公开数据。
func (s *followService) Profile(targetID uint, viewer string) (*dto.UserProfileResponse, error) {
	target, err := s.userRepo.FindByID(targetID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	followingCount, err := s.followRepo.CountFollowing(targetID)
	if err != nil {
		return nil, err
	}
	followerCount, err := s.followRepo.CountFollowers(targetID)
	if err != nil {
		return nil, err
	}

	resp := &dto.UserProfileResponse{
		ID:             target.ID,
		Username:       target.Username,
		FollowingCount: followingCount,
		FollowerCount:  followerCount,
	}

	// 未登录时不算 IsFollowing，省一次查询
	if viewer == "" {
		return resp, nil
	}

	me, err := s.userRepo.FindByUsername(viewer)
	if err != nil {
		// viewer 来自已验证的 token，正常不会失败；失败时降级为「未关注」，
		// 不让主页因为这一个字段而整体报错
		return resp, nil
	}

	isFollowing, err := s.followRepo.Exists(me.ID, targetID)
	if err != nil {
		return nil, err
	}
	resp.IsFollowing = isFollowing

	return resp, nil
}

// normalizePaging 归一化分页参数。抽出来避免在每个方法里重复三行 if。
func normalizePaging(page, pageSize int) (int, int) {
	if page < 1 {
		page = defaultPage
	}
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	return page, pageSize
}

// toFollowListResponse 把仓库行转换成列表响应。
func toFollowListResponse(rows []repositories.UserFollowRow, total int64, page, pageSize int) *dto.FollowListResponse {
	list := make([]dto.FollowItem, 0, len(rows))
	for _, row := range rows {
		list = append(list, dto.FollowItem{
			UserBrief: dto.UserBrief{
				ID:       row.UserID,
				Username: row.Username,
			},
			FollowedAt: row.FollowedAt,
		})
	}
	return &dto.FollowListResponse{
		List:     list,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}
}
