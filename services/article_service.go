package services

import (
	"errors"
	"exchangeapp/dto"
	"exchangeapp/models"
	"exchangeapp/repositories"
)

// 文章业务错误。service 只描述「业务上出了什么问题」，HTTP 状态码由 controller 决定。
var (
	ErrArticleNotFound = errors.New("article not found")
	ErrForbidden       = errors.New("forbidden")
)

const (
	defaultPage     = 1
	defaultPageSize = 10
	maxPageSize     = 100
)

// ArticleService 文章业务接口。
type ArticleService interface {
	Create(username string, req dto.CreateArticleRequest) (*dto.ArticleResponse, error)
	GetByID(id uint) (*dto.ArticleResponse, error)
	List(query dto.ArticleListQuery) (*dto.ArticleListResponse, error)
	Update(username string, id uint, req dto.UpdateArticleRequest) (*dto.ArticleResponse, error)
	Delete(username string, id uint) error
}

type articleService struct {
	articleRepo repositories.ArticleRepository
	tagRepo     repositories.TagRepository
	userRepo    repositories.UserRepository
}

// NewArticleService 注入三个仓库：文章本身、标签（多对多）、用户（username → UserID）。
func NewArticleService(
	articleRepo repositories.ArticleRepository,
	tagRepo repositories.TagRepository,
	userRepo repositories.UserRepository,
) ArticleService {
	return &articleService{
		articleRepo: articleRepo,
		tagRepo:     tagRepo,
		userRepo:    userRepo,
	}
}

func (s *articleService) Create(username string, req dto.CreateArticleRequest) (*dto.ArticleResponse, error) {
	// 1. username → User：JWT 里只有用户名，写库需要 UserID
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	// 2. 标签名 → 标签实体（不存在的自动创建）
	tags, err := s.tagRepo.FindOrCreateByNames(req.Tags)
	if err != nil {
		return nil, err
	}

	article := &models.Article{
		Title:   req.Title,
		Content: req.Content,
		Preview: req.Preview,
		UserID:  user.ID,
	}

	// 3. 文章与标签关联在同一事务内完成
	if err := s.articleRepo.CreateWithTags(article, tags); err != nil {
		return nil, err
	}

	return s.toResponse(article, user.Username), nil
}

func (s *articleService) GetByID(id uint) (*dto.ArticleResponse, error) {
	article, err := s.articleRepo.FindByID(id)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrArticleNotFound
		}
		return nil, err
	}
	return s.toResponse(article, article.Author.Username), nil
}

func (s *articleService) List(query dto.ArticleListQuery) (*dto.ArticleListResponse, error) {
	// 归一化分页参数：未传给默认值，超上限则截断，防止 page_size=1000000 打爆数据库
	if query.Page < 1 {
		query.Page = defaultPage
	}
	if query.PageSize < 1 {
		query.PageSize = defaultPageSize
	}
	if query.PageSize > maxPageSize {
		query.PageSize = maxPageSize
	}

	articles, total, err := s.articleRepo.List(query)
	if err != nil {
		return nil, err
	}

	list := make([]dto.ArticleSummary, 0, len(articles))
	for i := range articles {
		list = append(list, s.toSummary(&articles[i]))
	}

	return &dto.ArticleListResponse{
		List:     list,
		Total:    total,
		Page:     query.Page,
		PageSize: query.PageSize,
	}, nil
}

func (s *articleService) Update(username string, id uint, req dto.UpdateArticleRequest) (*dto.ArticleResponse, error) {
	article, err := s.articleRepo.FindByID(id)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrArticleNotFound
		}
		return nil, err
	}

	// 归属校验：只有作者本人能改。不校验就是典型的越权（IDOR）漏洞。
	if err := s.assertOwner(username, article.UserID); err != nil {
		return nil, err
	}

	tags, err := s.tagRepo.FindOrCreateByNames(req.Tags)
	if err != nil {
		return nil, err
	}

	article.Title = req.Title
	article.Content = req.Content
	article.Preview = req.Preview
	// 内存里的 Tags 还是旧的，同步成新标签，否则响应体返回的还是改之前的标签
	article.Tags = tags

	if err := s.articleRepo.UpdateWithTags(article, tags); err != nil {
		return nil, err
	}

	return s.toResponse(article, article.Author.Username), nil
}

func (s *articleService) Delete(username string, id uint) error {
	article, err := s.articleRepo.FindByID(id)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return ErrArticleNotFound
		}
		return err
	}

	if err := s.assertOwner(username, article.UserID); err != nil {
		return err
	}

	return s.articleRepo.Delete(id)
}

// assertOwner 校验当前登录用户是否为文章作者。
func (s *articleService) assertOwner(username string, authorID uint) error {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return err
	}
	if user.ID != authorID {
		return ErrForbidden
	}
	return nil
}

// toResponse 把 model 转换成 API 形状：只暴露该暴露的字段（不含密码等）。
func (s *articleService) toResponse(article *models.Article, authorName string) *dto.ArticleResponse {
	tags := make([]string, 0, len(article.Tags))
	for _, tag := range article.Tags {
		tags = append(tags, tag.Name)
	}
	return &dto.ArticleResponse{
		ID:         article.ID,
		Title:      article.Title,
		Content:    article.Content,
		Preview:    article.Preview,
		Likes:      article.Likes,
		Tags:       tags,
		AuthorID:   article.UserID,
		AuthorName: authorName,
		CreatedAt:  article.CreatedAt,
		UpdatedAt:  article.UpdatedAt,
	}
}

func (s *articleService) toSummary(article *models.Article) dto.ArticleSummary {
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
