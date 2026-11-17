package services_test

import (
	"exchangeapp/dto"
	"exchangeapp/models"
	"exchangeapp/services"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newRateService 构造被测对象，同时返回 miniredis 便于断言缓存状态。
func newRateService(t *testing.T) (services.ExchangeRateService, *mockRateRepo, *miniredis.Miniredis) {
	t.Helper()

	rateRepo := newMockRateRepo()
	rdb, mr := newTestRedis(t)

	return services.NewExchangeRateService(rateRepo, rdb), rateRepo, mr
}

// seedRate 预置一条汇率记录。
// 必须设置 Date：零值时间的 Unix() 是负数（公元 1 年），
// 会让缓存内容格式变成 "rate|-62135596800"，与真实数据不符。
func seedRate(repo *mockRateRepo, from, to, rate string) {
	r := decimal.RequireFromString(rate)
	repo.rates[rateKey(from, to)] = &models.ExchangeRate{
		FromCurrency: from,
		ToCurrency:   to,
		Rate:         r,
		Date:         time.Date(2026, 11, 13, 0, 0, 0, 0, time.UTC),
	}
}

// TestConvert_PrecisionIsExact 换算精度：结果必须精确，不能有浮点误差。
//
// 这是本文件最重要的测试。用 float64 实现的话，
// 100 * 6.6719 可能得到 667.1900000000001 这类结果。
func TestConvert_PrecisionIsExact(t *testing.T) {
	tests := []struct {
		name   string
		rate   string
		amount string
		want   string
	}{
		{"整数金额", "6.6719", "100", "667.19"},
		{"小数金额", "6.6719", "1.5", "10.01"},
		{"大额", "7.24", "1000000", "7240000"},
		{"高精度汇率", "0.00012345", "10000", "1.23"},
		{"结果需四舍五入", "1.005", "100", "100.5"},
		{"小数位进位", "3.333", "3", "10"},
		{"零金额", "6.6719", "0", "0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, rateRepo, _ := newRateService(t)
			seedRate(rateRepo, "USD", "CNY", tt.rate)

			resp, err := svc.Convert(dto.ConvertQuery{
				FromCurrency: "USD",
				ToCurrency:   "CNY",
				Amount:       tt.amount,
			})

			require.NoError(t, err)
			assert.Equal(t, tt.want, resp.Result,
				"换算结果必须精确到 2 位小数，不能有浮点误差")
		})
	}
}

// TestConvert_Float64WouldFail 对照测试：证明 float64 会出错，decimal 不会。
//
// 这不是在测生产代码，而是在文档化「为什么必须用 decimal」。
// 面试时可以直接引用这个对比。
func TestConvert_Float64WouldFail(t *testing.T) {
	// 注意：必须用变量而非字面量。
	// Go 的常量表达式在编译期用高精度计算，`0.1 + 0.2` 会被折叠成精确的 0.3，
	// 看不出问题；只有变量才会走运行时的 float64 运算。
	a, b := 0.1, 0.2
	floatResult := a + b
	assert.NotEqual(t, 0.3, floatResult, "float64 无法精确表示 0.1 + 0.2")
	assert.InDelta(t, 0.3, floatResult, 1e-15, "误差极小但确实存在")

	// decimal 不会
	decimalResult := decimal.RequireFromString("0.1").Add(decimal.RequireFromString("0.2"))
	assert.True(t, decimalResult.Equal(decimal.RequireFromString("0.3")),
		"decimal 能精确计算 0.1 + 0.2")
}

// TestConvert_SameCurrency 源目标币种相同：应报错。
func TestConvert_SameCurrency(t *testing.T) {
	svc, _, _ := newRateService(t)

	resp, err := svc.Convert(dto.ConvertQuery{
		FromCurrency: "USD",
		ToCurrency:   "USD",
		Amount:       "100",
	})

	assert.Nil(t, resp)
	assert.ErrorIs(t, err, services.ErrSameCurrency)
}

// TestConvert_RateNotFound 币种对不存在：应返回 ErrRateNotFound。
func TestConvert_RateNotFound(t *testing.T) {
	svc, _, _ := newRateService(t)

	resp, err := svc.Convert(dto.ConvertQuery{
		FromCurrency: "USD",
		ToCurrency:   "XYZ",
		Amount:       "100",
	})

	assert.Nil(t, resp)
	assert.ErrorIs(t, err, services.ErrRateNotFound)
}

// TestConvert_InvalidAmount 非法金额。
func TestConvert_InvalidAmount(t *testing.T) {
	tests := []struct {
		name   string
		amount string
	}{
		{"非数字", "abc"},
		{"空字符串", ""},
		{"负数", "-50"},
		{"多个小数点", "1.2.3"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, rateRepo, _ := newRateService(t)
			seedRate(rateRepo, "USD", "CNY", "6.6719")

			resp, err := svc.Convert(dto.ConvertQuery{
				FromCurrency: "USD",
				ToCurrency:   "CNY",
				Amount:       tt.amount,
			})

			assert.Nil(t, resp)
			assert.ErrorIs(t, err, services.ErrInvalidAmount)
		})
	}
}

// TestConvert_CurrencyNormalization 币种码大小写与空白应被归一化。
func TestConvert_CurrencyNormalization(t *testing.T) {
	svc, rateRepo, _ := newRateService(t)
	seedRate(rateRepo, "USD", "CNY", "6.6719")

	resp, err := svc.Convert(dto.ConvertQuery{
		FromCurrency: " usd ",
		ToCurrency:   "cny",
		Amount:       "100",
	})

	require.NoError(t, err, "币种码应归一化为大写并去空白")
	assert.Equal(t, "USD", resp.FromCurrency)
	assert.Equal(t, "CNY", resp.ToCurrency)
}

// TestCreateRate_InvalidRate 非法汇率。
func TestCreateRate_InvalidRate(t *testing.T) {
	tests := []struct {
		name string
		rate string
	}{
		{"非数字", "abc"},
		{"负数", "-7.24"},
		{"零", "0"},
		{"空字符串", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _, _ := newRateService(t)

			resp, err := svc.Create(dto.CreateExchangeRateRequest{
				FromCurrency: "USD",
				ToCurrency:   "CNY",
				Rate:         tt.rate,
			})

			assert.Nil(t, resp)
			assert.ErrorIs(t, err, services.ErrInvalidRate)
		})
	}
}

// TestCreateRate_SameCurrency 录入时源目标币种相同：应报错。
func TestCreateRate_SameCurrency(t *testing.T) {
	svc, _, _ := newRateService(t)

	resp, err := svc.Create(dto.CreateExchangeRateRequest{
		FromCurrency: "USD",
		ToCurrency:   "usd", // 归一化后相同
		Rate:         "7.24",
	})

	assert.Nil(t, resp)
	assert.ErrorIs(t, err, services.ErrSameCurrency)
}

// TestCreateRate_Success 录入成功，汇率字符串应被精确保存。
func TestCreateRate_Success(t *testing.T) {
	svc, rateRepo, _ := newRateService(t)

	resp, err := svc.Create(dto.CreateExchangeRateRequest{
		FromCurrency: "usd",
		ToCurrency:   "cny",
		Rate:         "6.67190000",
	})

	require.NoError(t, err)
	assert.Equal(t, "USD", resp.FromCurrency, "币种码应归一化为大写")
	assert.Equal(t, "6.6719", resp.Rate, "末尾的零应被 decimal 规范化")

	// 确认写入了 repo
	stored, err := rateRepo.FindLatest("USD", "CNY")
	require.NoError(t, err)
	assert.True(t, stored.Rate.Equal(decimal.RequireFromString("6.6719")))
}

// TestConvert_CacheHit 缓存命中时不查数据库。
func TestConvert_CacheHit(t *testing.T) {
	svc, rateRepo, h := newRateService(t)
	seedRate(rateRepo, "USD", "CNY", "6.6719")

	// 第一次换算：回源数据库并回填缓存
	_, err := svc.Convert(dto.ConvertQuery{FromCurrency: "USD", ToCurrency: "CNY", Amount: "100"})
	require.NoError(t, err)

	cacheKey := "exchange:rate:USD:CNY"
	require.True(t, h.Exists(cacheKey), "前置条件：缓存应已回填")

	// 从 repo 中删掉数据，如果还查库就会失败
	delete(rateRepo.rates, rateKey("USD", "CNY"))

	// 第二次换算应命中缓存，即使数据库里已经没有数据
	resp, err := svc.Convert(dto.ConvertQuery{FromCurrency: "USD", ToCurrency: "CNY", Amount: "100"})

	require.NoError(t, err, "缓存命中时不应依赖数据库")
	assert.Equal(t, "667.19", resp.Result)
}

// TestConvert_CacheValueFormat 缓存内容格式应为 "rate|unix_timestamp"。
//
// 复合格式的原因：换算响应需要返回 rate_date，只缓存数值的话
// 命中缓存后还得查库拿日期，缓存就失去意义了。
func TestConvert_CacheValueFormat(t *testing.T) {
	svc, rateRepo, h := newRateService(t)
	seedRate(rateRepo, "USD", "CNY", "6.6719")

	_, err := svc.Convert(dto.ConvertQuery{FromCurrency: "USD", ToCurrency: "CNY", Amount: "100"})
	require.NoError(t, err)

	val, err := h.Get("exchange:rate:USD:CNY")
	require.NoError(t, err)
	assert.Regexp(t, `^6\.6719\|\d+$`, val,
		"缓存格式应为 rate|unix_timestamp，用 | 分隔")
}

// TestConvert_NotFoundCached 不存在的币种对会被缓存（穿透防护）。
func TestConvert_NotFoundCached(t *testing.T) {
	svc, _, h := newRateService(t)

	_, err := svc.Convert(dto.ConvertQuery{FromCurrency: "USD", ToCurrency: "XYZ", Amount: "100"})
	require.ErrorIs(t, err, services.ErrRateNotFound)

	val, err := h.Get("exchange:rate:USD:XYZ")
	require.NoError(t, err, "不存在的币种对应被缓存，防止反复打库")
	assert.Equal(t, "NOT_FOUND", val)

	ttl := h.TTL("exchange:rate:USD:XYZ")
	assert.LessOrEqual(t, ttl.Seconds(), float64(60),
		"穿透标记的 TTL 应较短（60s）")
}

// TestConvert_RedisDownDegrades Redis 故障时降级读数据库。
func TestConvert_RedisDownDegrades(t *testing.T) {
	svc, rateRepo, h := newRateService(t)
	seedRate(rateRepo, "USD", "CNY", "6.6719")

	h.Close() // 模拟 Redis 故障

	resp, err := svc.Convert(dto.ConvertQuery{FromCurrency: "USD", ToCurrency: "CNY", Amount: "100"})

	require.NoError(t, err, "Redis 故障时应降级读库")
	assert.Equal(t, "667.19", resp.Result)
}

// TestList_Pagination 列表分页归一化。
func TestList_Pagination(t *testing.T) {
	svc, _, _ := newRateService(t)

	resp, err := svc.List(dto.ExchangeRateListQuery{Page: 0, PageSize: 99999})

	require.NoError(t, err)
	assert.Equal(t, 1, resp.Page)
	assert.Equal(t, 100, resp.PageSize, "超上限应截断到 100")
}
