package repositories

import (
	"errors"
	"exchangeapp/dto"
	"exchangeapp/models"

	"gorm.io/gorm"
)

// ExchangeRateRepository 汇率数据访问接口。
type ExchangeRateRepository interface {
	// Create 录入一条汇率。
	Create(rate *models.ExchangeRate) error
	// List 分页查询汇率，支持按币种对筛选，按时间倒序。
	List(query dto.ExchangeRateListQuery, offset, limit int) ([]models.ExchangeRate, int64, error)
	// FindLatest 查某币种对的最新一条汇率。不存在返回 ErrNotFound。
	FindLatest(from, to string) (*models.ExchangeRate, error)
}

type exchangeRateRepository struct {
	db *gorm.DB
}

func NewExchangeRateRepository(db *gorm.DB) ExchangeRateRepository {
	return &exchangeRateRepository{db: db}
}

func (r *exchangeRateRepository) Create(rate *models.ExchangeRate) error {
	return r.db.Create(rate).Error
}

// List 分页查询汇率。
// 币种筛选是可选条件——两个都传则精确匹配币种对，只传一个则按单个筛选。
func (r *exchangeRateRepository) List(query dto.ExchangeRateListQuery, offset, limit int) ([]models.ExchangeRate, int64, error) {
	var (
		rates []models.ExchangeRate
		total int64
	)

	db := r.db.Model(&models.ExchangeRate{})
	if query.FromCurrency != "" {
		db = db.Where("from_currency = ?", query.FromCurrency)
	}
	if query.ToCurrency != "" {
		db = db.Where("to_currency = ?", query.ToCurrency)
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 按 date 倒序：最新汇率在前，符合用户预期
	if err := db.Order("date DESC").
		Offset(offset).
		Limit(limit).
		Find(&rates).Error; err != nil {
		return nil, 0, err
	}

	return rates, total, nil
}

// FindLatest 查某币种对的最新汇率。
//
// 走联合索引 idx_pair_date (from_currency, to_currency, date)：
// WHERE 前两列精确匹配 + ORDER BY 第三列 DESC，索引天然有序，
// 无需额外排序（EXPLAIN 显示 Using index）。
//
// 只查一条：Limit(1)。不要用 Find 再取第一个——那样会扫出所有历史记录。
func (r *exchangeRateRepository) FindLatest(from, to string) (*models.ExchangeRate, error) {
	var rate models.ExchangeRate
	if err := r.db.Where("from_currency = ? AND to_currency = ?", from, to).
		Order("date DESC").
		First(&rate).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &rate, nil
}
