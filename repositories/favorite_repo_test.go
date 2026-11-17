package repositories_test

import (
	"exchangeapp/models"
	"exchangeapp/repositories"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFavoriteRepo_CreateAndExists 收藏与状态查询。
func TestFavoriteRepo_CreateAndExists(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewFavoriteRepository(db)

	favorited, err := repo.Exists(alice.ID, article.ID)
	require.NoError(t, err)
	assert.False(t, favorited)

	require.NoError(t, repo.Create(alice.ID, article.ID))

	favorited, err = repo.Exists(alice.ID, article.ID)
	require.NoError(t, err)
	assert.True(t, favorited)
}

// TestFavoriteRepo_DuplicateRejected 重复收藏被唯一索引拒绝。
func TestFavoriteRepo_DuplicateRejected(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewFavoriteRepository(db)

	require.NoError(t, repo.Create(alice.ID, article.ID))

	err := repo.Create(alice.ID, article.ID)
	assert.ErrorIs(t, err, repositories.ErrDuplicateKey,
		"重复收藏应被联合唯一索引拒绝")
}

// TestFavoriteRepo_CreateNonExistentArticle 收藏不存在的文章：应返回 ErrNotFound。
//
// 验证前置存在性检查：Favorite 无外键约束，
// 不检查的话会留下指向不存在文章的孤儿收藏记录。
func TestFavoriteRepo_CreateNonExistentArticle(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewFavoriteRepository(db)

	err := repo.Create(alice.ID, 99999)
	assert.ErrorIs(t, err, repositories.ErrNotFound)

	// 不应留下记录
	var count int64
	require.NoError(t, db.Model(&models.Favorite{}).Count(&count).Error)
	assert.Equal(t, int64(0), count, "不应留下孤儿收藏记录")
}

// TestFavoriteRepo_Delete 取消收藏。
func TestFavoriteRepo_Delete(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewFavoriteRepository(db)

	require.NoError(t, repo.Create(alice.ID, article.ID))
	require.NoError(t, repo.Delete(alice.ID, article.ID))

	favorited, err := repo.Exists(alice.ID, article.ID)
	require.NoError(t, err)
	assert.False(t, favorited)

	// 硬删除：行应真的不在了
	var count int64
	require.NoError(t, db.Model(&models.Favorite{}).Count(&count).Error)
	assert.Equal(t, int64(0), count, "取消收藏应硬删除（不留软删除痕迹）")
}

// TestFavoriteRepo_DeleteNotExists 取消未收藏的：返回 ErrNotFound。
func TestFavoriteRepo_DeleteNotExists(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewFavoriteRepository(db)

	err := repo.Delete(alice.ID, article.ID)
	assert.ErrorIs(t, err, repositories.ErrNotFound)
}

// TestFavoriteRepo_ListByUser_OrderedByFavoritedAt 列表按收藏时间倒序。
//
// 这是本接口的核心语义：用户想看「最近收藏的」而非「最近发布的」。
// 所以排序字段必须是 favorites.created_at，不能是 articles.created_at。
func TestFavoriteRepo_ListByUser_OrderedByFavoritedAt(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	// 先发布文章 1，再发布文章 2（article2 的 created_at 更晚）
	article1 := seedArticle(t, db, alice.ID, "早发布的文章")
	time.Sleep(1100 * time.Millisecond) // 确保时间戳不同（MySQL datetime(3) 精度到毫秒）
	article2 := seedArticle(t, db, alice.ID, "晚发布的文章")

	repo := repositories.NewFavoriteRepository(db)

	// 先收藏文章 2，再收藏文章 1（收藏顺序与发布顺序相反）
	require.NoError(t, repo.Create(alice.ID, article2.ID))
	time.Sleep(1100 * time.Millisecond)
	require.NoError(t, repo.Create(alice.ID, article1.ID))

	articles, favoritedAt, total, err := repo.ListByUser(alice.ID, 0, 10)
	require.NoError(t, err)

	require.Equal(t, int64(2), total)
	require.Len(t, articles, 2)

	// 断言：按收藏时间倒序 → 后收藏的文章 1 排在前面
	assert.Equal(t, article1.ID, articles[0].ID,
		"后收藏的应排前面（按 favorites.created_at 倒序，而非 articles.created_at）")
	assert.Equal(t, article2.ID, articles[1].ID)

	// 收藏时间也应递减
	assert.True(t, favoritedAt[0].After(favoritedAt[1]),
		"收藏时间应递减")
}

// TestFavoriteRepo_ListByUser_ExcludesDeletedArticles 已软删除的文章不出现在列表。
//
// 否则用户点进去会看到 404 —— 收藏列表里全是死链接。
// 但收藏记录本身保留：文章恢复后关系自动恢复。
func TestFavoriteRepo_ListByUser_ExcludesDeletedArticles(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article1 := seedArticle(t, db, alice.ID, "保留的文章")
	article2 := seedArticle(t, db, alice.ID, "将被删除的文章")

	repo := repositories.NewFavoriteRepository(db)
	require.NoError(t, repo.Create(alice.ID, article1.ID))
	require.NoError(t, repo.Create(alice.ID, article2.ID))

	// 软删除文章 2
	require.NoError(t, db.Delete(&models.Article{}, article2.ID).Error)

	articles, _, total, err := repo.ListByUser(alice.ID, 0, 10)
	require.NoError(t, err)

	assert.Equal(t, int64(1), total, "已删除的文章不应计入总数")
	require.Len(t, articles, 1)
	assert.Equal(t, article1.ID, articles[0].ID)

	// 但收藏记录本身应保留
	var favCount int64
	require.NoError(t, db.Model(&models.Favorite{}).Where("article_id = ?", article2.ID).Count(&favCount).Error)
	assert.Equal(t, int64(1), favCount,
		"收藏记录应保留（文章恢复后关系自动恢复），只是查询时被过滤")
}

// TestFavoriteRepo_ListByUser_OnlyOwnFavorites 只返回自己的收藏（数据隔离）。
func TestFavoriteRepo_ListByUser_OnlyOwnFavorites(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	bob := seedUser(t, db, "bob")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewFavoriteRepository(db)
	require.NoError(t, repo.Create(alice.ID, article.ID))
	require.NoError(t, repo.Create(bob.ID, article.ID))

	aliceFavs, _, aliceTotal, err := repo.ListByUser(alice.ID, 0, 10)
	require.NoError(t, err)
	assert.Equal(t, int64(1), aliceTotal)
	assert.Len(t, aliceFavs, 1)

	bobFavs, _, bobTotal, err := repo.ListByUser(bob.ID, 0, 10)
	require.NoError(t, err)
	assert.Equal(t, int64(1), bobTotal)
	assert.Len(t, bobFavs, 1)
}

// TestFavoriteRepo_ListByUser_Pagination 分页。
func TestFavoriteRepo_ListByUser_Pagination(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewFavoriteRepository(db)

	// 收藏 5 篇文章
	for i := 0; i < 5; i++ {
		article := seedArticle(t, db, alice.ID, "文章")
		require.NoError(t, repo.Create(alice.ID, article.ID))
	}

	// 第一页 2 条
	page1, _, total, err := repo.ListByUser(alice.ID, 0, 2)
	require.NoError(t, err)
	assert.Len(t, page1, 2)
	assert.Equal(t, int64(5), total, "total 是总数，不受分页影响")

	// 第二页 2 条
	page2, _, _, err := repo.ListByUser(alice.ID, 2, 2)
	require.NoError(t, err)
	assert.Len(t, page2, 2)

	// 两页不重叠
	assert.NotEqual(t, page1[0].ID, page2[0].ID, "分页结果不应重叠")

	// 第三页 1 条
	page3, _, _, err := repo.ListByUser(alice.ID, 4, 2)
	require.NoError(t, err)
	assert.Len(t, page3, 1)
}

// TestFavoriteRepo_ListByUser_Empty 无收藏时返回空列表而非错误。
func TestFavoriteRepo_ListByUser_Empty(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewFavoriteRepository(db)

	articles, favoritedAt, total, err := repo.ListByUser(alice.ID, 0, 10)
	require.NoError(t, err)
	assert.Empty(t, articles)
	assert.Empty(t, favoritedAt)
	assert.Equal(t, int64(0), total)
}
