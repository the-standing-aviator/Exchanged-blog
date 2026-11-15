package models

import "time"

type ExchangeRate struct {
	ID           uint      `gorm:"primaryKey" json:"_id"`
	FromCurrency string    `gorm:"type:varchar(8);not null;index" json:"fromCurrency" binding:"required"`
	ToCurrency   string    `gorm:"type:varchar(8);not null;index" json:"toCurrency" binding:"required"`
	Rate         float64   `json:"rate" binding:"required"`
	Date         time.Time `gorm:"index" json:"date"`
}
