package services_test

import (
	"exchangeapp/models"
	"exchangeapp/services"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestRedis 启动一个内存版 Redis（miniredis），返回客户端与关闭函数。
//
// 为什么用 miniredis 而不是真实 Redis：
//   - 单元测试不应依赖外部服务，CI 里无需起容器；
//   - 每个测试独立实例，天然隔离，不会互相污染；
//   - 可以断言「某个 key 是否存在」，精确验证缓存失效行为。
//
// 为什么不用 mock 替换 *redis.Client：
//   - likeService 的字段类型是具体的 *redis.Client，不是接口；
//   - 若要 mock 就得为 Redis 操作定义接口并改造 service，
//     为了测试而改生产代码是过度设计——miniredis 已经足够轻量。
func newTestRedis(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	t.Helper()

	mr, err := miniredis.Run()
	require.NoError(t, err, "启动 miniredis 失败")

	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	t.Cleanup(func() {
		_ = client.Close()
		mr.Close()
	})

	return client, mr
}

// likeFixture 预置「alice 存在 + 一篇文章」的场景。
func likeFixture(t *testing.T) (*mockLikeRepo, *mockUserRepo, *mockArticleRepo, *redis.Client, *miniredis.Miniredis, uint) {
	t.Helper()

	userRepo := newMockUserRepo()
	userRepo.seed(1, "alice")
	userRepo.seed(2, "bob")

	likeRepo := newMockLikeRepo()
	// 文章 100 的作者是 alice（id=1），供点赞通知逻辑查找作者。
	// 注意：ID 是 gorm.Model 内嵌字段，struct literal 里不能用字段名初始化，
	// 需要先创建再赋值。
	articleRepo := newMockArticleRepo()
	article := &models.Article{UserID: 1, Title: "文章"}
	article.ID = 100
	articleRepo.seed(article)

	rdb, mr := newTestRedis(t)

	return likeRepo, userRepo, articleRepo, rdb, mr, 100 // articleID
}

// TestLike_FirstTime 首次点赞：应返回 liked=true、计数为 1。
func TestLike_FirstTime(t *testing.T) {
	likeRepo, userRepo, articleRepo, rdb, _, articleID := likeFixture(t)
	svc := services.NewLikeService(likeRepo, userRepo, articleRepo, rdb, &mockNotifier{})

	resp, err := svc.Like("alice", articleID)

	require.NoError(t, err)
	assert.True(t, resp.Liked)
	assert.Equal(t, int64(1), resp.Likes)
	assert.Equal(t, 1, likeRepo.createCalls)
}

// TestLike_Idempotent 重复点赞：应幂等成功，计数不变。
//
// 这是幂等设计的核心验证：用户双击、网络重试时结果必须一致。
func TestLike_Idempotent(t *testing.T) {
	likeRepo, userRepo, articleRepo, rdb, _, articleID := likeFixture(t)
	svc := services.NewLikeService(likeRepo, userRepo, articleRepo, rdb, &mockNotifier{})

	first, err := svc.Like("alice", articleID)
	require.NoError(t, err)

	second, err := svc.Like("alice", articleID)
	require.NoError(t, err, "重复点赞不应报错")

	assert.True(t, second.Liked)
	assert.Equal(t, first.Likes, second.Likes, "重复点赞不应增加计数")
	assert.Equal(t, int64(1), second.Likes)
}

// TestLike_TwoUsers 两个用户各赞一次：计数应为 2。
func TestLike_TwoUsers(t *testing.T) {
	likeRepo, userRepo, articleRepo, rdb, _, articleID := likeFixture(t)
	svc := services.NewLikeService(likeRepo, userRepo, articleRepo, rdb, &mockNotifier{})

	_, err := svc.Like("alice", articleID)
	require.NoError(t, err)

	resp, err := svc.Like("bob", articleID)
	require.NoError(t, err)
	assert.Equal(t, int64(2), resp.Likes)
}

// TestLike_InvalidatesCache 点赞后应删除缓存键（Cache-Aside 失效模式）。
//
// 关键断言：key 必须被「删除」而不是「更新为新值」。
// 更新在并发下会导致缓存永久停在旧值，删除则无顺序问题。
func TestLike_InvalidatesCache(t *testing.T) {
	likeRepo, userRepo, articleRepo, rdb, mr, articleID := likeFixture(t)
	svc := services.NewLikeService(likeRepo, userRepo, articleRepo, rdb, &mockNotifier{})

	// 先预置一个缓存键，模拟「之前查过」
	cacheKey := "article:like_count:100"
	require.NoError(t, mr.Set(cacheKey, "99"), "预置缓存失败")
	require.True(t, mr.Exists(cacheKey), "前置条件：缓存键应存在")

	_, err := svc.Like("alice", articleID)
	require.NoError(t, err)

	// 点赞成功后缓存被删除，下次读会从数据库重建
	// 注意：随后 getCount 会重新回填缓存，所以这里断言的是「曾经被删过」的效果——
	// 值应该变成新的正确值，而不是旧的 99
	val, err := mr.Get(cacheKey)
	if err == nil {
		assert.NotEqual(t, "99", val, "缓存不应保留旧值")
		assert.Equal(t, "1", val, "缓存应回填为最新计数")
	}
}

// TestUnlike_Idempotent 取消点赞的幂等性。
func TestUnlike_Idempotent(t *testing.T) {
	likeRepo, userRepo, articleRepo, rdb, _, articleID := likeFixture(t)
	svc := services.NewLikeService(likeRepo, userRepo, articleRepo, rdb, &mockNotifier{})

	_, err := svc.Like("alice", articleID)
	require.NoError(t, err)

	first, err := svc.Unlike("alice", articleID)
	require.NoError(t, err)
	assert.False(t, first.Liked)
	assert.Equal(t, int64(0), first.Likes)

	second, err := svc.Unlike("alice", articleID)
	require.NoError(t, err, "重复取消不应报错")
	assert.False(t, second.Liked)
	assert.Equal(t, int64(0), second.Likes, "重复取消不应让计数变负")
}

// TestUnlike_NeverLiked 取消一个从未点过的赞：幂等成功。
func TestUnlike_NeverLiked(t *testing.T) {
	likeRepo, userRepo, articleRepo, rdb, _, articleID := likeFixture(t)
	svc := services.NewLikeService(likeRepo, userRepo, articleRepo, rdb, &mockNotifier{})

	resp, err := svc.Unlike("alice", articleID)

	require.NoError(t, err, "未点赞时取消应幂等成功")
	assert.False(t, resp.Liked)
}

// TestLike_UserNotFound token 有效但用户已不存在。
func TestLike_UserNotFound(t *testing.T) {
	likeRepo, userRepo, articleRepo, rdb, _, articleID := likeFixture(t)
	svc := services.NewLikeService(likeRepo, userRepo, articleRepo, rdb, &mockNotifier{})

	resp, err := svc.Like("ghost", articleID)

	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Zero(t, likeRepo.createCalls, "用户不存在时不应写库")
}

// TestGetStatus 查询点赞状态。
func TestGetStatus(t *testing.T) {
	likeRepo, userRepo, articleRepo, rdb, _, articleID := likeFixture(t)
	svc := services.NewLikeService(likeRepo, userRepo, articleRepo, rdb, &mockNotifier{})

	// 未点赞
	status, err := svc.GetStatus("alice", articleID)
	require.NoError(t, err)
	assert.False(t, status.Liked)
	assert.Equal(t, int64(0), status.Likes)

	// 点赞后再查
	_, err = svc.Like("alice", articleID)
	require.NoError(t, err)

	status, err = svc.GetStatus("alice", articleID)
	require.NoError(t, err)
	assert.True(t, status.Liked)
	assert.Equal(t, int64(1), status.Likes)
}

// TestLike_CacheHit 缓存命中时不查数据库。
//
// 这是缓存的根本目的：减少数据库压力。如果命中缓存还查库，缓存就白做了。
func TestLike_CacheHit(t *testing.T) {
	likeRepo, userRepo, articleRepo, rdb, mr, articleID := likeFixture(t)
	svc := services.NewLikeService(likeRepo, userRepo, articleRepo, rdb, &mockNotifier{})

	// 先点赞一次，让缓存被回填
	_, err := svc.Like("alice", articleID)
	require.NoError(t, err)

	cacheKey := "article:like_count:100"
	require.True(t, mr.Exists(cacheKey), "前置条件：缓存应已回填")

	// 记录当前调用次数
	beforeCalls := likeRepo.getCountCalls

	// 再查状态：这次应该命中缓存，不再调 repo.GetCount
	status, err := svc.GetStatus("bob", articleID)
	require.NoError(t, err)

	assert.Equal(t, beforeCalls, likeRepo.getCountCalls,
		"缓存命中时不应再查数据库")
	assert.Equal(t, int64(1), status.Likes)
}

// TestLike_RedisDownDegrades Redis 故障时降级读数据库，功能仍可用。
//
// 这是「缓存是加速层不是必需层」的直接验证。
func TestLike_RedisDownDegrades(t *testing.T) {
	likeRepo, userRepo, articleRepo, rdb, mr, articleID := likeFixture(t)
	svc := services.NewLikeService(likeRepo, userRepo, articleRepo, rdb, &mockNotifier{})

	// 先点赞一次，让数据落库
	_, err := svc.Like("alice", articleID)
	require.NoError(t, err)

	// 关闭 Redis，模拟故障
	mr.Close()

	// 查询状态应该降级读库，仍然成功
	status, err := svc.GetStatus("alice", articleID)

	require.NoError(t, err, "Redis 故障时应降级读库，而非报错")
	assert.True(t, status.Liked)
	assert.Equal(t, int64(1), status.Likes)
}
