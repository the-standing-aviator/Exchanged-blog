package services

import (
	"errors"
	"exchangeapp/dto"
	"exchangeapp/models"
	"exchangeapp/repositories"
)

// 评论业务错误。
var (
	ErrCommentNotFound = errors.New("comment not found")
	// ErrNestedTooDeep 尝试回复一条回复（三级嵌套）。
	ErrNestedTooDeep = errors.New("comment nesting exceeds two levels")
	// ErrParentMismatch 父评论不属于该文章。
	ErrParentMismatch = errors.New("parent comment belongs to another article")
)

// CommentService 评论业务接口。
type CommentService interface {
	Create(username string, articleID uint, req dto.CreateCommentRequest) (*dto.CommentResponse, error)
	List(articleID uint, query dto.CommentListQuery) (*dto.CommentListResponse, error)
	Delete(username string, commentID uint) error
}

type commentService struct {
	commentRepo repositories.CommentRepository
	articleRepo repositories.ArticleRepository
	userRepo    repositories.UserRepository
}

func NewCommentService(
	commentRepo repositories.CommentRepository,
	articleRepo repositories.ArticleRepository,
	userRepo repositories.UserRepository,
) CommentService {
	return &commentService{
		commentRepo: commentRepo,
		articleRepo: articleRepo,
		userRepo:    userRepo,
	}
}

// Create 发表评论或回复。
//
// 三道校验，缺一不可：
//  1. 文章必须存在（防止给已删除/不存在的文章评论）
//  2. 父评论必须存在且未被删除（不能回复一条已删除的评论）
//  3. 父评论必须属于同一篇文章（防止跨文章挂载）
//  4. 父评论自身必须是顶级评论（禁止三级嵌套）
func (s *commentService) Create(username string, articleID uint, req dto.CreateCommentRequest) (*dto.CommentResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	// 1. 文章存在性
	if _, err := s.articleRepo.FindByID(articleID); err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrArticleNotFound
		}
		return nil, err
	}

	// 2/3/4. 回复场景的父评论校验
	if req.ParentID != nil {
		parent, err := s.commentRepo.FindByID(*req.ParentID)
		if err != nil {
			if errors.Is(err, repositories.ErrNotFound) {
				return nil, ErrCommentNotFound
			}
			return nil, err
		}

		// 不能回复已删除的评论：否则回复会挂在一个空壳下面
		if parent.DeletedAt.Valid {
			return nil, ErrCommentNotFound
		}

		// 防止跨文章挂载：客户端可以伪造 parent_id 指向别的文章的评论
		if parent.ArticleID != articleID {
			return nil, ErrParentMismatch
		}

		// 只允许两级：父评论必须是顶级评论
		if parent.ParentID != nil {
			return nil, ErrNestedTooDeep
		}
	}

	comment := &models.Comment{
		ArticleID: articleID,
		UserID:    user.ID,
		Content:   req.Content,
		ParentID:  req.ParentID,
	}
	if err := s.commentRepo.Create(comment); err != nil {
		return nil, err
	}

	resp := s.toResponse(comment, user.Username)
	return &resp, nil
}

// List 查文章评论：分页针对顶级评论，回复随顶级评论一起返回。
//
// 查询次数固定为 3 次，与数据量无关：
//  1. COUNT 顶级评论总数
//  2. 查一页顶级评论
//  3. 用 parent_id IN (?) 批量查这一页的所有回复
func (s *commentService) List(articleID uint, query dto.CommentListQuery) (*dto.CommentListResponse, error) {
	// 归一化分页参数（与文章列表保持一致的策略）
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
	topLevel, total, err := s.commentRepo.ListTopLevel(articleID, offset, query.PageSize)
	if err != nil {
		return nil, err
	}

	// 收集顶级评论 ID，批量查回复
	parentIDs := make([]uint, 0, len(topLevel))
	for i := range topLevel {
		parentIDs = append(parentIDs, topLevel[i].ID)
	}

	replies, err := s.commentRepo.ListReplies(parentIDs)
	if err != nil {
		return nil, err
	}

	// 用 map 把回复按 parent_id 分组，避免 O(n²) 的双重循环。
	// 显式判空而不是直接解引用：正确性不应依赖「ListReplies 的查询条件
	// 恰好保证了 parent_id 非空」这个隐含前提。
	grouped := make(map[uint][]dto.CommentResponse, len(parentIDs))
	for i := range replies {
		r := &replies[i]
		if r.ParentID == nil {
			continue
		}
		grouped[*r.ParentID] = append(grouped[*r.ParentID], s.toResponse(r, r.Author.Username))
	}

	list := make([]dto.CommentResponse, 0, len(topLevel))
	for i := range topLevel {
		c := &topLevel[i]
		item := s.toResponse(c, c.Author.Username)
		if children, ok := grouped[c.ID]; ok {
			item.Replies = children
		}
		list = append(list, item)
	}

	return &dto.CommentListResponse{
		List:     list,
		Total:    total,
		Page:     query.Page,
		PageSize: query.PageSize,
	}, nil
}

// Delete 删除评论（软删除）。
//
// 幂等语义：重复删除返回成功，不报错。
// 理由与点赞一致——用户重复点击、网络重试是高频场景，
// 而「评论已不存在」本来就是用户想要的结果。
func (s *commentService) Delete(username string, commentID uint) error {
	comment, err := s.commentRepo.FindByID(commentID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return ErrCommentNotFound
		}
		return err
	}

	// 归属校验：只有作者本人能删
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return err
	}
	if user.ID != comment.UserID {
		return ErrForbidden
	}

	// 已删除 → 幂等成功
	if comment.DeletedAt.Valid {
		return nil
	}

	if err := s.commentRepo.Delete(commentID); err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil // 并发下别人先删了，同样幂等成功
		}
		return err
	}
	return nil
}

// toResponse 把 model 转成 API 形状。
//
// 已删除的评论：content 置空、deleted=true，但保留 ID/作者/时间，
// 这样前端能渲染「该评论已删除」的占位，回复不会悬空。
func (s *commentService) toResponse(comment *models.Comment, authorName string) dto.CommentResponse {
	resp := dto.CommentResponse{
		ID:         comment.ID,
		Content:    comment.Content,
		AuthorID:   comment.UserID,
		AuthorName: authorName,
		ParentID:   comment.ParentID,
		CreatedAt:  comment.CreatedAt,
	}

	if comment.DeletedAt.Valid {
		resp.Deleted = true
		resp.Content = "" // 不返回已删除评论的内容
	}

	return resp
}
