// Package fetcher 负责从外部数据源定时拉取数据并落库。
//
// 设计原则：外部依赖放在写入侧，而不是读取侧。
//
//	定时任务 → 外部 API → MySQL → Redis → 客户端查询
//
// 这样外部 API 挂掉时，用户的查询请求完全不受影响（只是数据不新鲜），
// 而不是「第三方一挂，我们的接口就 500」。
package fetcher

import (
	"encoding/json"
	"errors"
	"exchangeapp/models"
	"exchangeapp/repositories"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const (
	// frankfurterURL 汇率数据源。
	// 用 .dev 域名而非 .app：后者会 301 重定向到这里，省一次往返。
	// 数据来自欧洲央行，无需 API key，无配额限制。
	frankfurterURL = "https://api.frankfurter.dev/v1/latest?from=USD"

	// fetchTimeout 单次请求超时。
	// 外部 API 必须设超时：不设的话网络卡住会永久阻塞 goroutine。
	fetchTimeout = 30 * time.Second

	// maxResponseBytes 响应体上限（1MB）。
	// 防止异常响应撑爆内存——外部数据不可信，不能无限读取。
	maxResponseBytes = 1 << 20
)

// frankfurterResponse 是外部 API 的响应结构。
//
// 注意 Rates 用 json.RawMessage 而非 map[string]float64：
// encoding/json 解析 JSON 数字默认用 float64，精度在解析阶段就丢了。
// 拿到原始字节后用 decimal.NewFromString 解析，全程不经过 float。
type frankfurterResponse struct {
	Amount json.RawMessage            `json:"amount"`
	Base   string                     `json:"base"`
	Date   string                     `json:"date"` // "2026-11-13"
	Rates  map[string]json.RawMessage `json:"rates"`
}

// RateFetcher 定时拉取汇率并落库。
type RateFetcher struct {
	repo     repositories.ExchangeRateRepository
	client   *http.Client
	interval time.Duration
}

// NewRateFetcher 创建拉取器。
// 注意注入 *http.Client 而非用 http.DefaultClient：
// DefaultClient 没有超时，且无法在测试中替换。
func NewRateFetcher(repo repositories.ExchangeRateRepository, interval time.Duration) *RateFetcher {
	return &RateFetcher{
		repo: repo,
		client: &http.Client{
			Timeout: fetchTimeout,
		},
		interval: interval,
	}
}

// Start 启动后台拉取循环。
//
// 启动时立刻拉一次：否则表是空的，要等一个 interval 才有数据。
// 之后按 ticker 固定节奏拉取。
//
// 用 time.Ticker 而非 time.Sleep：
// Sleep 会让间隔随单次执行耗时漂移（拉取用了 3 秒，实际间隔就变成 interval+3），
// Ticker 保持固定节奏。
func (f *RateFetcher) Start() {
	go func() {
		// 首次拉取
		f.FetchOnce()

		ticker := time.NewTicker(f.interval)
		defer ticker.Stop()

		for range ticker.C {
			f.FetchOnce()
		}
	}()

	log.Printf("[info] exchange rate fetcher started, interval=%s", f.interval)
}

// FetchOnce 执行一次拉取。
//
// 任何错误都只记日志、不中断、不 panic：
// 外部依赖的故障必须被隔离在后台任务里，不能影响主服务。
// 拉取失败时数据库里还是上次的数据，用户照常能查。
func (f *RateFetcher) FetchOnce() {
	rates, date, err := f.fetch()
	if err != nil {
		log.Printf("[warn] fetch exchange rates failed: %v", err)
		return
	}

	inserted, skipped := 0, 0
	for _, record := range rates {
		record.Date = date
		if err := f.repo.Create(&record); err != nil {
			// 唯一索引冲突 = 这一天已经有该币种对的记录，属于正常情况
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				skipped++
				continue
			}
			log.Printf("[warn] save rate %s->%s failed: %v",
				record.FromCurrency, record.ToCurrency, err)
			continue
		}
		inserted++
	}

	log.Printf("[info] exchange rates fetched: %d new, %d skipped (date=%s)",
		inserted, skipped, date.Format("2006-01-02"))
}

// fetch 请求外部 API 并解析响应。
func (f *RateFetcher) fetch() ([]models.ExchangeRate, time.Time, error) {
	resp, err := f.client.Get(frankfurterURL)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, time.Time{}, errors.New("unexpected status: " + resp.Status)
	}

	// 限制读取上限：外部响应不可信，不能无限读进内存
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, time.Time{}, err
	}

	var payload frankfurterResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, time.Time{}, err
	}

	// 解析生效日期（外部返回 "2026-11-13" 格式）
	date, err := time.Parse("2006-01-02", payload.Date)
	if err != nil {
		return nil, time.Time{}, errors.New("invalid date: " + payload.Date)
	}

	records := make([]models.ExchangeRate, 0, len(payload.Rates))
	for currency, rawRate := range payload.Rates {
		rate, err := parseDecimal(rawRate)
		if err != nil {
			// 单个币种解析失败不影响其他币种
			log.Printf("[warn] skip %s: invalid rate %s", currency, string(rawRate))
			continue
		}

		records = append(records, models.ExchangeRate{
			FromCurrency: payload.Base,
			ToCurrency:   currency,
			Rate:         rate,
			Date:         date,
		})
	}

	if len(records) == 0 {
		return nil, time.Time{}, errors.New("no valid rates in response")
	}

	return records, date, nil
}

// parseDecimal 把 JSON 原始字节解析为 decimal。
//
// 外部 API 返回的是 JSON 数字（如 6.6719），但我们是按 RawMessage 拿到的，
// 所以这里是原始文本 "6.6719"。decimal.NewFromString 直接解析文本，
// 不经过 float64，精度完整保留。
func parseDecimal(raw json.RawMessage) (decimal.Decimal, error) {
	text := string(raw)
	// JSON 里数字可能被引号包裹（部分 API 会这样），去掉引号
	if len(text) >= 2 && text[0] == '"' && text[len(text)-1] == '"' {
		text = text[1 : len(text)-1]
	}

	rate, err := decimal.NewFromString(text)
	if err != nil {
		return decimal.Zero, err
	}
	if !rate.IsPositive() {
		return decimal.Zero, errors.New("rate must be positive")
	}
	return rate, nil
}
