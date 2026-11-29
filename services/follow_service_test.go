package services_test

import (
	"exchangeapp/dto"
	"exchangeapp/services"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// followFixture 预置两个用户：alice(1) 与 bob(2)。
func followFixture(t *testing.T) (*mockFollowRepo, *mockUserRepo) {
	t.Helper()

	userRepo := newMockUserRepo()
	userRepo.seed(1, "alice")
	userRepo.seed(2, "bob")

	return newMockFollowRepo(), userRepo
}

func newFollowService(followRepo *mockFollowRepo, userRepo *mockUserRepo) services.FollowService {
	return services.NewFollowService(followRepo, userRepo, &mockNotifier{})
}

// TestFollow_Success 关注成功。
func TestFollow_Success(t *testing.T) {
	followRepo, userRepo := followFixture(t)
	svc := newFollowService(followRepo, userRepo)

	resp, err := svc.Follow("alice", 2)

	require.NoError(t, err)
	assert.True(t, resp.Following)
}

// TestFollow_CannotFollowSelf 不能关注自己。
//
// 这是数据完整性规则：不校验的话用户可以给自己刷粉丝数。
// 前端禁用按钮只是体验优化，客户端可以绕过一切前端校验。
func TestFollow_CannotFollowSelf(t *testing.T) {
	followRepo, userRepo := followFixture(t)
	svc := newFollowService(followRepo, userRepo)

	resp, err := svc.Follow("alice", 1) // alice 的 ID 是 1

	assert.Nil(t, resp)
	assert.ErrorIs(t, err, services.ErrCannotFollowSelf)
	assert.Empty(t, followRepo.follows, "关注自己不应写库")
}

// TestFollow_UserNotFound 目标用户不存在。
func TestFollow_UserNotFound(t *testing.T) {
	followRepo, userRepo := followFixture(t)
	svc := newFollowService(followRepo, userRepo)

	resp, err := svc.Follow("alice", 9999)

	assert.Nil(t, resp)
	assert.ErrorIs(t, err, services.ErrUserNotFound)
	assert.Empty(t, followRepo.follows, "目标用户不存在时不应写库")
}

// TestFollow_Idempotent 重复关注：幂等成功。
func TestFollow_Idempotent(t *testing.T) {
	followRepo, userRepo := followFixture(t)
	svc := newFollowService(followRepo, userRepo)

	first, err := svc.Follow("alice", 2)
	require.NoError(t, err)

	second, err := svc.Follow("alice", 2)
	require.NoError(t, err, "重复关注不应报错")
	assert.True(t, second.Following)
	assert.Equal(t, first.Following, second.Following)
}

// TestUnfollow_Idempotent 取消关注的幂等性。
func TestUnfollow_Idempotent(t *testing.T) {
	followRepo, userRepo := followFixture(t)
	svc := newFollowService(followRepo, userRepo)

	_, err := svc.Follow("alice", 2)
	require.NoError(t, err)

	first, err := svc.Unfollow("alice", 2)
	require.NoError(t, err)
	assert.False(t, first.Following)

	second, err := svc.Unfollow("alice", 2)
	require.NoError(t, err, "重复取消不应报错")
	assert.False(t, second.Following)
}

// TestFollow_Mutual 互相关注：两条独立记录，不冲突。
//
// 这验证了自关联表的「方向性」：A→B 与 B→A 是两条不同记录，
// 不是同一条关系的两个方向。用 many2many 表达会误以为是对称关系。
func TestFollow_Mutual(t *testing.T) {
	followRepo, userRepo := followFixture(t)
	svc := newFollowService(followRepo, userRepo)

	_, err := svc.Follow("alice", 2)
	require.NoError(t, err)

	_, err = svc.Follow("bob", 1)
	require.NoError(t, err, "互相关注不应冲突")

	assert.Len(t, followRepo.follows, 2, "应产生两条独立的关注记录")
}

// TestListFollowing_UserNotFound 查不存在用户的关注列表：应 404 而非空列表。
//
// 空列表会让客户端无法区分「用户不存在」和「没关注任何人」。
func TestListFollowing_UserNotFound(t *testing.T) {
	followRepo, userRepo := followFixture(t)
	svc := newFollowService(followRepo, userRepo)

	resp, err := svc.ListFollowing(9999, dto.FollowListQuery{})

	assert.Nil(t, resp)
	assert.ErrorIs(t, err, services.ErrUserNotFound)
}

// TestListFollowers_UserNotFound 同上，粉丝列表。
func TestListFollowers_UserNotFound(t *testing.T) {
	followRepo, userRepo := followFixture(t)
	svc := newFollowService(followRepo, userRepo)

	resp, err := svc.ListFollowers(9999, dto.FollowListQuery{})

	assert.Nil(t, resp)
	assert.ErrorIs(t, err, services.ErrUserNotFound)
}

// TestProfile_LoggedIn 已登录查看他人主页：应返回 is_following。
func TestProfile_LoggedIn(t *testing.T) {
	followRepo, userRepo := followFixture(t)
	svc := newFollowService(followRepo, userRepo)

	_, err := svc.Follow("alice", 2)
	require.NoError(t, err)

	profile, err := svc.Profile(2, "alice")

	require.NoError(t, err)
	assert.Equal(t, "bob", profile.Username)
	assert.True(t, profile.IsFollowing, "alice 已关注 bob，应为 true")
}

// TestProfile_Anonymous 未登录查看主页：is_following 恒为 false，但仍可访问。
//
// 公开内容的访问不应因未登录而被拒——这是社交产品的基本要求。
func TestProfile_Anonymous(t *testing.T) {
	followRepo, userRepo := followFixture(t)
	svc := newFollowService(followRepo, userRepo)

	_, err := svc.Follow("alice", 2)
	require.NoError(t, err)

	// viewer 为空字符串表示未登录
	profile, err := svc.Profile(2, "")

	require.NoError(t, err, "未登录也应能查看主页")
	assert.Equal(t, "bob", profile.Username)
	assert.False(t, profile.IsFollowing, "未登录时 is_following 应为 false")
}

// TestProfile_UserNotFound 查看不存在用户的主页。
func TestProfile_UserNotFound(t *testing.T) {
	followRepo, userRepo := followFixture(t)
	svc := newFollowService(followRepo, userRepo)

	profile, err := svc.Profile(9999, "alice")

	assert.Nil(t, profile)
	assert.ErrorIs(t, err, services.ErrUserNotFound)
}

// TestProfile_ViewerDeleted viewer 已不存在时降级为「未关注」，不整体报错。
//
// viewer 来自已验证的 token，理论上一定存在。但如果用户刚被删除
// （token 还没过期），查不到不应让整个主页失败。
func TestProfile_ViewerDeleted(t *testing.T) {
	followRepo, userRepo := followFixture(t)
	svc := newFollowService(followRepo, userRepo)

	profile, err := svc.Profile(2, "ghost")

	require.NoError(t, err, "viewer 不存在时应降级，不应整体报错")
	assert.Equal(t, "bob", profile.Username)
	assert.False(t, profile.IsFollowing)
}
