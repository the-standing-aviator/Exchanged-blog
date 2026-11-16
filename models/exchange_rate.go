package models

import (
	"time"

	"github.com/shopspring/decimal"
)

// ExchangeRate 汇率记录。
//
// Rate 用 decimal 而非 float64：
//   - float64 是二进制浮点，无法精确表示 0.1 这类十进制小数
//     （0.1 + 0.2 == 0.30000000000000004），金额换算会累积误差。
//   - decimal.Decimal 内部用整数 + 指数表示，十进制运算精确。
//
// 必须显式声明 type:decimal(20,8)：
//   - 不声明的话 GORM 不知道建什么列（参考 troubleshooting #8 的 longtext 坑）。
//   - 20 位总长度、8 位小数，足够覆盖任何真实汇率（如 JPY 到 IRR 这种极端比值）。
//
// decimal.Decimal 已实现 driver.Valuer 与 sql.Scanner，
// GORM 可直接读写，无需自定义类型。
type ExchangeRate struct {
	ID uint `gorm:"primaryKey" json:"id"`
	// 联合唯一索引 (from_currency, to_currency, date)：
	//   1. 防重复——定时任务每小时拉一次，但外部数据每天只更新一次，
	//      同一天同一币种对只应有一条记录，由数据库原子裁决。
	//   2. 同时服务换算查询的 WHERE + ORDER BY（最左前缀 + 第三列有序）。
	FromCurrency string          `gorm:"type:varchar(8);not null;uniqueIndex:uk_pair_date,priority:1" json:"from_currency"`
	ToCurrency   string          `gorm:"type:varchar(8);not null;uniqueIndex:uk_pair_date,priority:2" json:"to_currency"`
	Rate         decimal.Decimal `gorm:"type:decimal(20,8);not null" json:"rate"`
	// Date 存储「汇率生效日」（截断到天，UTC），不是拉取时刻。
	// 这样同一币种对在同一天重复拉取会撞唯一索引，由数据库去重。
	Date time.Time `gorm:"not null;uniqueIndex:uk_pair_date,priority:3" json:"date"`
}
