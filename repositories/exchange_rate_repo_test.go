package repositories_test

import (
	"exchangeapp/dto"
	"exchangeapp/models"
	"exchangeapp/repositories"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestExchangeRateRepo_DecimalPrecision DECIMAL 精度：存入与读出必须完全一致。
//
// 这是本项目选择 DECIMAL 而非 DOUBLE 的核心验证。
// 用 DOUBLE 的话，0.1 这类值会变成 0.1000000000000000055511151231257827...
func TestExchangeRateRepo_DecimalPrecision(t *testing.T) {
	db := setupTestDB(t)
	repo := repositories.NewExchangeRateRepository(db)

	tests := []struct {
		name string
		rate string
	}{
		{"常见汇率", "6.6719"},
		{"多位小数", "0.00012345"},
		{"整数", "7"},
		{"精确的 0.1", "0.1"},
		{"精确的 0.2", "0.2"},
		{"经典精度陷阱", "0.3"},
		{"大数", "1234567.12345678"},
		{"最小正数", "0.00000001"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := decimal.RequireFromString(tt.rate)

			require.NoError(t, repo.Create(&models.ExchangeRate{
				FromCurrency: "USD",
				ToCurrency:   "CNY",
				Rate:         want,
				Date:         time.Now(),
			}))

			got, err := repo.FindLatest("USD", "CNY")
			require.NoError(t, err)

			assert.True(t, got.Rate.Equal(want),
				"读出的汇率 %s 应与存入的 %s 完全相等（无浮点误差）",
				got.Rate.String(), want.String())

			// 注意不要用字符串比较：DECIMAL 会规范化尾随零
			// （"160.0" 存进去读出来是 "160"），数值相等才是正确性标准
		})
	}
}

// TestExchangeRateRepo_FindLatest 应返回最新一条记录。
func TestExchangeRateRepo_FindLatest(t *testing.T) {
	db := setupTestDB(t)
	repo := repositories.NewExchangeRateRepository(db)

	// 插入三条历史记录，时间递增
	for i, rate := range []string{"6.5", "6.7", "6.9"} {
		require.NoError(t, repo.Create(&models.ExchangeRate{
			FromCurrency: "USD",
			ToCurrency:   "CNY",
			Rate:         decimal.RequireFromString(rate),
			Date:         time.Now().Add(time.Duration(i) * time.Hour),
		}))
	}

	latest, err := repo.FindLatest("USD", "CNY")
	require.NoError(t, err)

	assert.Equal(t, "6.9", latest.Rate.String(), "应返回时间最晚的那条")
}

// TestExchangeRateRepo_FindLatest_NotFound 币种对不存在。
func TestExchangeRateRepo_FindLatest_NotFound(t *testing.T) {
	db := setupTestDB(t)
	repo := repositories.NewExchangeRateRepository(db)

	_, err := repo.FindLatest("USD", "XYZ")
	assert.ErrorIs(t, err, repositories.ErrNotFound)
}

// TestExchangeRateRepo_FindLatest_DifferentPairs 不同币种对互不干扰。
func TestExchangeRateRepo_FindLatest_DifferentPairs(t *testing.T) {
	db := setupTestDB(t)
	repo := repositories.NewExchangeRateRepository(db)

	pairs := []struct {
		from, to, rate string
	}{
		{"USD", "CNY", "6.6719"},
		{"USD", "JPY", "160.0"},
		{"EUR", "CNY", "7.8"},
	}

	for _, p := range pairs {
		require.NoError(t, repo.Create(&models.ExchangeRate{
			FromCurrency: p.from,
			ToCurrency:   p.to,
			Rate:         decimal.RequireFromString(p.rate),
			Date:         time.Now(),
		}))
	}

	for _, p := range pairs {
		rate, err := repo.FindLatest(p.from, p.to)
		require.NoError(t, err, "应能查到 %s→%s", p.from, p.to)
		// 用 Equal 而非字符串比较：DECIMAL 会规范化尾随零
		// （"160.0" 存进去，读出来是 "160"），数值相等即为正确
		assert.True(t, rate.Rate.Equal(decimal.RequireFromString(p.rate)),
			"%s→%s 的汇率应为 %s，实际 %s", p.from, p.to, p.rate, rate.Rate.String())
	}
}

// TestExchangeRateRepo_UniqueIndexRejectsDuplicate 同币种对同日期的记录被唯一索引拒绝。
//
// 这是定时任务去重的基础：每小时拉取一次，但外部数据每天只更新一次，
// 重复插入必须被数据库拒绝，否则一天会产生 696 条重复记录。
func TestExchangeRateRepo_UniqueIndexRejectsDuplicate(t *testing.T) {
	db := setupTestDB(t)
	repo := repositories.NewExchangeRateRepository(db)

	date := time.Date(2026, 11, 13, 0, 0, 0, 0, time.UTC)
	rate := &models.ExchangeRate{
		FromCurrency: "USD",
		ToCurrency:   "CNY",
		Rate:         decimal.RequireFromString("6.6719"),
		Date:         date,
	}

	require.NoError(t, repo.Create(rate))

	// 同币种对、同日期，再插一次应失败
	err := repo.Create(&models.ExchangeRate{
		FromCurrency: "USD",
		ToCurrency:   "CNY",
		Rate:         decimal.RequireFromString("6.7"),
		Date:         date,
	})

	assert.Error(t, err, "同币种对同日期的重复记录应被唯一索引拒绝")

	var count int64
	require.NoError(t, db.Model(&models.ExchangeRate{}).Count(&count).Error)
	assert.Equal(t, int64(1), count, "库中应只有一条记录")
}

// TestExchangeRateRepo_UniqueIndexAllowsDifferentDate 不同日期的同币种对可以共存。
func TestExchangeRateRepo_UniqueIndexAllowsDifferentDate(t *testing.T) {
	db := setupTestDB(t)
	repo := repositories.NewExchangeRateRepository(db)

	day1 := time.Date(2026, 11, 13, 0, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC)

	require.NoError(t, repo.Create(&models.ExchangeRate{
		FromCurrency: "USD", ToCurrency: "CNY",
		Rate: decimal.RequireFromString("6.6719"), Date: day1,
	}))
	require.NoError(t, repo.Create(&models.ExchangeRate{
		FromCurrency: "USD", ToCurrency: "CNY",
		Rate: decimal.RequireFromString("6.7"), Date: day2,
	}))

	var count int64
	require.NoError(t, db.Model(&models.ExchangeRate{}).Count(&count).Error)
	assert.Equal(t, int64(2), count, "不同日期应能共存（历史记录）")

	// FindLatest 应返回较新的那条
	latest, err := repo.FindLatest("USD", "CNY")
	require.NoError(t, err)
	assert.Equal(t, "6.7", latest.Rate.String())
}

// TestExchangeRateRepo_List 列表查询与筛选。
func TestExchangeRateRepo_List(t *testing.T) {
	db := setupTestDB(t)
	repo := repositories.NewExchangeRateRepository(db)

	for _, p := range []struct{ from, to, rate string }{
		{"USD", "CNY", "6.6719"},
		{"USD", "JPY", "160.0"},
		{"EUR", "CNY", "7.8"},
	} {
		require.NoError(t, repo.Create(&models.ExchangeRate{
			FromCurrency: p.from, ToCurrency: p.to,
			Rate: decimal.RequireFromString(p.rate), Date: time.Now(),
		}))
	}

	// 不带筛选：全部
	all, total, err := repo.List(dto.ExchangeRateListQuery{}, 0, 10)
	require.NoError(t, err)
	assert.Len(t, all, 3)
	assert.Equal(t, int64(3), total)

	// 按 from 筛选
	usd, total, err := repo.List(dto.ExchangeRateListQuery{FromCurrency: "USD"}, 0, 10)
	require.NoError(t, err)
	assert.Len(t, usd, 2, "USD 开头的应有 2 条")
	assert.Equal(t, int64(2), total)

	// 按 to 筛选
	cny, total, err := repo.List(dto.ExchangeRateListQuery{ToCurrency: "CNY"}, 0, 10)
	require.NoError(t, err)
	assert.Len(t, cny, 2, "CNY 结尾的应有 2 条")
	assert.Equal(t, int64(2), total)

	// 同时筛选
	both, total, err := repo.List(dto.ExchangeRateListQuery{FromCurrency: "USD", ToCurrency: "CNY"}, 0, 10)
	require.NoError(t, err)
	assert.Len(t, both, 1)
	assert.Equal(t, int64(1), total)
}

// TestExchangeRateRepo_List_OrderedByDateDesc 列表按日期倒序。
func TestExchangeRateRepo_List_OrderedByDateDesc(t *testing.T) {
	db := setupTestDB(t)
	repo := repositories.NewExchangeRateRepository(db)

	for i, rate := range []string{"6.5", "6.7", "6.9"} {
		require.NoError(t, repo.Create(&models.ExchangeRate{
			FromCurrency: "USD", ToCurrency: "CNY",
			Rate: decimal.RequireFromString(rate),
			Date: time.Now().Add(time.Duration(i) * time.Hour),
		}))
	}

	rates, _, err := repo.List(dto.ExchangeRateListQuery{}, 0, 10)
	require.NoError(t, err)
	require.Len(t, rates, 3)

	assert.Equal(t, "6.9", rates[0].Rate.String(), "最新的应排第一")
	assert.Equal(t, "6.5", rates[2].Rate.String(), "最旧的应排最后")
}

// TestExchangeRateRepo_List_Pagination 分页。
func TestExchangeRateRepo_List_Pagination(t *testing.T) {
	db := setupTestDB(t)
	repo := repositories.NewExchangeRateRepository(db)

	for i := 0; i < 5; i++ {
		require.NoError(t, repo.Create(&models.ExchangeRate{
			FromCurrency: "USD", ToCurrency: "CNY",
			Rate: decimal.NewFromInt(int64(6 + i)),
			Date: time.Now().Add(time.Duration(i) * time.Hour),
		}))
	}

	page1, total, err := repo.List(dto.ExchangeRateListQuery{}, 0, 2)
	require.NoError(t, err)
	assert.Len(t, page1, 2)
	assert.Equal(t, int64(5), total, "total 是总数，不受分页影响")

	page2, _, err := repo.List(dto.ExchangeRateListQuery{}, 2, 2)
	require.NoError(t, err)
	assert.Len(t, page2, 2)

	assert.NotEqual(t, page1[0].ID, page2[0].ID, "分页结果不应重叠")
}

// TestExchangeRateRepo_LargeValueStorage 大数存储不溢出。
//
// 验证 DECIMAL(20,8) 的容量：总长 20 位、小数 8 位，
// 整数部分最多 12 位（约 9999 亿）。
func TestExchangeRateRepo_LargeValueStorage(t *testing.T) {
	db := setupTestDB(t)
	repo := repositories.NewExchangeRateRepository(db)

	// 12 位整数 + 8 位小数 = 20 位，正好是 DECIMAL(20,8) 的上限
	large := decimal.RequireFromString("999999999999.99999999")

	require.NoError(t, repo.Create(&models.ExchangeRate{
		FromCurrency: "USD", ToCurrency: "XYZ",
		Rate: large, Date: time.Now(),
	}))

	got, err := repo.FindLatest("USD", "XYZ")
	require.NoError(t, err)
	assert.True(t, got.Rate.Equal(large), "DECIMAL(20,8) 应能存储 12 位整数部分")
}
