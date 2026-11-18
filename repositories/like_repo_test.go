package repositories_test

import (
	"exchangeapp/models"
	"exchangeapp/repositories"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLikeRepo_CreateAndIncrement 点赞：记录与计数应同时更新（事务原子性）。
func TestLikeRepo_CreateAndIncrement(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewLikeRepository(db)

	err := repo.CreateAndIncrement(&models.Like{UserID: alice.ID, ArticleID: article.ID})
	require.NoError(t, err)

	// 断言两件事都发生了：likes 表有记录，articles.likes 加了 1
	var likeCount int64
	require.NoError(t, db.Model(&models.Like{}).Where("article_id = ?", article.ID).Count(&likeCount).Error)
	assert.Equal(t, int64(1), likeCount, "likes 表应有一条记录")

	count, err := repo.GetCount(article.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count, "articles.likes 应加一")
}

// TestLikeRepo_DuplicateRejectedByUniqueIndex 重复点赞被唯一索引拒绝。
//
// 这是本项目最关键的数据库级验证：
// 应用层「先查再插」在并发下会失效，只有唯一索引能原子裁决。
func TestLikeRepo_DuplicateRejectedByUniqueIndex(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewLikeRepository(db)

	// 第一次成功
	err := repo.CreateAndIncrement(&models.Like{UserID: alice.ID, ArticleID: article.ID})
	require.NoError(t, err)

	// 第二次应被拒绝
	err = repo.CreateAndIncrement(&models.Like{UserID: alice.ID, ArticleID: article.ID})
	assert.ErrorIs(t, err, repositories.ErrDuplicateKey,
		"重复点赞应返回 ErrDuplicateKey（由联合唯一索引裁决）")

	// 关键：计数不应被重复增加
	count, err := repo.GetCount(article.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count, "重复点赞不应让计数变成 2")
}

// TestLikeRepo_ConcurrentLikes 并发点赞同一文章：只应成功一次。
//
// 这是对唯一索引的并发验证，模拟真实世界的双击/重试场景。
func TestLikeRepo_ConcurrentLikes(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewLikeRepository(db)

	const goroutines = 20
	var (
		wg         sync.WaitGroup
		mu         sync.Mutex
		successes  int
		duplicates int
	)

	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			err := repo.CreateAndIncrement(&models.Like{UserID: alice.ID, ArticleID: article.ID})

			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				successes++
			case assert.ErrorIs(t, err, repositories.ErrDuplicateKey):
				duplicates++
			}
		}()
	}
	wg.Wait()

	assert.Equal(t, 1, successes, "并发 20 次只应有 1 次成功")
	assert.Equal(t, goroutines-1, duplicates, "其余应全部被唯一索引拒绝")

	// 最终计数必须是 1，不能是 20
	count, err := repo.GetCount(article.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count, "并发点赞后计数必须仍为 1")
}

// TestLikeRepo_DeleteAndDecrement 取消点赞：记录与计数同时更新。
func TestLikeRepo_DeleteAndDecrement(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewLikeRepository(db)

	require.NoError(t, repo.CreateAndIncrement(&models.Like{UserID: alice.ID, ArticleID: article.ID}))

	err := repo.DeleteAndDecrement(alice.ID, article.ID)
	require.NoError(t, err)

	count, err := repo.GetCount(article.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(0), count, "取消点赞后计数应归零")

	var likeCount int64
	require.NoError(t, db.Model(&models.Like{}).Where("article_id = ?", article.ID).Count(&likeCount).Error)
	assert.Equal(t, int64(0), likeCount, "likes 表记录应被删除")
}

// TestLikeRepo_DeleteNotExists 取消未点过的赞：返回 ErrNotFound。
func TestLikeRepo_DeleteNotExists(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewLikeRepository(db)

	err := repo.DeleteAndDecrement(alice.ID, article.ID)
	assert.ErrorIs(t, err, repositories.ErrNotFound)
}

// TestLikeRepo_CountNeverNegative 计数不会变成负数。
//
// 验证 GREATEST(likes - 1, 0) 的兜底作用。
// 即使数据异常（比如手工把 likes 改成 0 但存在点赞记录），
// 取消点赞也不会让计数变负。
func TestLikeRepo_CountNeverNegative(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewLikeRepository(db)

	// 制造异常状态：likes 表有记录，但 articles.likes 是 0
	require.NoError(t, db.Create(&models.Like{UserID: alice.ID, ArticleID: article.ID}).Error)
	require.NoError(t, db.Model(&models.Article{}).Where("id = ?", article.ID).
		UpdateColumn("likes", 0).Error)

	// 取消点赞
	require.NoError(t, repo.DeleteAndDecrement(alice.ID, article.ID))

	count, err := repo.GetCount(article.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(0), count, "计数不能变成负数（GREATEST 兜底）")
}

// TestLikeRepo_LikeNonExistentArticle 给不存在的文章点赞：返回 ErrNotFound。
//
// 验证 RowsAffected 检查：Like 表没有外键约束，
// 不检查的话会留下孤儿点赞记录。
func TestLikeRepo_LikeNonExistentArticle(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewLikeRepository(db)

	err := repo.CreateAndIncrement(&models.Like{UserID: alice.ID, ArticleID: 99999})
	assert.ErrorIs(t, err, repositories.ErrNotFound,
		"文章不存在时应返回 ErrNotFound，而非留下孤儿记录")

	// 事务应已回滚，likes 表不应有记录
	var likeCount int64
	require.NoError(t, db.Model(&models.Like{}).Count(&likeCount).Error)
	assert.Equal(t, int64(0), likeCount, "事务应回滚，不应留下孤儿点赞记录")
}

// TestLikeRepo_TransactionRollback 事务原子性：计数更新失败时记录也应回滚。
//
// 用删除文章表模拟第二步失败——实际上通过给 articles 表加约束很难构造，
// 这里用「文章不存在」的场景间接验证：Create 成功但 UpdateColumn 影响 0 行，
// 函数返回 ErrNotFound，事务回滚，记录不留下。
func TestLikeRepo_TransactionRollback(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewLikeRepository(db)

	// 不存在的文章：Create 成功（无外键约束），但 UpdateColumn 影响 0 行
	err := repo.CreateAndIncrement(&models.Like{UserID: alice.ID, ArticleID: 99999})
	require.ErrorIs(t, err, repositories.ErrNotFound)

	// 若事务正确回滚，Create 插入的记录应被撤销
	var count int64
	require.NoError(t, db.Model(&models.Like{}).Count(&count).Error)
	assert.Equal(t, int64(0), count,
		"事务回滚后不应留下 Create 插入的记录——这验证了原子性")
}

// TestLikeRepo_Exists 查询是否已点赞。
func TestLikeRepo_Exists(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	bob := seedUser(t, db, "bob")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewLikeRepository(db)

	liked, err := repo.Exists(alice.ID, article.ID)
	require.NoError(t, err)
	assert.False(t, liked)

	require.NoError(t, repo.CreateAndIncrement(&models.Like{UserID: alice.ID, ArticleID: article.ID}))

	liked, err = repo.Exists(alice.ID, article.ID)
	require.NoError(t, err)
	assert.True(t, liked, "alice 已点赞")

	liked, err = repo.Exists(bob.ID, article.ID)
	require.NoError(t, err)
	assert.False(t, liked, "bob 未点赞")
}

// TestLikeRepo_UpdateColumnDoesNotTouchUpdatedAt 点赞不应改变文章的 updated_at。
//
// 验证 UpdateColumn 而非 Update 的选择：后者会自动更新 updated_at，
// 导致文章按更新时间排序时因点赞而错乱。
func TestLikeRepo_UpdateColumnDoesNotTouchUpdatedAt(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	// 记录原始 updated_at
	var before models.Article
	require.NoError(t, db.First(&before, article.ID).Error)

	repo := repositories.NewLikeRepository(db)
	require.NoError(t, repo.CreateAndIncrement(&models.Like{UserID: alice.ID, ArticleID: article.ID}))

	var after models.Article
	require.NoError(t, db.First(&after, article.ID).Error)

	assert.Equal(t, before.UpdatedAt.Unix(), after.UpdatedAt.Unix(),
		"点赞不应改变文章的 updated_at（UpdateColumn 跳过自动更新时间）")
	assert.Equal(t, 1, after.Likes, "但 likes 应已加一")
}
