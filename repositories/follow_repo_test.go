package repositories_test

import (
	"exchangeapp/models"
	"exchangeapp/repositories"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFollowRepo_CreateAndExists 关注与状态查询。
func TestFollowRepo_CreateAndExists(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	bob := seedUser(t, db, "bob")

	repo := repositories.NewFollowRepository(db)

	following, err := repo.Exists(alice.ID, bob.ID)
	require.NoError(t, err)
	assert.False(t, following)

	require.NoError(t, repo.Create(alice.ID, bob.ID))

	following, err = repo.Exists(alice.ID, bob.ID)
	require.NoError(t, err)
	assert.True(t, following)
}

// TestFollowRepo_DirectionIsAsymmetric 关注是有方向的：A→B 不等于 B→A。
//
// 这是「不用 many2many」的根本原因：many2many 表达的是无序集合关系，
// 而关注必须区分方向。这个测试锁定该设计。
func TestFollowRepo_DirectionIsAsymmetric(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	bob := seedUser(t, db, "bob")

	repo := repositories.NewFollowRepository(db)

	// alice 关注 bob
	require.NoError(t, repo.Create(alice.ID, bob.ID))

	// alice→bob 存在
	ab, err := repo.Exists(alice.ID, bob.ID)
	require.NoError(t, err)
	assert.True(t, ab)

	// bob→alice 不存在（方向不同）
	ba, err := repo.Exists(bob.ID, alice.ID)
	require.NoError(t, err)
	assert.False(t, ba, "关注是有方向的：alice 关注 bob 不代表 bob 关注 alice")
}

// TestFollowRepo_MutualFollow 互相关注：两条独立记录。
func TestFollowRepo_MutualFollow(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	bob := seedUser(t, db, "bob")

	repo := repositories.NewFollowRepository(db)

	require.NoError(t, repo.Create(alice.ID, bob.ID))
	require.NoError(t, repo.Create(bob.ID, alice.ID))

	var count int64
	require.NoError(t, db.Model(&models.Follow{}).Count(&count).Error)
	assert.Equal(t, int64(2), count, "互相关注应产生两条独立记录")
}

// TestFollowRepo_DuplicateRejected 重复关注被唯一索引拒绝。
func TestFollowRepo_DuplicateRejected(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	bob := seedUser(t, db, "bob")

	repo := repositories.NewFollowRepository(db)

	require.NoError(t, repo.Create(alice.ID, bob.ID))

	err := repo.Create(alice.ID, bob.ID)
	assert.ErrorIs(t, err, repositories.ErrDuplicateKey)
}

// TestFollowRepo_Delete 取消关注（硬删除）。
func TestFollowRepo_Delete(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	bob := seedUser(t, db, "bob")

	repo := repositories.NewFollowRepository(db)

	require.NoError(t, repo.Create(alice.ID, bob.ID))
	require.NoError(t, repo.Delete(alice.ID, bob.ID))

	following, err := repo.Exists(alice.ID, bob.ID)
	require.NoError(t, err)
	assert.False(t, following)

	// 硬删除：行应真的不在了
	var count int64
	require.NoError(t, db.Unscoped().Model(&models.Follow{}).Count(&count).Error)
	assert.Equal(t, int64(0), count, "取消关注应硬删除")
}

// TestFollowRepo_DeleteNotExists 取消未关注的：返回 ErrNotFound。
func TestFollowRepo_DeleteNotExists(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	bob := seedUser(t, db, "bob")

	repo := repositories.NewFollowRepository(db)

	err := repo.Delete(alice.ID, bob.ID)
	assert.ErrorIs(t, err, repositories.ErrNotFound)
}

// TestFollowRepo_ListFollowing 查关注列表。
func TestFollowRepo_ListFollowing(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	bob := seedUser(t, db, "bob")
	carol := seedUser(t, db, "carol")

	repo := repositories.NewFollowRepository(db)

	require.NoError(t, repo.Create(alice.ID, bob.ID))
	require.NoError(t, repo.Create(alice.ID, carol.ID))

	rows, total, err := repo.ListFollowing(alice.ID, 0, 10)
	require.NoError(t, err)

	assert.Equal(t, int64(2), total)
	require.Len(t, rows, 2)

	// 应返回被关注者的用户名
	names := []string{rows[0].Username, rows[1].Username}
	assert.ElementsMatch(t, []string{"bob", "carol"}, names)
}

// TestFollowRepo_ListFollowers 查粉丝列表。
func TestFollowRepo_ListFollowers(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	bob := seedUser(t, db, "bob")
	carol := seedUser(t, db, "carol")

	repo := repositories.NewFollowRepository(db)

	// bob 和 carol 都关注 alice
	require.NoError(t, repo.Create(bob.ID, alice.ID))
	require.NoError(t, repo.Create(carol.ID, alice.ID))

	rows, total, err := repo.ListFollowers(alice.ID, 0, 10)
	require.NoError(t, err)

	assert.Equal(t, int64(2), total)
	require.Len(t, rows, 2)

	names := []string{rows[0].Username, rows[1].Username}
	assert.ElementsMatch(t, []string{"bob", "carol"}, names)
}

// TestFollowRepo_ListSymmetric 关注列表与粉丝列表的对称性。
//
// 同一个关系，从两个方向查应得到对应的结果：
//   - alice 的关注列表包含 bob
//   - bob 的粉丝列表包含 alice
func TestFollowRepo_ListSymmetric(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	bob := seedUser(t, db, "bob")

	repo := repositories.NewFollowRepository(db)
	require.NoError(t, repo.Create(alice.ID, bob.ID))

	// alice 关注的人 → 包含 bob
	following, _, err := repo.ListFollowing(alice.ID, 0, 10)
	require.NoError(t, err)
	require.Len(t, following, 1)
	assert.Equal(t, "bob", following[0].Username)

	// bob 的粉丝 → 包含 alice
	followers, _, err := repo.ListFollowers(bob.ID, 0, 10)
	require.NoError(t, err)
	require.Len(t, followers, 1)
	assert.Equal(t, "alice", followers[0].Username)

	// 反向：alice 的粉丝为空，bob 的关注为空
	followers, _, err = repo.ListFollowers(alice.ID, 0, 10)
	require.NoError(t, err)
	assert.Empty(t, followers)

	following, _, err = repo.ListFollowing(bob.ID, 0, 10)
	require.NoError(t, err)
	assert.Empty(t, following)
}

// TestFollowRepo_ListExcludesDeletedUsers 已软删除的用户不出现在列表。
func TestFollowRepo_ListExcludesDeletedUsers(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	bob := seedUser(t, db, "bob")

	repo := repositories.NewFollowRepository(db)
	require.NoError(t, repo.Create(alice.ID, bob.ID))

	// 软删除 bob
	require.NoError(t, db.Delete(&models.User{}, bob.ID).Error)

	rows, total, err := repo.ListFollowing(alice.ID, 0, 10)
	require.NoError(t, err)

	assert.Equal(t, int64(0), total, "已注销用户不应计入")
	assert.Empty(t, rows)

	// 但关注记录本身保留（用户恢复后关系自动恢复）
	var count int64
	require.NoError(t, db.Model(&models.Follow{}).Count(&count).Error)
	assert.Equal(t, int64(1), count, "关注记录应保留")
}

// TestFollowRepo_Counts 关注数与粉丝数统计。
func TestFollowRepo_Counts(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	bob := seedUser(t, db, "bob")
	carol := seedUser(t, db, "carol")

	repo := repositories.NewFollowRepository(db)

	// alice 关注 bob 和 carol
	require.NoError(t, repo.Create(alice.ID, bob.ID))
	require.NoError(t, repo.Create(alice.ID, carol.ID))
	// carol 关注 bob
	require.NoError(t, repo.Create(carol.ID, bob.ID))

	// alice 关注了 2 人
	followingCount, err := repo.CountFollowing(alice.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(2), followingCount)

	// alice 有 0 个粉丝
	followerCount, err := repo.CountFollowers(alice.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(0), followerCount)

	// bob 关注了 0 人，有 2 个粉丝
	followingCount, err = repo.CountFollowing(bob.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(0), followingCount)

	followerCount, err = repo.CountFollowers(bob.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(2), followerCount)
}

// TestFollowRepo_Pagination 分页。
func TestFollowRepo_Pagination(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewFollowRepository(db)

	// alice 关注 5 个人
	for i := 0; i < 5; i++ {
		user := seedUser(t, db, "user"+string(rune('a'+i)))
		require.NoError(t, repo.Create(alice.ID, user.ID))
	}

	page1, total, err := repo.ListFollowing(alice.ID, 0, 2)
	require.NoError(t, err)
	assert.Len(t, page1, 2)
	assert.Equal(t, int64(5), total, "total 是总数，不受分页影响")

	page2, _, err := repo.ListFollowing(alice.ID, 2, 2)
	require.NoError(t, err)
	assert.Len(t, page2, 2)

	assert.NotEqual(t, page1[0].UserID, page2[0].UserID, "分页结果不应重叠")
}
