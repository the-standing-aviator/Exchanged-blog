package services

import (
	"errors"
	"exchangeapp/dto"
	"exchangeapp/models"
	"exchangeapp/repositories"
	"log"
	"unicode/utf8"
)

// 通知相关错误。ErrForbidden 复用已有定义。
var (
	// ErrNotificationNotFound 通知不存在或不属于当前用户。
	ErrNotificationNotFound = errors.New("notification not found")
)

// NotificationService 通知业务。
type NotificationService interface {
	// List 我的通知列表（分页），同时返回未读数。
	List(username string, query dto.NotificationListQuery) (*dto.NotificationListResponse, error)
	// UnreadCount 未读数。前端轮询这个接口更新红点。
	UnreadCount(username string) (int64, error)
	// MarkRead 标记单条已读。
	MarkRead(username string, id uint) error
	// MarkAllRead 全部标记已读。
	MarkAllRead(username string) error
	// Notify 创建一条通知（供其他 service 调用）。
	// 放在接口里是为了让 router 能把同一个实例既当 NotificationService
	// 又当 NotificationCreator 注入给 comment/like/follow service。
	Notify(recipientID, actorID uint, notifyType string, articleID, commentID *uint)
}

type notificationService struct {
	notifyRepo repositories.NotificationRepository
	userRepo   repositories.UserRepository
}

func NewNotificationService(
	notifyRepo repositories.NotificationRepository,
	userRepo repositories.UserRepository,
) NotificationService {
	return &notificationService{notifyRepo: notifyRepo, userRepo: userRepo}
}

// List 我的通知列表。
func (s *notificationService) List(username string, query dto.NotificationListQuery) (*dto.NotificationListResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	page, pageSize := normalizePaging(query.Page, query.PageSize)
	offset := (page - 1) * pageSize

	items, total, err := s.notifyRepo.ListByRecipient(user.ID, query.UnreadOnly, offset, pageSize)
	if err != nil {
		return nil, err
	}

	// 未读数每次列表都带上，前端不必再单独请求一次
	unread, err := s.notifyRepo.CountUnread(user.ID)
	if err != nil {
		return nil, err
	}

	list := make([]dto.NotificationResponse, 0, len(items))
	for i := range items {
		list = append(list, toNotificationResponse(&items[i]))
	}

	return &dto.NotificationListResponse{
		List:        list,
		Total:       total,
		Page:        page,
		PageSize:    pageSize,
		UnreadCount: unread,
	}, nil
}

func (s *notificationService) UnreadCount(username string) (int64, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return 0, err
	}
	return s.notifyRepo.CountUnread(user.ID)
}

// MarkRead 标记单条已读。
// 仓库层的 WHERE 条件已包含 recipient_id，越权改别人的通知会返回 ErrNotFound。
func (s *notificationService) MarkRead(username string, id uint) error {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return err
	}

	err = s.notifyRepo.MarkRead(id, user.ID)
	if errors.Is(err, repositories.ErrNotFound) {
		return ErrNotificationNotFound
	}
	return err
}

func (s *notificationService) MarkAllRead(username string) error {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return err
	}
	return s.notifyRepo.MarkAllRead(user.ID)
}

// ---- 以下是「创建通知」的内部方法，供其他 service 调用 ----

// NotificationCreator 供其他 service 依赖的最小接口。
//
// 为什么单独定义：comment/like/follow service 只需要「发通知」这一个能力，
// 依赖完整的 NotificationService 接口会让它们多出 List/MarkRead 等方法，
// 测试时的 mock 也更笨重。接口隔离原则（ISP）的实际应用。
type NotificationCreator interface {
	// Notify 创建一条通知。recipientID 与 actorID 相同时自动跳过
	// （自己评论自己的文章不该收到通知）。
	Notify(recipientID, actorID uint, notifyType string, articleID, commentID *uint)
}

// Notify 创建通知。
//
// 三个设计要点：
//  1. 自己触发的不通知自己——否则用户每次评论自己的文章都会收到一条。
//  2. 任何失败只记日志，不返回错误：通知是「锦上添花」的功能，
//     不能因为通知写失败就让「评论成功」变成失败。这与缓存删除失败的处理一致。
//  3. 异步执行：用 goroutine 写库，不阻塞主请求。通知晚几百毫秒无所谓，
//     但让用户等通知写完才返回响应是没必要的。
func (s *notificationService) Notify(
	recipientID, actorID uint, notifyType string, articleID, commentID *uint,
) {
	if recipientID == 0 || recipientID == actorID {
		return
	}

	notification := &models.Notification{
		RecipientID: recipientID,
		ActorID:     actorID,
		Type:        notifyType,
		ArticleID:   articleID,
		CommentID:   commentID,
	}

	// 异步写入。失败只记日志——通知丢了不影响主流程，
	// 而让评论接口因为通知写失败而报错是不可接受的。
	go func() {
		if err := s.notifyRepo.Create(notification); err != nil {
			log.Printf("[warn] create notification failed: %v", err)
		}
	}()
}

// toNotificationResponse 把 model 转成 DTO。
func toNotificationResponse(n *models.Notification) dto.NotificationResponse {
	resp := dto.NotificationResponse{
		ID:        n.ID,
		Type:      n.Type,
		Read:      n.IsRead,
		ActorName: n.Actor.Username,
		ArticleID: n.ArticleID,
		CommentID: n.CommentID,
		CreatedAt: n.CreatedAt,
	}

	// 文章标题与「文章是否已删除」。
	//
	// 两种情况都要处理：
	//  1. article_id 为 NULL —— 文章删除时被清理逻辑置空，明确知道文章没了
	//  2. article_id 有值但 Preload 拿不到 —— 历史数据或并发删除的残留
	// 两种都标记 ArticleDeleted，前端据此不渲染「查看原文」链接，
	// 避免用户点进去 404。
	if n.ArticleID == nil {
		resp.ArticleDeleted = true
	} else if n.Article != nil && n.Article.ID != 0 {
		resp.ArticleTitle = n.Article.Title
	} else {
		resp.ArticleDeleted = true
	}

	// 评论摘要：截断到 40 个字符，前端列表里够用
	if n.Comment != nil && n.Comment.ID != 0 && n.Comment.Content != "" {
		resp.CommentPreview = truncateRunes(n.Comment.Content, 40)
	}

	return resp
}

// truncateRunes 按字符（而非字节）截断，避免把中文切成半个字。
//
// 用 utf8 计数而不是 len()：len("中文") 是 6（字节），
// 按字节截断会切出乱码。这是处理中文文本的基本要求。
func truncateRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	runes := []rune(s)
	return string(runes[:limit]) + "…"
}
