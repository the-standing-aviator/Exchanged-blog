package services

import (
	"errors"
	"exchangeapp/dto"
	"exchangeapp/models"
	"exchangeapp/repositories"
)

// 收藏业务错误。ErrArticleNotFound / ErrForbidden 复用已有定义。
var (
	// ErrAlreadyFavorited 重复收藏。当前实现选择幂等返回成功。
	ErrAlreadyFavorited = errors.New("already favorited")
)

// FavoriteService 收藏业务接口。
type FavoriteService interface {
	Favorite(username string, articleID uint) (*dto.FavoriteResponse, error)
	Unfavorite(username string, articleID uint) (*dto.FavoriteResponse, error)
	Status(username string, articleID uint) (*dto.FavoriteResponse, error)
	List(username string, query dto.FavoriteListQuery) (*dto.FavoriteListResponse, error)
}

type favoriteService struct {
	favoriteRepo repositories.FavoriteRepository
	articleRepo  repositories.ArticleRepository
	userRepo     repositories.UserRepository
}

func NewFavoriteService(
	favoriteRepo repositories.FavoriteRepository,
	articleRepo repositories.ArticleRepository,
	userRepo repositories.UserRepository,
) FavoriteService {
	return &favoriteService{
		favoriteRepo: favoriteRepo,
		articleRepo:  articleRepo,
		userRepo:     userRepo,
	}
}

// Favorite 收藏。幂等：重复收藏返回成功。
// 理由与点赞一致——用户重复点击是高频场景，结果（已收藏）本就是用户想要的。
func (s *favoriteService) Favorite(username string, articleID uint) (*dto.FavoriteResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	err = s.favoriteRepo.Create(user.ID, articleID)
	switch {
	case err == nil:
		// 成功
	case errors.Is(err, repositories.ErrDuplicateKey):
		// 已收藏，幂等成功
	case errors.Is(err, repositories.ErrNotFound):
		return nil, ErrArticleNotFound
	default:
		return nil, err
	}

	return &dto.FavoriteResponse{Favorited: true}, nil
}

// Unfavorite 取消收藏。幂等：未收藏时也返回成功。
func (s *favoriteService) Unfavorite(username string, articleID uint) (*dto.FavoriteResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	err = s.favoriteRepo.Delete(user.ID, articleID)
	// ErrNotFound 表示本来就没收藏，幂等成功，不报错
	if err != nil && !errors.Is(err, repositories.ErrNotFound) {
		return nil, err
	}

	return &dto.FavoriteResponse{Favorited: false}, nil
}

// Status 查询当前用户是否已收藏某文章。
func (s *favoriteService) Status(username string, articleID uint) (*dto.FavoriteResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	favorited, err := s.favoriteRepo.Exists(user.ID, articleID)
	if err != nil {
		return nil, err
	}
	return &dto.FavoriteResponse{Favorited: favorited}, nil
}

// List 我的收藏列表。
//
// 两次查询：
//  1. 按收藏时间查出一页文章（JOIN，已排除软删除的文章）
//  2. 用 id IN ? 批量补标签与作者（Scan 不会触发 Preload）
//
// 为什么要第 2 步：收藏列表的 SQL 用了 Table + Scan 拿 favorited_at，
// GORM 的 Preload 只对 Find/First 生效，对 Scan 无效。所以需要
// 再查一次补全关联。这是「为了排序而 JOIN」付出的代价。
func (s *favoriteService) List(username string, query dto.FavoriteListQuery) (*dto.FavoriteListResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	// 归一化分页参数
	if query.Page < 1 {
		query.Page = defaultPage
	}
	if query.PageSize < 1 {
		query.PageSize = defaultPageSize
	}
	if query.PageSize > maxPageSize {
		query.PageSize = maxPageSize
	}

	offset := (query.Page - 1) * query.PageSize
	articles, favoritedAt, total, err := s.favoriteRepo.ListByUser(user.ID, offset, query.PageSize)
	if err != nil {
		return nil, err
	}

	// 收集 ID，批量补标签与作者
	ids := make([]uint, 0, len(articles))
	for i := range articles {
		ids = append(ids, articles[i].ID)
	}

	fullArticles, err := s.articleRepo.FindByIDs(ids)
	if err != nil {
		return nil, err
	}

	// 建 ID → 完整文章的映射。FindByIDs 不保证顺序，必须靠 map 还原。
	byID := make(map[uint]models.Article, len(fullArticles))
	for i := range fullArticles {
		byID[fullArticles[i].ID] = fullArticles[i]
	}

	list := make([]dto.FavoriteItem, 0, len(articles))
	for i := range articles {
		full, ok := byID[articles[i].ID]
		if !ok {
			// 文章在两次查询之间被删除（极小概率），跳过而不是返回残缺数据
			continue
		}
		list = append(list, dto.FavoriteItem{
			ArticleSummary: toArticleSummary(&full),
			FavoritedAt:    favoritedAt[i],
		})
	}

	return &dto.FavoriteListResponse{
		List:     list,
		Total:    total,
		Page:     query.Page,
		PageSize: query.PageSize,
	}, nil
}

// toArticleSummary 把 model 转成列表项。
// 抽成包级函数而非 articleService 的方法，让收藏服务也能复用同一套转换逻辑，
// 避免两处各写一遍导致字段不一致。
func toArticleSummary(article *models.Article) dto.ArticleSummary {
	tags := make([]string, 0, len(article.Tags))
	for _, tag := range article.Tags {
		tags = append(tags, tag.Name)
	}
	return dto.ArticleSummary{
		ID:         article.ID,
		Title:      article.Title,
		Preview:    article.Preview,
		Likes:      article.Likes,
		Tags:       tags,
		AuthorName: article.Author.Username,
		CreatedAt:  article.CreatedAt,
	}
}
