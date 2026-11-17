package repositories_test

import (
	"exchangeapp/models"
	"exchangeapp/repositories"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCommentRepo_Create 创建评论。
func TestCommentRepo_Create(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewCommentRepository(db)

	comment := &models.Comment{
		ArticleID: article.ID,
		UserID:    alice.ID,
		Content:   "顶级评论",
	}
	require.NoError(t, repo.Create(comment))
	assert.NotZero(t, comment.ID, "创建后应回填 ID")
}

// TestCommentRepo_ListTopLevel_ExcludesDeletedFromTotal 列表含已删除、计数不含。
//
// 这是软删除最容易写错的地方：
//   - 列表用 Unscoped：已删除的作为占位返回（维持对话完整）
//   - 计数用默认作用域：已删除的不计入 total（否则「共 N 条」虚高）
//
// 两个查询刻意用不同作用域，这个测试锁住该行为。
func TestCommentRepo_ListTopLevel_ExcludesDeletedFromTotal(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewCommentRepository(db)

	// 创建 3 条顶级评论
	var ids []uint
	for i := 0; i < 3; i++ {
		c := &models.Comment{ArticleID: article.ID, UserID: alice.ID, Content: "评论"}
		require.NoError(t, repo.Create(c))
		ids = append(ids, c.ID)
	}

	// 删除其中一条
	require.NoError(t, repo.Delete(ids[0]))

	comments, total, err := repo.ListTopLevel(article.ID, 0, 10)
	require.NoError(t, err)

	assert.Len(t, comments, 3, "列表应包含已删除的评论（作为占位）")
	assert.Equal(t, int64(2), total, "total 不应包含已删除的评论")
}

// TestCommentRepo_ListTopLevel_OnlyTopLevel 只返回顶级评论，不含回复。
func TestCommentRepo_ListTopLevel_OnlyTopLevel(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewCommentRepository(db)

	parent := &models.Comment{ArticleID: article.ID, UserID: alice.ID, Content: "顶级"}
	require.NoError(t, repo.Create(parent))

	reply := &models.Comment{
		ArticleID: article.ID,
		UserID:    alice.ID,
		Content:   "回复",
		ParentID:  &parent.ID,
	}
	require.NoError(t, repo.Create(reply))

	comments, total, err := repo.ListTopLevel(article.ID, 0, 10)
	require.NoError(t, err)

	assert.Len(t, comments, 1, "只应返回顶级评论")
	assert.Equal(t, int64(1), total)
	assert.Equal(t, parent.ID, comments[0].ID)
}

// TestCommentRepo_ListTopLevel_OtherArticle 不返回其他文章的评论。
func TestCommentRepo_ListTopLevel_OtherArticle(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article1 := seedArticle(t, db, alice.ID, "文章1")
	article2 := seedArticle(t, db, alice.ID, "文章2")

	repo := repositories.NewCommentRepository(db)

	require.NoError(t, repo.Create(&models.Comment{ArticleID: article1.ID, UserID: alice.ID, Content: "文章1的评论"}))
	require.NoError(t, repo.Create(&models.Comment{ArticleID: article2.ID, UserID: alice.ID, Content: "文章2的评论"}))

	comments, total, err := repo.ListTopLevel(article1.ID, 0, 10)
	require.NoError(t, err)

	assert.Len(t, comments, 1, "只应返回指定文章的评论")
	assert.Equal(t, int64(1), total)
	assert.Equal(t, "文章1的评论", comments[0].Content)
}

// TestCommentRepo_ListReplies 批量查回复。
func TestCommentRepo_ListReplies(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewCommentRepository(db)

	parent1 := &models.Comment{ArticleID: article.ID, UserID: alice.ID, Content: "顶级1"}
	require.NoError(t, repo.Create(parent1))
	parent2 := &models.Comment{ArticleID: article.ID, UserID: alice.ID, Content: "顶级2"}
	require.NoError(t, repo.Create(parent2))

	// 顶级1 下 2 条回复，顶级2 下 1 条
	for _, pid := range []uint{parent1.ID, parent1.ID, parent2.ID} {
		id := pid
		require.NoError(t, repo.Create(&models.Comment{
			ArticleID: article.ID, UserID: alice.ID, Content: "回复", ParentID: &id,
		}))
	}

	replies, err := repo.ListReplies([]uint{parent1.ID, parent2.ID})
	require.NoError(t, err)
	assert.Len(t, replies, 3, "应查出所有回复")

	// 只查 parent1 的回复
	replies, err = repo.ListReplies([]uint{parent1.ID})
	require.NoError(t, err)
	assert.Len(t, replies, 2, "只应返回 parent1 的回复")
}

// TestCommentRepo_ListReplies_IncludesDeleted 回复列表也应包含已删除的（占位）。
func TestCommentRepo_ListReplies_IncludesDeleted(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewCommentRepository(db)

	parent := &models.Comment{ArticleID: article.ID, UserID: alice.ID, Content: "顶级"}
	require.NoError(t, repo.Create(parent))

	reply := &models.Comment{ArticleID: article.ID, UserID: alice.ID, Content: "回复", ParentID: &parent.ID}
	require.NoError(t, repo.Create(reply))

	require.NoError(t, repo.Delete(reply.ID))

	replies, err := repo.ListReplies([]uint{parent.ID})
	require.NoError(t, err)

	assert.Len(t, replies, 1, "已删除的回复也应返回（占位）")
	assert.True(t, replies[0].DeletedAt.Valid, "应标记为已删除")
}

// TestCommentRepo_ListReplies_EmptyIDs 空 ID 列表应返回空切片，不报错。
//
// 验证 ListReplies 的空值处理：不处理的话会生成非法 SQL "WHERE parent_id IN ()"。
func TestCommentRepo_ListReplies_EmptyIDs(t *testing.T) {
	db := setupTestDB(t)

	repo := repositories.NewCommentRepository(db)

	replies, err := repo.ListReplies(nil)
	require.NoError(t, err, "空 ID 列表不应报错")
	assert.Empty(t, replies)
}

// TestCommentRepo_FindByID_FindsDeleted 用 Unscoped 能查到已删除的评论。
//
// 这是删除幂等的前提：重复删除时要能识别「已删除」状态。
// 如果用默认作用域，已删除的查不到 → 返回 ErrNotFound → 破坏幂等。
func TestCommentRepo_FindByID_FindsDeleted(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewCommentRepository(db)

	comment := &models.Comment{ArticleID: article.ID, UserID: alice.ID, Content: "评论"}
	require.NoError(t, repo.Create(comment))
	require.NoError(t, repo.Delete(comment.ID))

	// 关键：删除后仍能查到
	found, err := repo.FindByID(comment.ID)
	require.NoError(t, err, "已删除的评论也应能查到（Unscoped）")
	assert.True(t, found.DeletedAt.Valid, "应带有删除标记")
}

// TestCommentRepo_Delete 软删除：行仍在库中，只是标记 deleted_at。
func TestCommentRepo_Delete(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewCommentRepository(db)

	comment := &models.Comment{ArticleID: article.ID, UserID: alice.ID, Content: "评论"}
	require.NoError(t, repo.Create(comment))

	require.NoError(t, repo.Delete(comment.ID))

	// 默认作用域查不到
	var count int64
	require.NoError(t, db.Model(&models.Comment{}).Where("id = ?", comment.ID).Count(&count).Error)
	assert.Equal(t, int64(0), count, "默认查询应过滤已删除的")

	// Unscoped 能查到，且 deleted_at 有值
	var deleted models.Comment
	require.NoError(t, db.Unscoped().First(&deleted, comment.ID).Error)
	assert.True(t, deleted.DeletedAt.Valid, "deleted_at 应有值")
}

// TestCommentRepo_DeleteNotExists 删除不存在的评论：返回 ErrNotFound。
func TestCommentRepo_DeleteNotExists(t *testing.T) {
	db := setupTestDB(t)

	repo := repositories.NewCommentRepository(db)

	err := repo.Delete(99999)
	assert.ErrorIs(t, err, repositories.ErrNotFound)
}

// TestCommentRepo_DeleteTwice 重复删除：第二次返回 ErrNotFound（repository 层）。
//
// 注意：repository 层返回错误，由 service 层翻译为幂等成功。
// 职责分离：仓库只报告事实，业务决定如何处理。
func TestCommentRepo_DeleteTwice(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewCommentRepository(db)

	comment := &models.Comment{ArticleID: article.ID, UserID: alice.ID, Content: "评论"}
	require.NoError(t, repo.Create(comment))

	require.NoError(t, repo.Delete(comment.ID))

	// GORM 的 Delete 对已软删除的记录会返回 RowsAffected = 0
	err := repo.Delete(comment.ID)
	assert.ErrorIs(t, err, repositories.ErrNotFound,
		"仓库层返回 ErrNotFound，由 service 层决定幂等语义")
}

// TestCommentRepo_Pagination 分页正确性。
func TestCommentRepo_Pagination(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewCommentRepository(db)

	for i := 0; i < 5; i++ {
		require.NoError(t, repo.Create(&models.Comment{
			ArticleID: article.ID, UserID: alice.ID, Content: "评论",
		}))
	}

	// 第一页：2 条
	page1, total, err := repo.ListTopLevel(article.ID, 0, 2)
	require.NoError(t, err)
	assert.Len(t, page1, 2)
	assert.Equal(t, int64(5), total, "total 是总数，不受分页影响")

	// 第二页：2 条
	page2, _, err := repo.ListTopLevel(article.ID, 2, 2)
	require.NoError(t, err)
	assert.Len(t, page2, 2)

	// 两页内容不应重复
	assert.NotEqual(t, page1[0].ID, page2[0].ID, "分页结果不应重叠")

	// 第三页：1 条
	page3, _, err := repo.ListTopLevel(article.ID, 4, 2)
	require.NoError(t, err)
	assert.Len(t, page3, 1, "最后一页只有 1 条")
}

// TestCommentRepo_PreloadAuthor 查询时应预加载作者。
func TestCommentRepo_PreloadAuthor(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewCommentRepository(db)

	require.NoError(t, repo.Create(&models.Comment{
		ArticleID: article.ID, UserID: alice.ID, Content: "评论",
	}))

	comments, _, err := repo.ListTopLevel(article.ID, 0, 10)
	require.NoError(t, err)
	require.Len(t, comments, 1)

	assert.Equal(t, "alice", comments[0].Author.Username,
		"应预加载作者信息（Preload），避免 N+1")
}
