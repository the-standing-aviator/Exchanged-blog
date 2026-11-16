package services

import (
	"errors"
	"exchangeapp/dto"
	"exchangeapp/models"
	"exchangeapp/repositories"
	"fmt"
	"log"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"github.com/go-redis/redis"
	"github.com/shopspring/decimal"
)

// 汇率业务错误。
var (
	// ErrRateNotFound 币种对没有汇率记录。
	ErrRateNotFound = errors.New("exchange rate not found")
	// ErrInvalidAmount 金额格式非法或为负。
	ErrInvalidAmount = errors.New("invalid amount")
	// ErrInvalidRate 汇率格式非法或不为正数。
	ErrInvalidRate = errors.New("invalid rate")
	// ErrSameCurrency 源币种与目标币种相同。
	ErrSameCurrency = errors.New("from and to currency are the same")
)

const (
	// rateCacheTTLBase 汇率缓存基础存活时间。
	// 比点赞的 5 分钟长：汇率由定时任务每小时更新，10 分钟缓存不会明显滞后。
	rateCacheTTLBase = 10 * time.Minute
	// rateCacheTTLJitter 随机抖动上限，防缓存雪崩。
	rateCacheTTLJitter = 60 * time.Second
	// rateNotFoundTTL 币种对不存在时的标记缓存时间（缓存穿透防护）。
	rateNotFoundTTL = 60 * time.Second
	// rateNotFoundMark 币种对不存在的哨兵标记。
	rateNotFoundMark = "NOT_FOUND"
	// ratePayloadSep 缓存内容的分隔符。
	ratePayloadSep = "|"
)

// rateCacheKey 汇率缓存键。
// 层级比点赞多一级，因为查询键是「币种对」而非单一 ID。
func rateCacheKey(from, to string) string {
	return fmt.Sprintf("exchange:rate:%s:%s", from, to)
}

// ExchangeRateService 汇率业务接口。
type ExchangeRateService interface {
	Create(req dto.CreateExchangeRateRequest) (*dto.ExchangeRateResponse, error)
	List(query dto.ExchangeRateListQuery) (*dto.ExchangeRateListResponse, error)
	Convert(query dto.ConvertQuery) (*dto.ConvertResponse, error)
	// InvalidateAll 让所有汇率缓存失效。供定时拉取任务批量写入后调用。
	InvalidateAll()
}

type exchangeRateService struct {
	rateRepo repositories.ExchangeRateRepository
	rdb      *redis.Client
}

func NewExchangeRateService(rateRepo repositories.ExchangeRateRepository, rdb *redis.Client) ExchangeRateService {
	return &exchangeRateService{rateRepo: rateRepo, rdb: rdb}
}

// Create 录入汇率。
func (s *exchangeRateService) Create(req dto.CreateExchangeRateRequest) (*dto.ExchangeRateResponse, error) {
	// decimal.NewFromString 不经过 float64，十进制精度完整保留。
	rate, err := decimal.NewFromString(req.Rate)
	if err != nil {
		return nil, ErrInvalidRate
	}
	// 汇率必须为正数：零或负数没有业务含义
	if !rate.IsPositive() {
		return nil, ErrInvalidRate
	}

	from, to := normalizeCurrency(req.FromCurrency), normalizeCurrency(req.ToCurrency)
	if from == to {
		return nil, ErrSameCurrency
	}

	record := &models.ExchangeRate{
		FromCurrency: from,
		ToCurrency:   to,
		Rate:         rate,
		Date:         time.Now(),
	}
	if err := s.rateRepo.Create(record); err != nil {
		return nil, err
	}

	// 录入新汇率后让缓存失效，下次查询读到最新值
	s.invalidateRate(from, to)

	return toExchangeRateResponse(record), nil
}

// List 分页查汇率列表。
func (s *exchangeRateService) List(query dto.ExchangeRateListQuery) (*dto.ExchangeRateListResponse, error) {
	page, pageSize := normalizePaging(query.Page, query.PageSize)
	offset := (page - 1) * pageSize

	rates, total, err := s.rateRepo.List(query, offset, pageSize)
	if err != nil {
		return nil, err
	}

	list := make([]dto.ExchangeRateResponse, 0, len(rates))
	for i := range rates {
		list = append(list, *toExchangeRateResponse(&rates[i]))
	}

	return &dto.ExchangeRateListResponse{
		List:     list,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// Convert 货币换算。
//
// 精度处理是本方法的核心：
//   - 金额与汇率都用 decimal.Decimal，全程不经过 float64；
//   - 输入用字符串接收（见 dto.ConvertQuery 注释），避免 JSON 解析阶段丢精度；
//   - 乘法用 decimal 的 Mul，结果精确。
//
// 舍入策略：结果保留 2 位小数（金额通用精度），四舍五入，符合财务惯例。
func (s *exchangeRateService) Convert(query dto.ConvertQuery) (*dto.ConvertResponse, error) {
	from := normalizeCurrency(query.FromCurrency)
	to := normalizeCurrency(query.ToCurrency)

	if from == to {
		return nil, ErrSameCurrency
	}

	amount, err := decimal.NewFromString(query.Amount)
	if err != nil {
		return nil, ErrInvalidAmount
	}
	// 负数换算在业务上无意义
	if amount.IsNegative() {
		return nil, ErrInvalidAmount
	}

	record, err := s.getLatestRate(from, to)
	if err != nil {
		return nil, err
	}

	// 精确乘法，再保留 2 位小数
	result := amount.Mul(record.Rate).Round(2)

	return &dto.ConvertResponse{
		FromCurrency: from,
		ToCurrency:   to,
		Amount:       amount.String(),
		Rate:         record.Rate.String(),
		Result:       result.String(),
		RateDate:     record.Date,
	}, nil
}

// getLatestRate 查最新汇率，优先走 Redis 缓存。
// 缓存内容格式："<rate>|<unix_timestamp>"，把汇率与日期一起缓存，
// 避免命中缓存后还要查库拿日期。
func (s *exchangeRateService) getLatestRate(from, to string) (*models.ExchangeRate, error) {
	key := rateCacheKey(from, to)

	cached, err := s.rdb.Get(key).Result()
	switch {
	case err == nil:
		if cached == rateNotFoundMark {
			return nil, ErrRateNotFound
		}
		record, parseErr := parseCachedRate(cached, from, to)
		if parseErr != nil {
			// 缓存内容是脏数据：删掉它并回源，而不是把错误抛给用户
			log.Printf("[warn] malformed cache %s: %v, falling back to db", key, parseErr)
			s.rdb.Del(key)
			return s.loadRateFromDB(from, to, key)
		}
		return record, nil

	case errors.Is(err, redis.Nil):
		return s.loadRateFromDB(from, to, key)

	default:
		// Redis 故障：降级直接读库，不让缓存故障影响功能可用性
		log.Printf("[warn] redis get %s failed: %v, fallback to db", key, err)
		record, dbErr := s.rateRepo.FindLatest(from, to)
		if dbErr != nil {
			if errors.Is(dbErr, repositories.ErrNotFound) {
				return nil, ErrRateNotFound
			}
			return nil, dbErr
		}
		return record, nil
	}
}

// loadRateFromDB 从数据库加载并回填缓存。
func (s *exchangeRateService) loadRateFromDB(from, to, key string) (*models.ExchangeRate, error) {
	record, err := s.rateRepo.FindLatest(from, to)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			// 缓存穿透防护：把「不存在」也缓存起来，避免反复打库
			s.rdb.Set(key, rateNotFoundMark, rateNotFoundTTL)
			return nil, ErrRateNotFound
		}
		return nil, err
	}

	payload := record.Rate.String() + ratePayloadSep + strconv.FormatInt(record.Date.Unix(), 10)
	s.rdb.Set(key, payload, rateCacheTTL())

	return record, nil
}

// parseCachedRate 解析 "rate|unix" 格式的缓存内容。
func parseCachedRate(cached, from, to string) (*models.ExchangeRate, error) {
	parts := strings.SplitN(cached, ratePayloadSep, 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("malformed payload: %q", cached)
	}

	rate, err := decimal.NewFromString(parts[0])
	if err != nil {
		return nil, fmt.Errorf("malformed rate: %q", parts[0])
	}

	unix, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("malformed date: %q", parts[1])
	}

	return &models.ExchangeRate{
		FromCurrency: from,
		ToCurrency:   to,
		Rate:         rate,
		Date:         time.Unix(unix, 0),
	}, nil
}

// invalidateRate 让单个币种对的缓存失效。
// 与点赞一致：删除而非更新，避免并发写导致缓存停在旧值。
func (s *exchangeRateService) invalidateRate(from, to string) {
	key := rateCacheKey(from, to)
	if err := s.rdb.Del(key).Err(); err != nil {
		log.Printf("[warn] redis del %s failed: %v", key, err)
	}
}

// InvalidateAll 让所有汇率缓存失效。
//
// 用 SCAN 而非 KEYS：KEYS 会遍历全部键并阻塞 Redis（O(N)），
// 键多时能卡住整个实例；SCAN 是游标式增量遍历，每次只处理一批，
// 对线上服务安全。
func (s *exchangeRateService) InvalidateAll() {
	var cursor uint64
	for {
		keys, next, err := s.rdb.Scan(cursor, "exchange:rate:*", 100).Result()
		if err != nil {
			log.Printf("[warn] redis scan failed: %v", err)
			return
		}
		if len(keys) > 0 {
			if err := s.rdb.Del(keys...).Err(); err != nil {
				log.Printf("[warn] redis del failed: %v", err)
			}
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
}

// rateCacheTTL 返回带随机抖动的 TTL，防缓存雪崩。
func rateCacheTTL() time.Duration {
	return rateCacheTTLBase + time.Duration(rand.Int63n(int64(rateCacheTTLJitter)))
}

// normalizeCurrency 统一货币码格式：去首尾空白并转大写。
// 用户可能传 "usd" 或 " USD "，统一处理避免查不到。
func normalizeCurrency(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// toExchangeRateResponse 把 model 转成响应 DTO。
func toExchangeRateResponse(record *models.ExchangeRate) *dto.ExchangeRateResponse {
	return &dto.ExchangeRateResponse{
		ID:           record.ID,
		FromCurrency: record.FromCurrency,
		ToCurrency:   record.ToCurrency,
		Rate:         record.Rate.String(),
		Date:         record.Date,
	}
}
