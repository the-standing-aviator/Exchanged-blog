package dto

// 业务错误码。约定：
//   - 0 表示成功
//   - 前三位与 HTTP 状态码对齐，后两位区分同类错误的具体原因
//
// 这样客户端既能按 HTTP 状态做粗粒度处理，也能按 code 做精确分支。
const (
	CodeOK              = 0
	CodeBadRequest      = 40000 // 参数校验失败
	CodeUnauthorized    = 40100 // 未登录 / token 无效 / 凭证错误
	CodeForbidden       = 40300 // 已登录但无权操作
	CodeNotFound        = 40400 // 资源不存在
	CodeConflict        = 40900 // 资源冲突（如用户名已占用）
	CodePayloadTooLarge = 41300 // 请求体过大
	CodeTooManyRequests = 42900 // 请求过于频繁（触发限流）
	CodeInternal        = 50000 // 服务器内部错误
)
