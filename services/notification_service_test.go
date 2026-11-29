package services_test

import (
	"exchangeapp/dto"
	"exchangeapp/models"
	"exchangeapp/services"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// notifFixture 预置「alice 与 bob 两个用户」的场景。
func notifFixture(t *testing.T) (*mockNotifyRepo, *mockUserRepo) {
	t.Helper()

	userRepo := newMockUserRepo()
	userRepo.seed(1, "alice")
	userRepo.seed(2, "bob")

	return newMockNotifyRepo(), userRepo
}

func newNotifService(repo *mockNotifyRepo, userRepo *mockUserRepo) services.NotificationService {
	return services.NewNotificationService(repo, userRepo)
}

// TestNotify_SkipsSelf 自己触发的不通知自己。
//
// 这是同步路径（Notify 开头直接 return），可以精确断言不创建任何通知。
func TestNotify_SkipsSelf(t *testing.T) {
	repo, userRepo := notifFixture(t)
	svc := services.NewNotificationService(repo, userRepo)

	// alice 触发，通知 alice 自己（recipientID == actorID）
	svc.Notify(1, 1, models.NotifyLike, nil, nil)

	// Notify 是同步判断「自己通知自己」，直接 return，不启动 goroutine。
	// 所以这里可以立即断言（不需要等待）。
	repo.mu.Lock()
	assert.Empty(t, repo.items, "自己触发的不应产生通知")
	repo.mu.Unlock()
}

// TestNotify_CreatesNotification 正常通知会异步创建。
//
// Notify 用 goroutine 写库，这里轮询等待创建完成。
func TestNotify_CreatesNotification(t *testing.T) {
	repo, userRepo := notifFixture(t)
	svc := services.NewNotificationService(repo, userRepo)

	articleID := uint(5)
	svc.Notify(1, 2, models.NotifyReply, &articleID, nil) // bob 触发，通知 alice

	// 轮询等待异步 goroutine 写入完成
	require.Eventually(t, func() bool {
		repo.mu.Lock()
		defer repo.mu.Unlock()
		return len(repo.items) == 1
	}, 500*time.Millisecond, 10*time.Millisecond, "通知应被异步创建")

	repo.mu.Lock()
	defer repo.mu.Unlock()
	n := repo.items[0]
	assert.Equal(t, uint(1), n.RecipientID)
	assert.Equal(t, uint(2), n.ActorID)
	assert.Equal(t, models.NotifyReply, n.Type)
	assert.Equal(t, &articleID, n.ArticleID)
	assert.False(t, n.IsRead)
}

// TestUnreadCount 未读数统计。
func TestUnreadCount(t *testing.T) {
	repo, userRepo := notifFixture(t)
	svc := newNotifService(repo, userRepo)

	// 直接通过 repo 预置两条：一条已读一条未读
	repo.items = []models.Notification{
		{ID: 1, RecipientID: 1, ActorID: 2, Type: models.NotifyLike, IsRead: false},
		{ID: 2, RecipientID: 1, ActorID: 2, Type: models.NotifyFollow, IsRead: true},
		{ID: 3, RecipientID: 2, ActorID: 1, Type: models.NotifyLike, IsRead: false}, // 别人的
	}

	count, err := svc.UnreadCount("alice")
	require.NoError(t, err)
	assert.Equal(t, int64(1), count, "只有 alice 的未读通知计 1 条")
}

// TestList_ReturnsUnreadCount 列表返回未读数。
func TestList_ReturnsUnreadCount(t *testing.T) {
	repo, userRepo := notifFixture(t)
	svc := newNotifService(repo, userRepo)

	repo.items = []models.Notification{
		{ID: 1, RecipientID: 1, ActorID: 2, Type: models.NotifyLike, IsRead: false},
		{ID: 2, RecipientID: 1, ActorID: 2, Type: models.NotifyFollow, IsRead: true},
	}

	resp, err := svc.List("alice", dto.NotificationListQuery{})
	require.NoError(t, err)
	assert.Equal(t, int64(2), resp.Total)
	assert.Equal(t, int64(1), resp.UnreadCount)
	assert.Len(t, resp.List, 2)
}

// TestList_UnreadOnly 只看未读。
func TestList_UnreadOnly(t *testing.T) {
	repo, userRepo := notifFixture(t)
	svc := newNotifService(repo, userRepo)

	repo.items = []models.Notification{
		{ID: 1, RecipientID: 1, ActorID: 2, Type: models.NotifyLike, IsRead: false},
		{ID: 2, RecipientID: 1, ActorID: 2, Type: models.NotifyFollow, IsRead: true},
	}

	resp, err := svc.List("alice", dto.NotificationListQuery{UnreadOnly: true})
	require.NoError(t, err)
	assert.Equal(t, int64(1), resp.Total)
	assert.Len(t, resp.List, 1)
	assert.Equal(t, models.NotifyLike, resp.List[0].Type)
}

// TestMarkRead 标记单条已读。
func TestMarkRead(t *testing.T) {
	repo, userRepo := notifFixture(t)
	svc := newNotifService(repo, userRepo)

	repo.items = []models.Notification{
		{ID: 1, RecipientID: 1, ActorID: 2, Type: models.NotifyLike, IsRead: false},
	}

	require.NoError(t, svc.MarkRead("alice", 1))

	repo.mu.Lock()
	defer repo.mu.Unlock()
	assert.True(t, repo.items[0].IsRead, "通知应被标记为已读")
}

// TestMarkRead_OthersNotification 标记别人的通知应返回 ErrNotificationNotFound。
//
// 权限校验在 repository 的 WHERE 里（id AND recipient_id），
// 越权标记返回 ErrNotFound，由 service 翻译为 ErrNotificationNotFound。
func TestMarkRead_OthersNotification(t *testing.T) {
	repo, userRepo := notifFixture(t)
	svc := newNotifService(repo, userRepo)

	// 通知属于 alice(id=1)，bob(id=2) 尝试标记
	repo.items = []models.Notification{
		{ID: 1, RecipientID: 1, ActorID: 2, Type: models.NotifyLike, IsRead: false},
	}

	err := svc.MarkRead("bob", 1)
	assert.ErrorIs(t, err, services.ErrNotificationNotFound)
}

// TestMarkAllRead 全部标记已读。
func TestMarkAllRead(t *testing.T) {
	repo, userRepo := notifFixture(t)
	svc := newNotifService(repo, userRepo)

	repo.items = []models.Notification{
		{ID: 1, RecipientID: 1, ActorID: 2, Type: models.NotifyLike, IsRead: false},
		{ID: 2, RecipientID: 1, ActorID: 2, Type: models.NotifyFollow, IsRead: false},
		{ID: 3, RecipientID: 2, ActorID: 1, Type: models.NotifyLike, IsRead: false}, // 别人的
	}

	require.NoError(t, svc.MarkAllRead("alice"))

	repo.mu.Lock()
	defer repo.mu.Unlock()
	assert.True(t, repo.items[0].IsRead)
	assert.True(t, repo.items[1].IsRead)
	assert.False(t, repo.items[2].IsRead, "别人的通知不应被标记")
}

// TestList_ArticleDeletedFlag 文章已删除时通知带 article_deleted 标记。
func TestList_ArticleDeletedFlag(t *testing.T) {
	repo, userRepo := notifFixture(t)
	svc := newNotifService(repo, userRepo)

	// article_id 为 nil 的通知（文章删除后被清理逻辑置空）
	repo.items = []models.Notification{
		{ID: 1, RecipientID: 1, ActorID: 2, Type: models.NotifyReply, IsRead: false, ArticleID: nil},
	}

	resp, err := svc.List("alice", dto.NotificationListQuery{})
	require.NoError(t, err)
	require.Len(t, resp.List, 1)
	assert.True(t, resp.List[0].ArticleDeleted, "article_id 为 null 应标记文章已删除")
}
