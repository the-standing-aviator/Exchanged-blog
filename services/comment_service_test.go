package services_test

import (
	"exchangeapp/dto"
	"exchangeapp/models"
	"exchangeapp/repositories"
	"exchangeapp/services"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// commentFixture 预置「alice 有文章 A、bob 有文章 B」的场景。
func commentFixture(t *testing.T) (*mockCommentRepo, *mockArticleRepo, *mockUserRepo) {
	t.Helper()

	userRepo := newMockUserRepo()
	alice := userRepo.seed(1, "alice")
	bob := userRepo.seed(2, "bob")

	articleRepo := newMockArticleRepo()
	articleRepo.seed(&models.Article{
		Title:  "文章A",
		UserID: alice.ID,
	})
	articleRepo.seed(&models.Article{
		Title:  "文章B",
		UserID: bob.ID,
	})

	// 注入用户表，让评论的 Author 能被填充（模拟 Preload）
	commentRepo := newMockCommentRepo().setUsers(userRepo)

	return commentRepo, articleRepo, userRepo
}

func newCommentService(
	commentRepo *mockCommentRepo,
	articleRepo *mockArticleRepo,
	userRepo *mockUserRepo,
) services.CommentService {
	return services.NewCommentService(commentRepo, articleRepo, userRepo, &mockNotifier{})
}

// TestCreateComment_TopLevel 创建顶级评论：parent_id 应为 nil。
func TestCreateComment_TopLevel(t *testing.T) {
	commentRepo, articleRepo, userRepo := commentFixture(t)
	svc := newCommentService(commentRepo, articleRepo, userRepo)

	resp, err := svc.Create("alice", 1, dto.CreateCommentRequest{Content: "顶级评论"})

	require.NoError(t, err)
	assert.Nil(t, resp.ParentID, "顶级评论的 parent_id 应为 nil")
	assert.Equal(t, "顶级评论", resp.Content)
	assert.False(t, resp.Deleted)
	assert.Equal(t, "alice", resp.AuthorName)
}

// TestCreateComment_Reply 创建回复：parent_id 应指向顶级评论。
func TestCreateComment_Reply(t *testing.T) {
	commentRepo, articleRepo, userRepo := commentFixture(t)
	svc := newCommentService(commentRepo, articleRepo, userRepo)

	parent, err := svc.Create("alice", 1, dto.CreateCommentRequest{Content: "顶级评论"})
	require.NoError(t, err)

	resp, err := svc.Create("bob", 1, dto.CreateCommentRequest{
		Content:  "回复",
		ParentID: &parent.ID,
	})

	require.NoError(t, err)
	require.NotNil(t, resp.ParentID)
	assert.Equal(t, parent.ID, *resp.ParentID)
}

// TestCreateComment_NestedTooDeep 回复一条回复（三级嵌套）：应拒绝。
//
// 这是产品约束：只支持两级楼中楼。三级会导致查询复杂度与展示问题。
func TestCreateComment_NestedTooDeep(t *testing.T) {
	commentRepo, articleRepo, userRepo := commentFixture(t)
	svc := newCommentService(commentRepo, articleRepo, userRepo)

	parent, err := svc.Create("alice", 1, dto.CreateCommentRequest{Content: "顶级"})
	require.NoError(t, err)

	reply, err := svc.Create("bob", 1, dto.CreateCommentRequest{
		Content:  "回复",
		ParentID: &parent.ID,
	})
	require.NoError(t, err)

	// 尝试回复这条回复
	_, err = svc.Create("alice", 1, dto.CreateCommentRequest{
		Content:  "三级回复",
		ParentID: &reply.ID,
	})

	assert.ErrorIs(t, err, services.ErrNestedTooDeep)
	assert.Equal(t, 2, commentRepo.createCalls, "三级嵌套应被拒绝，不写库")
}

// TestCreateComment_ParentFromAnotherArticle 父评论属于另一篇文章：应拒绝。
//
// 这是安全校验：客户端可伪造 parent_id 跨文章挂载，
// 导致回复在本文章列表中永久不可见（数据完整性被破坏）。
func TestCreateComment_ParentFromAnotherArticle(t *testing.T) {
	commentRepo, articleRepo, userRepo := commentFixture(t)
	svc := newCommentService(commentRepo, articleRepo, userRepo)

	// 在文章 1 下创建一条评论
	parent, err := svc.Create("alice", 1, dto.CreateCommentRequest{Content: "文章1的评论"})
	require.NoError(t, err)

	// 尝试在文章 2 下回复这条评论
	_, err = svc.Create("bob", 2, dto.CreateCommentRequest{
		Content:  "跨文章回复",
		ParentID: &parent.ID,
	})

	assert.ErrorIs(t, err, services.ErrParentMismatch)
	assert.Equal(t, 1, commentRepo.createCalls, "跨文章挂载应被拒绝，不写库")
}

// TestCreateComment_ArticleNotFound 文章不存在。
func TestCreateComment_ArticleNotFound(t *testing.T) {
	commentRepo, articleRepo, userRepo := commentFixture(t)
	svc := newCommentService(commentRepo, articleRepo, userRepo)

	_, err := svc.Create("alice", 9999, dto.CreateCommentRequest{Content: "评论"})

	assert.ErrorIs(t, err, services.ErrArticleNotFound)
	assert.Zero(t, commentRepo.createCalls)
}

// TestCreateComment_ParentNotFound 父评论不存在。
func TestCreateComment_ParentNotFound(t *testing.T) {
	commentRepo, articleRepo, userRepo := commentFixture(t)
	svc := newCommentService(commentRepo, articleRepo, userRepo)

	ghostID := uint(9999)
	_, err := svc.Create("alice", 1, dto.CreateCommentRequest{
		Content:  "回复不存在的评论",
		ParentID: &ghostID,
	})

	assert.ErrorIs(t, err, services.ErrCommentNotFound)
}

// TestCreateComment_ReplyToDeleted 回复已删除的评论：应拒绝。
//
// 否则回复会挂在一条空壳评论下面，用户看到「该评论已删除」加一堆回复。
func TestCreateComment_ReplyToDeleted(t *testing.T) {
	commentRepo, articleRepo, userRepo := commentFixture(t)
	svc := newCommentService(commentRepo, articleRepo, userRepo)

	parent, err := svc.Create("alice", 1, dto.CreateCommentRequest{Content: "将被删除"})
	require.NoError(t, err)

	require.NoError(t, svc.Delete("alice", parent.ID))

	_, err = svc.Create("bob", 1, dto.CreateCommentRequest{
		Content:  "回复已删除的评论",
		ParentID: &parent.ID,
	})

	assert.ErrorIs(t, err, services.ErrCommentNotFound)
}

// TestDeleteComment_Forbidden 非作者删除：应拒绝。
func TestDeleteComment_Forbidden(t *testing.T) {
	commentRepo, articleRepo, userRepo := commentFixture(t)
	svc := newCommentService(commentRepo, articleRepo, userRepo)

	comment, err := svc.Create("alice", 1, dto.CreateCommentRequest{Content: "alice的评论"})
	require.NoError(t, err)

	err = svc.Delete("bob", comment.ID)

	assert.ErrorIs(t, err, services.ErrForbidden)
	assert.Zero(t, commentRepo.deleteCalls, "越权时不应删除")
}

// TestDeleteComment_Idempotent 重复删除：幂等成功。
func TestDeleteComment_Idempotent(t *testing.T) {
	commentRepo, articleRepo, userRepo := commentFixture(t)
	svc := newCommentService(commentRepo, articleRepo, userRepo)

	comment, err := svc.Create("alice", 1, dto.CreateCommentRequest{Content: "评论"})
	require.NoError(t, err)

	require.NoError(t, svc.Delete("alice", comment.ID))

	// 第二次删除应幂等成功，而非返回 404
	err = svc.Delete("alice", comment.ID)
	assert.NoError(t, err, "重复删除应幂等成功")
}

// TestList_SoftDeletedPlaceholder 已删除的评论保留占位，但 total 不含它。
//
// 这是软删除的核心设计：列表要显示「该评论已删除」维持对话完整，
// 但「共 N 条」不应把已删除的算进去。
func TestList_SoftDeletedPlaceholder(t *testing.T) {
	commentRepo, articleRepo, userRepo := commentFixture(t)
	svc := newCommentService(commentRepo, articleRepo, userRepo)

	top, err := svc.Create("alice", 1, dto.CreateCommentRequest{Content: "顶级评论"})
	require.NoError(t, err)

	_, err = svc.Create("bob", 1, dto.CreateCommentRequest{
		Content:  "回复",
		ParentID: &top.ID,
	})
	require.NoError(t, err)

	// 删除顶级评论
	require.NoError(t, svc.Delete("alice", top.ID))

	resp, err := svc.List(1, dto.CommentListQuery{})
	require.NoError(t, err)

	require.Len(t, resp.List, 1, "已删除的评论仍应出现在列表中（占位）")
	item := resp.List[0]
	assert.True(t, item.Deleted, "应标记为已删除")
	assert.Empty(t, item.Content, "已删除评论的内容应清空")
	assert.NotEmpty(t, item.AuthorName, "作者信息应保留，供前端渲染占位")
	assert.Len(t, item.Replies, 1, "回复应保留，不因父评论删除而消失")

	assert.Equal(t, int64(0), resp.Total, "total 不应包含已删除的评论")
}

// TestList_RepliesGrouped 回复应正确分组到各自的顶级评论下。
func TestList_RepliesGrouped(t *testing.T) {
	commentRepo, articleRepo, userRepo := commentFixture(t)
	svc := newCommentService(commentRepo, articleRepo, userRepo)

	top1, err := svc.Create("alice", 1, dto.CreateCommentRequest{Content: "顶级1"})
	require.NoError(t, err)
	top2, err := svc.Create("alice", 1, dto.CreateCommentRequest{Content: "顶级2"})
	require.NoError(t, err)

	// 顶级1 下两条回复，顶级2 下一条
	_, err = svc.Create("bob", 1, dto.CreateCommentRequest{Content: "回复1-1", ParentID: &top1.ID})
	require.NoError(t, err)
	_, err = svc.Create("bob", 1, dto.CreateCommentRequest{Content: "回复1-2", ParentID: &top1.ID})
	require.NoError(t, err)
	_, err = svc.Create("bob", 1, dto.CreateCommentRequest{Content: "回复2-1", ParentID: &top2.ID})
	require.NoError(t, err)

	resp, err := svc.List(1, dto.CommentListQuery{})
	require.NoError(t, err)
	require.Len(t, resp.List, 2, "应有两条顶级评论")

	// 找到 top1 并检查它下面有 2 条回复
	var found bool
	for _, item := range resp.List {
		if item.ID == top1.ID {
			assert.Len(t, item.Replies, 2, "顶级1 应有 2 条回复")
			found = true
		}
		if item.ID == top2.ID {
			assert.Len(t, item.Replies, 1, "顶级2 应有 1 条回复")
		}
	}
	assert.True(t, found, "应能找到顶级1")
}

// TestList_NoNestedRepliesInReplies 回复内部不应再有 replies 字段。
//
// 两级结构的保证：回复的 Replies 必须为空，否则前端会渲染出三级。
func TestList_NoNestedRepliesInReplies(t *testing.T) {
	commentRepo, articleRepo, userRepo := commentFixture(t)
	svc := newCommentService(commentRepo, articleRepo, userRepo)

	top, err := svc.Create("alice", 1, dto.CreateCommentRequest{Content: "顶级"})
	require.NoError(t, err)
	_, err = svc.Create("bob", 1, dto.CreateCommentRequest{Content: "回复", ParentID: &top.ID})
	require.NoError(t, err)

	resp, err := svc.List(1, dto.CommentListQuery{})
	require.NoError(t, err)

	for _, item := range resp.List {
		for _, reply := range item.Replies {
			assert.Empty(t, reply.Replies, "回复内部不应再有嵌套回复（两级结构）")
		}
	}
}

// TestCreateComment_UserNotFound 用户不存在。
func TestCreateComment_UserNotFound(t *testing.T) {
	commentRepo, articleRepo, userRepo := commentFixture(t)
	svc := newCommentService(commentRepo, articleRepo, userRepo)

	_, err := svc.Create("ghost", 1, dto.CreateCommentRequest{Content: "评论"})

	assert.ErrorIs(t, err, repositories.ErrNotFound)
	assert.Zero(t, commentRepo.createCalls)
}

// TestList_ArticleNotFound 文章不存在时，评论列表应返回 404 而不是空列表。
//
// 这是一个真实 bug 的回归测试：List 原本没校验文章存在性，
// 导致「文章已删除但评论列表仍返回 200」，逻辑不一致。
func TestList_ArticleNotFound(t *testing.T) {
	commentRepo, articleRepo, userRepo := commentFixture(t)
	svc := newCommentService(commentRepo, articleRepo, userRepo)

	resp, err := svc.List(99999, dto.CommentListQuery{})

	assert.Nil(t, resp)
	assert.ErrorIs(t, err, services.ErrArticleNotFound,
		"文章不存在时应返回 404，而不是返回空评论列表")
}
