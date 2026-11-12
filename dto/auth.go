package dto

// RegisterRequest 注册请求。binding 标签是 gin 内置的参数校验规则。
type RegisterRequest struct {
	Username string `json:"username" binding:"required,min=3,max=32"`
	Password string `json:"password" binding:"required,min=6,max=64"`
}

// LoginRequest 登录请求。
type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// AuthResponse 注册/登录成功后的响应数据。
type AuthResponse struct {
	Token string `json:"token"`
}
