package dto

import "time"

// CreateExchangeRateRequest 录入汇率请求。
//
// 用独立 DTO 而非直接绑定 model：直接绑定 models.ExchangeRate 会让客户端
// 能设置 ID、Date 等所有字段（mass assignment）。例如传 {"id": 999}
// 就能指定主键，传 {"date": "1970-01-01"} 就能伪造时间。
// DTO 只暴露允许写入的字段，从结构上杜绝。
type CreateExchangeRateRequest struct {
	// 货币码用 ISO 4217 标准，长度 3（如 USD、CNY）。
	// binding 限定 3 位，避免 "US"、"USDD" 这类脏数据。
	FromCurrency string `json:"from_currency" binding:"required,len=3"`
	ToCurrency   string `json:"to_currency" binding:"required,len=3"`
	// Rate 用 string 接收：JSON 数字在解析时可能已经丢失精度
	// （encoding/json 默认把数字解析为 float64）。
	// 用字符串传给 decimal 解析才能保证精确。
	Rate string `json:"rate" binding:"required"`
}

// ExchangeRateResponse 汇率记录响应。
type ExchangeRateResponse struct {
	ID           uint      `json:"id"`
	FromCurrency string    `json:"from_currency"`
	ToCurrency   string    `json:"to_currency"`
	Rate         string    `json:"rate"` // 字符串形式，避免 JSON 数字精度丢失
	Date         time.Time `json:"date"`
}

// ExchangeRateListQuery 汇率列表查询参数。
type ExchangeRateListQuery struct {
	Page         int    `form:"page" binding:"min=0"`
	PageSize     int    `form:"page_size" binding:"min=0"`
	FromCurrency string `form:"from"` // 可选：按源币种筛选
	ToCurrency   string `form:"to"`   // 可选：按目标币种筛选
}

// ExchangeRateListResponse 汇率列表。
type ExchangeRateListResponse struct {
	List     []ExchangeRateResponse `json:"list"`
	Total    int64                  `json:"total"`
	Page     int                    `json:"page"`
	PageSize int                    `json:"page_size"`
}

// ConvertQuery 货币换算查询参数。
type ConvertQuery struct {
	FromCurrency string `form:"from" binding:"required,len=3"`
	ToCurrency   string `form:"to" binding:"required,len=3"`
	// Amount 同样用 string 接收以保精度。
	Amount string `form:"amount" binding:"required"`
}

// ConvertResponse 换算结果。
type ConvertResponse struct {
	FromCurrency string    `json:"from_currency"`
	ToCurrency   string    `json:"to_currency"`
	Amount       string    `json:"amount"`
	Rate         string    `json:"rate"`
	Result       string    `json:"result"`
	RateDate     time.Time `json:"rate_date"` // 所用汇率的录入时间
}
