package services

import (
	"errors"
	"exchangeapp/dto"
	"exchangeapp/models"
	"exchangeapp/repositories"
	"exchangeapp/utils"
)

// 业务错误：service 层只表达「业务上出了什么问题」，不关心 HTTP 状态码。
var (
	ErrUserExists         = errors.New("username already exists")
	ErrInvalidCredentials = errors.New("invalid credentials")
)

// AuthService 认证业务接口。
type AuthService interface {
	Register(req dto.RegisterRequest) (*dto.AuthResponse, error)
	Login(req dto.LoginRequest) (*dto.AuthResponse, error)
}

type authService struct {
	userRepo   repositories.UserRepository
	jwtSecret  string
	jwtExpires int
}

// NewAuthService 通过依赖注入接收仓库与 JWT 配置。
func NewAuthService(userRepo repositories.UserRepository, jwtSecret string, jwtExpires int) AuthService {
	return &authService{
		userRepo:   userRepo,
		jwtSecret:  jwtSecret,
		jwtExpires: jwtExpires,
	}
}

func (s *authService) Register(req dto.RegisterRequest) (*dto.AuthResponse, error) {
	// 1. 用户名查重：已存在则返回业务错误
	if _, err := s.userRepo.FindByUsername(req.Username); err == nil {
		return nil, ErrUserExists
	}

	// 2. 密码哈希，绝不存明文
	hashed, err := utils.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}

	user := &models.User{
		Username: req.Username,
		Password: hashed,
	}
	// 唯一索引兜底：并发下两个请求可能都通过上面的查重，此时由数据库裁决。
	if err := s.userRepo.Create(user); err != nil {
		if errors.Is(err, repositories.ErrDuplicateKey) {
			return nil, ErrUserExists
		}
		return nil, err
	}

	// 3. 注册成功直接签发 token，省去二次登录
	token, err := utils.GenerateJWT(user.Username, s.jwtSecret, s.jwtExpires)
	if err != nil {
		return nil, err
	}
	return &dto.AuthResponse{Token: token}, nil
}

func (s *authService) Login(req dto.LoginRequest) (*dto.AuthResponse, error) {
	user, err := s.userRepo.FindByUsername(req.Username)
	if err != nil {
		// 用户不存在与密码错误返回同一错误，防止用户名枚举
		return nil, ErrInvalidCredentials
	}

	if !utils.CheckPassword(req.Password, user.Password) {
		return nil, ErrInvalidCredentials
	}

	token, err := utils.GenerateJWT(user.Username, s.jwtSecret, s.jwtExpires)
	if err != nil {
		return nil, err
	}
	return &dto.AuthResponse{Token: token}, nil
}
