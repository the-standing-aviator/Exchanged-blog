package dto

// RegisterRequest 注册请求。binding 标签是 gin 内置的参数校验规则。
type RegisterRequest struct {
	Username string `json:"username" binding:"required,min=3,max=32" example:"alice"`
	// 密码下限从 6 提到 8：公网服务 6 位密码在 GPU 面前几秒就能爆破。
	// 上限 64 是因为 bcrypt 只处理前 72 字节，超过部分被忽略——
	// 限制长度既避免误解，也防止超长输入拖慢哈希计算。
	Password string `json:"password" binding:"required,min=8,max=64" example:"secret123456"`
}

// LoginRequest 登录请求。
type LoginRequest struct {
	Username string `json:"username" binding:"required" example:"alice"`
	Password string `json:"password" binding:"required" example:"secret123"`
}

// AuthResponse 注册/登录成功后的响应数据。
type AuthResponse struct {
	Token string `json:"token" example:"Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."`
}
