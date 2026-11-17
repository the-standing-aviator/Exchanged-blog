package services_test

import (
	"errors"
	"exchangeapp/dto"
	"exchangeapp/services"
	"exchangeapp/utils"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testJWTSecret  = "test-secret-for-unit-tests"
	testJWTExpires = 72
)

// newAuthService 构造被测对象。所有依赖都用 mock，测试不碰数据库。
func newAuthService(userRepo *mockUserRepo) services.AuthService {
	return services.NewAuthService(userRepo, testJWTSecret, testJWTExpires)
}

// TestRegister_Success 注册成功：应返回 token，且库中密码是哈希而非明文。
func TestRegister_Success(t *testing.T) {
	userRepo := newMockUserRepo()
	svc := newAuthService(userRepo)

	resp, err := svc.Register(dto.RegisterRequest{
		Username: "alice",
		Password: "secret123",
	})

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.NotEmpty(t, resp.Token, "注册成功应直接返回 token")
	assert.Contains(t, resp.Token, "Bearer ", "token 应带 Bearer 前缀")

	// 关键断言：库里存的必须是哈希，绝不能是明文
	stored, err := userRepo.FindByUsername("alice")
	require.NoError(t, err)
	assert.NotEqual(t, "secret123", stored.Password, "密码不能以明文存储")
	assert.True(t, utils.CheckPassword("secret123", stored.Password), "哈希应能被原始密码校验通过")
}

// TestRegister_DuplicateUsername 用户名已存在：应返回 ErrUserExists。
func TestRegister_DuplicateUsername(t *testing.T) {
	userRepo := newMockUserRepo()
	userRepo.seed(1, "alice")
	svc := newAuthService(userRepo)

	resp, err := svc.Register(dto.RegisterRequest{
		Username: "alice",
		Password: "secret123",
	})

	assert.Nil(t, resp)
	assert.ErrorIs(t, err, services.ErrUserExists)
	// 查重阶段就应拦截，不应走到 Create
	assert.Zero(t, userRepo.createCalls, "重复用户名应在查重阶段拦截，不写库")
}

// TestRegister_DuplicateKeyFromDB 并发场景：查重通过但插入时撞唯一索引。
//
// 这是两层防御的第二层。模拟方式：让 FindByUsername 查不到（用户不存在），
// 但 Create 返回重复键——对应真实世界中「两个请求同时通过查重」的竞态。
func TestRegister_DuplicateKeyFromDB(t *testing.T) {
	userRepo := newMockUserRepo()
	userRepo.forceDuplicateOnCreate = true
	svc := newAuthService(userRepo)

	resp, err := svc.Register(dto.RegisterRequest{
		Username: "alice",
		Password: "secret123",
	})

	assert.Nil(t, resp)
	assert.ErrorIs(t, err, services.ErrUserExists,
		"唯一索引冲突应翻译为 ErrUserExists，而非暴露数据库错误")
	assert.Equal(t, 1, userRepo.createCalls, "查重通过后应尝试写库一次")
}

// TestLogin_Success 登录成功。
func TestLogin_Success(t *testing.T) {
	userRepo := newMockUserRepo()
	svc := newAuthService(userRepo)

	// 先注册，再登录
	_, err := svc.Register(dto.RegisterRequest{Username: "alice", Password: "secret123"})
	require.NoError(t, err)

	resp, err := svc.Login(dto.LoginRequest{Username: "alice", Password: "secret123"})

	require.NoError(t, err)
	assert.NotEmpty(t, resp.Token)
}

// TestLogin_UserNotFound 用户不存在：应返回 ErrInvalidCredentials（不是 ErrNotFound）。
//
// 这是防用户名枚举：攻击者无法通过错误信息区分「用户不存在」和「密码错误」。
func TestLogin_UserNotFound(t *testing.T) {
	userRepo := newMockUserRepo()
	svc := newAuthService(userRepo)

	resp, err := svc.Login(dto.LoginRequest{Username: "nobody", Password: "whatever"})

	assert.Nil(t, resp)
	assert.ErrorIs(t, err, services.ErrInvalidCredentials)
	assert.False(t, errors.Is(err, services.ErrUserExists), "不应泄露用户是否存在")
}

// TestLogin_WrongPassword 密码错误：应与「用户不存在」返回同一个错误。
func TestLogin_WrongPassword(t *testing.T) {
	userRepo := newMockUserRepo()
	svc := newAuthService(userRepo)

	_, err := svc.Register(dto.RegisterRequest{Username: "alice", Password: "secret123"})
	require.NoError(t, err)

	resp, err := svc.Login(dto.LoginRequest{Username: "alice", Password: "wrongpass"})

	assert.Nil(t, resp)
	assert.ErrorIs(t, err, services.ErrInvalidCredentials)
}

// TestLogin_SameErrorForBothCases 显式断言两种失败返回同一个错误。
//
// 单独写这个测试是为了让「防用户名枚举」这个安全要求有可执行的保证：
// 如果将来有人把某一种情况改成返回不同的错误，这个测试会失败。
func TestLogin_SameErrorForBothCases(t *testing.T) {
	userRepo := newMockUserRepo()
	svc := newAuthService(userRepo)

	_, err := svc.Register(dto.RegisterRequest{Username: "alice", Password: "secret123"})
	require.NoError(t, err)

	_, errUserNotFound := svc.Login(dto.LoginRequest{Username: "nobody", Password: "secret123"})
	_, errWrongPassword := svc.Login(dto.LoginRequest{Username: "alice", Password: "wrong"})

	assert.Equal(t, errUserNotFound, errWrongPassword,
		"用户不存在与密码错误必须返回同一错误，否则可用于枚举用户名")
}
