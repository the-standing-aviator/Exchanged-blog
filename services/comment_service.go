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
	// notifier 可选：为 nil 时不发通知（测试里可以不注入）。
	notifier NotificationCreator
}

// NewCommentService 组装评论服务。
//
// notifier 作为可选依赖：传 nil 表示不发通知。
// 这样测试可以不构造通知相关的 mock，也让「评论功能」与「通知功能」
// 在依赖层面解耦——通知挂了不影响评论。
func NewCommentService(
	commentRepo repositories.CommentRepository,
	articleRepo repositories.ArticleRepository,
	userRepo repositories.UserRepository,
	notifier NotificationCreator,
) CommentService {
	return &commentService{
		commentRepo: commentRepo,
		articleRepo: articleRepo,
		userRepo:    userRepo,
		notifier:    notifier,
	}
}

// Create 发表评论或回复。
//
// 三道校验，缺一不可：
//  1. 文章必须存在（防止给已删除/不存在的文章评论）
//  2. 父评论必须存在且未被删除（不能回复一条已删除的评论）
//  3. 父评论必须属于同一篇文章（防止跨文章挂载）
//  4. 被回复的评论必须属于同一篇文章
//
// 楼层推导规则（这是「楼内互评」的核心）：
//   - 没传 ReplyToID 也没传 ParentID  → 新的一楼（顶级评论）
//   - 只传 ParentID                   → 回复楼主（兼容老用法）
//   - 传了 ReplyToID                  → 回复楼内某条评论：
//     ParentID 自动设成它的楼层 ID，因此回复永远落在同一楼里，
//     楼里不会再起楼。
func (s *commentService) Create(username string, articleID uint, req dto.CreateCommentRequest) (*dto.CommentResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	article, err := s.articleRepo.FindByID(articleID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrArticleNotFound
		}
		return nil, err
	}

	var (
		parentID    *uint
		replyToID   *uint
		replyToName string
		// notifyTarget 被通知的人：回复某人就通知他，否则通知文章作者
		notifyTarget uint
	)

	switch {
	case req.ReplyToID != nil:
		// 回复楼内某条评论（可能是楼主，也可能是其他人）
		target, err := s.commentRepo.FindByID(*req.ReplyToID)
		if err != nil {
			if errors.Is(err, repositories.ErrNotFound) {
				return nil, ErrCommentNotFound
			}
			return nil, err
		}
		if target.DeletedAt.Valid {
			return nil, ErrCommentNotFound
		}
		// 防止跨文章挂载：客户端可以伪造 ID 指向别的文章的评论
		if target.ArticleID != articleID {
			return nil, ErrParentMismatch
		}

		// 关键：楼层 ID = 目标评论的楼层（它自己是楼就用它自己的 ID）
		floorID := target.ID
		if target.ParentID != nil {
			floorID = *target.ParentID
		}
		parentID = &floorID
		replyToID = &target.ID
		replyToName = target.Author.Username
		notifyTarget = target.UserID

	case req.ParentID != nil:
		// 兼容老用法：只传 parent_id 表示回复楼主
		parent, err := s.commentRepo.FindByID(*req.ParentID)
		if err != nil {
			if errors.Is(err, repositories.ErrNotFound) {
				return nil, ErrCommentNotFound
			}
			return nil, err
		}
		if parent.DeletedAt.Valid {
			return nil, ErrCommentNotFound
		}
		if parent.ArticleID != articleID {
			return nil, ErrParentMismatch
		}
		// 楼里不能再起楼
		if parent.ParentID != nil {
			return nil, ErrNestedTooDeep
		}
		parentID = &parent.ID
		notifyTarget = parent.UserID

	default:
		// 新的一楼
		notifyTarget = article.UserID
	}

	comment := &models.Comment{
		ArticleID: articleID,
		UserID:    user.ID,
		Content:   req.Content,
		ParentID:  parentID,
		ReplyToID: replyToID,
	}
	if err := s.commentRepo.Create(comment); err != nil {
		return nil, err
	}

	// 发通知：回复某人 → reply 通知；评论文章 → comment 通知。
	// Notify 内部会跳过「自己通知自己」。
	if s.notifier != nil {
		notifyType := models.NotifyComment
		if replyToID != nil {
			notifyType = models.NotifyReply
		}
		articleIDCopy := articleID
		commentIDCopy := comment.ID
		s.notifier.Notify(notifyTarget, user.ID, notifyType, &articleIDCopy, &commentIDCopy)
	}

	resp := s.toResponse(comment, user.Username, replyToName)
	return &resp, nil
}

// List 查文章评论：分页针对顶级评论，回复随顶级评论一起返回。
//
// 查询次数固定为 3 次，与数据量无关：
//  1. COUNT 顶级评论总数
//  2. 查一页顶级评论
//  3. 用 parent_id IN (?) 批量查这一页的所有回复
func (s *commentService) List(articleID uint, query dto.CommentListQuery) (*dto.CommentListResponse, error) {
	// 先校验文章存在。
	//
	// 为什么必须有这一步：Create 时校验了，List 漏掉的话会出现
	// 「文章 404 但评论列表 200」的不一致——已删除文章的评论仍能通过
	// 已知 URL 访问到。这是个真实的 bug，由上线前审查发现。
	if _, err := s.articleRepo.FindByID(articleID); err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrArticleNotFound
		}
		return nil, err
	}

	// 归一化分页参数（与文章列表保持一致的策略）
	query.Page, query.PageSize = normalizePaging(query.Page, query.PageSize)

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
		grouped[*r.ParentID] = append(grouped[*r.ParentID], s.toResponse(r, r.Author.Username, ""))
	}

	list := make([]dto.CommentResponse, 0, len(topLevel))
	for i := range topLevel {
		c := &topLevel[i]
		item := s.toResponse(c, c.Author.Username, "")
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
//
// replyToName 从关联里取：model 的 ReplyTo 关联在 Preload 后才有值；
// 新建评论时没有 Preload，由调用方直接传入。
func (s *commentService) toResponse(comment *models.Comment, authorName, replyToName string) dto.CommentResponse {
	resp := dto.CommentResponse{
		ID:          comment.ID,
		Content:     comment.Content,
		AuthorID:    comment.UserID,
		AuthorName:  authorName,
		ParentID:    comment.ParentID,
		ReplyToID:   comment.ReplyToID,
		ReplyToName: replyToName,
		CreatedAt:   comment.CreatedAt,
	}

	// 列表查询时若没显式传 replyToName，尝试从 Preload 的关联里取。
	// ReplyTo 是被回复的那条评论，它的 Author 才是要显示的名字。
	if resp.ReplyToName == "" && comment.ReplyTo != nil && comment.ReplyTo.ID != 0 {
		resp.ReplyToName = comment.ReplyTo.Author.Username
	}

	if comment.DeletedAt.Valid {
		resp.Deleted = true
		resp.Content = "" // 不返回已删除评论的内容
	}

	return resp
}
