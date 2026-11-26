package services

import (
	"errors"
	"exchangeapp/dto"
	"exchangeapp/repositories"
)

// 个人资料相关错误。ErrUserExists / ErrForbidden 复用已有定义。
var (
	// ErrUsernameTaken 改名时目标用户名已被占用。
	ErrUsernameTaken = errors.New("username already taken")
)

// ProfileService 个人资料与「我的内容」查询。
type ProfileService interface {
	// Me 当前登录用户的完整资料（含各项统计）。
	Me(username string) (*dto.MyProfileResponse, error)
	// UpdateMe 修改用户名与简介。
	UpdateMe(username string, req dto.UpdateProfileRequest) (*dto.MyProfileResponse, error)
	// MyArticles 我发布的文章。
	MyArticles(username string, query dto.ArticleListQuery) (*dto.ArticleListResponse, error)
	// MyLikedArticles 我点赞过的文章，按点赞时间倒序。
	MyLikedArticles(username string, page, pageSize int) (*dto.ArticleListResponse, error)
	// MyCommentedArticles 我评论过的文章，按最近评论时间倒序。
	MyCommentedArticles(username string, page, pageSize int) (*dto.ArticleListResponse, error)
	// MyFollowing 我关注的人。与 /users/:id/following 的区别是不需要传 ID，
	// 服务端从 token 取当前用户，避免前端拼出 /users/me/following 这种
	// 会被 :id 路由误匹配的路径。
	MyFollowing(username string, query dto.FollowListQuery) (*dto.FollowListResponse, error)
	// MyFollowers 我的粉丝。
	MyFollowers(username string, query dto.FollowListQuery) (*dto.FollowListResponse, error)
}

type profileService struct {
	userRepo     repositories.UserRepository
	articleRepo  repositories.ArticleRepository
	likeRepo     repositories.LikeRepository
	commentRepo  repositories.CommentRepository
	favoriteRepo repositories.FavoriteRepository
	followRepo   repositories.FollowRepository
}

func NewProfileService(
	userRepo repositories.UserRepository,
	articleRepo repositories.ArticleRepository,
	likeRepo repositories.LikeRepository,
	commentRepo repositories.CommentRepository,
	favoriteRepo repositories.FavoriteRepository,
	followRepo repositories.FollowRepository,
) ProfileService {
	return &profileService{
		userRepo:     userRepo,
		articleRepo:  articleRepo,
		likeRepo:     likeRepo,
		commentRepo:  commentRepo,
		favoriteRepo: favoriteRepo,
		followRepo:   followRepo,
	}
}

// Me 返回当前用户的完整资料。
//
// 五个统计值分五次查询。虽然可以合并成一条大 SQL，
// 但那样 SQL 会非常难读，而且这里是低频操作（只在个人中心页调一次）。
// 可读性优先。
func (s *profileService) Me(username string) (*dto.MyProfileResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	_, articleCount, err := s.articleRepo.ListByAuthor(user.ID, 0, 1)
	if err != nil {
		return nil, err
	}

	followingCount, err := s.followRepo.CountFollowing(user.ID)
	if err != nil {
		return nil, err
	}
	followerCount, err := s.followRepo.CountFollowers(user.ID)
	if err != nil {
		return nil, err
	}

	_, likeCount, err := s.likeRepo.ListArticleIDsByUser(user.ID, 0, 1)
	if err != nil {
		return nil, err
	}

	_, _, favoriteCount, err := s.favoriteRepo.ListByUser(user.ID, 0, 1)
	if err != nil {
		return nil, err
	}

	return &dto.MyProfileResponse{
		ID:             user.ID,
		Username:       user.Username,
		Bio:            user.Bio,
		ArticleCount:   articleCount,
		FollowingCount: followingCount,
		FollowerCount:  followerCount,
		LikeCount:      likeCount,
		FavoriteCount:  favoriteCount,
		CreatedAt:      user.CreatedAt,
	}, nil
}

// UpdateMe 修改用户名与简介。
//
// 三道校验：
//  1. 新用户名与别人重名 → ErrUsernameTaken
//  2. 改名后历史内容自动显示新名字（因为作者名是查询时 JOIN 出来的，
//     不是冗余存储在文章/评论表里）——这正是「历史内容跟着变」的实现基础
//  3. 只更新 username 与 bio 两个字段，绝不动 password
func (s *profileService) UpdateMe(username string, req dto.UpdateProfileRequest) (*dto.MyProfileResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	// 只有真的要改名时才查重，避免用户只改简介也白查一次
	if req.Username != user.Username {
		if existing, err := s.userRepo.FindByUsername(req.Username); err == nil && existing.ID != user.ID {
			return nil, ErrUsernameTaken
		}
	}

	err = s.userRepo.UpdateProfile(user.ID, req.Username, req.Bio)
	if err != nil {
		// 并发下两个请求同时改名到同一个用户名，唯一索引会拦下后到的那个
		if errors.Is(err, repositories.ErrDuplicateKey) {
			return nil, ErrUsernameTaken
		}
		return nil, err
	}

	// 用新用户名重新查一次，保证返回的资料是最新的
	return s.Me(req.Username)
}

// MyArticles 我发布的文章。
func (s *profileService) MyArticles(username string, query dto.ArticleListQuery) (*dto.ArticleListResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	page, pageSize := normalizePaging(query.Page, query.PageSize)
	offset := (page - 1) * pageSize

	articles, total, err := s.articleRepo.ListByAuthor(user.ID, offset, pageSize)
	if err != nil {
		return nil, err
	}

	list := make([]dto.ArticleSummary, 0, len(articles))
	for i := range articles {
		list = append(list, toArticleSummary(&articles[i]))
	}

	return &dto.ArticleListResponse{
		List:     list,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// MyLikedArticles 我点赞过的文章。
//
// 两步：先按点赞时间取一页文章 ID，再批量取详情。
// 为什么不直接 JOIN：分页要在 likes 表上做，
// JOIN 后行数可能变化（虽然点赞是唯一的，但语义上不够清晰）。
func (s *profileService) MyLikedArticles(username string, page, pageSize int) (*dto.ArticleListResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	page, pageSize = normalizePaging(page, pageSize)
	offset := (page - 1) * pageSize

	ids, total, err := s.likeRepo.ListArticleIDsByUser(user.ID, offset, pageSize)
	if err != nil {
		return nil, err
	}

	articles, err := s.articleRepo.ListByIDsOrdered(ids)
	if err != nil {
		return nil, err
	}

	list := make([]dto.ArticleSummary, 0, len(articles))
	for i := range articles {
		list = append(list, toArticleSummary(&articles[i]))
	}

	return &dto.ArticleListResponse{
		List:     list,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// MyCommentedArticles 我评论过的文章。
func (s *profileService) MyCommentedArticles(username string, page, pageSize int) (*dto.ArticleListResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	page, pageSize = normalizePaging(page, pageSize)
	offset := (page - 1) * pageSize

	ids, total, err := s.commentRepo.ListArticleIDsByUser(user.ID, offset, pageSize)
	if err != nil {
		return nil, err
	}

	articles, err := s.articleRepo.ListByIDsOrdered(ids)
	if err != nil {
		return nil, err
	}

	list := make([]dto.ArticleSummary, 0, len(articles))
	for i := range articles {
		list = append(list, toArticleSummary(&articles[i]))
	}

	return &dto.ArticleListResponse{
		List:     list,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// MyFollowing 我关注的人。
//
// 为什么单独做这个接口，而不是让前端调 /users/me/following：
// Gin 的路由 /users/:id/following 会把 "me" 当成 :id 去解析成数字，
// 解析失败返回 400。加一个不带 :id 的路径更直接，也和
// /users/me/articles 的风格一致。
func (s *profileService) MyFollowing(username string, query dto.FollowListQuery) (*dto.FollowListResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	page, pageSize := normalizePaging(query.Page, query.PageSize)
	offset := (page - 1) * pageSize

	rows, total, err := s.followRepo.ListFollowing(user.ID, offset, pageSize)
	if err != nil {
		return nil, err
	}
	return toFollowListResponse(rows, total, page, pageSize), nil
}

// MyFollowers 我的粉丝。
func (s *profileService) MyFollowers(username string, query dto.FollowListQuery) (*dto.FollowListResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	page, pageSize := normalizePaging(query.Page, query.PageSize)
	offset := (page - 1) * pageSize

	rows, total, err := s.followRepo.ListFollowers(user.ID, offset, pageSize)
	if err != nil {
		return nil, err
	}
	return toFollowListResponse(rows, total, page, pageSize), nil
}
