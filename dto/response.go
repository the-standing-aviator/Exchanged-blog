package dto

// Response 是全站统一的响应结构。
// code=0 表示成功；非 0 表示业务错误码。data 仅在成功时携带数据。
type Response struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// OK 构造成功响应。
func OK(data interface{}) Response {
	return Response{Code: 0, Message: "success", Data: data}
}

// Fail 构造失败响应，code 为业务错误码。
func Fail(code int, message string) Response {
	return Response{Code: code, Message: message}
}
