package services

import (
	"errors"
	"exchangeapp/dto"
	"exchangeapp/models"
	"exchangeapp/repositories"
	"fmt"
	"log"
	"math/rand"
	"time"

	"github.com/go-redis/redis"
)

const (
	// likeCountTTLBase 缓存基础存活时间。
	likeCountTTLBase = 5 * time.Minute
	// likeCountTTLJitter 随机抖动上限，防止大量 key 同时过期造成缓存雪崩。
	likeCountTTLJitter = 60 * time.Second
	// likeCountNotFoundTTL 文章不存在时的标记缓存时间（缓存穿透防护）。
	likeCountNotFoundTTL = 60 * time.Second
	// notFoundMark 文章不存在的标记值。用负数与正常计数（>=0）区分。
	notFoundMark = int64(-1)
)

// likeCountKey 生成点赞计数的缓存键。
// 用 ":" 分隔是 Redis 惯例，可视化工具会按此折叠成树形命名空间。
func likeCountKey(articleID uint) string {
	return fmt.Sprintf("article:like_count:%d", articleID)
}

// LikeService 点赞业务接口。
type LikeService interface {
	Like(username string, articleID uint) (*dto.LikeResponse, error)
	Unlike(username string, articleID uint) (*dto.LikeResponse, error)
	GetStatus(username string, articleID uint) (*dto.LikeStatusResponse, error)
}

type likeService struct {
	likeRepo    repositories.LikeRepository
	userRepo    repositories.UserRepository
	articleRepo repositories.ArticleRepository
	rdb         *redis.Client
	// notifier 可选：为 nil 时不发通知（测试里可以不注入）。
	notifier NotificationCreator
}

func NewLikeService(
	likeRepo repositories.LikeRepository,
	userRepo repositories.UserRepository,
	articleRepo repositories.ArticleRepository,
	rdb *redis.Client,
	notifier NotificationCreator,
) LikeService {
	return &likeService{
		likeRepo:    likeRepo,
		userRepo:    userRepo,
		articleRepo: articleRepo,
		rdb:         rdb,
		notifier:    notifier,
	}
}

// Like 点赞。
//
// 写路径（Cache-Aside 的失效模式）：
//  1. MySQL 事务内插入记录 + articles.likes 加一（权威数据先落库）
//  2. 成功后删除 Redis 缓存键（不是更新，见下方注释）
//
// 幂等语义：重复点赞返回成功且 liked=true，不报错。
// 理由——点赞按钮被重复点击是高频场景，报错只会让前端多写一套处理逻辑，
// 而结果（已点赞）本来就是用户想要的。用 HTTP 语义说就是 PUT 而非 POST。
func (s *likeService) Like(username string, articleID uint) (*dto.LikeResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	like := &models.Like{UserID: user.ID, ArticleID: articleID}
	err = s.likeRepo.CreateAndIncrement(like)

	switch {
	case err == nil:
		// 落库成功，让缓存失效
		s.invalidateCount(articleID)
		// 发通知：点赞文章，通知文章作者。
		// 只有「真正的新点赞」才通知，重复点赞（ErrDuplicateKey）不通知，
		// 否则用户反复点击会刷爆作者的通知。
		s.notifyArticleAuthor(user.ID, articleID)

	case errors.Is(err, repositories.ErrDuplicateKey):
		// 已点过赞：幂等成功，不重复计数
		// 注意这里不 invalidate——数据没变，没必要让缓存失效

	case errors.Is(err, repositories.ErrNotFound):
		// 文章不存在
		s.cacheNotFound(articleID)
		return nil, ErrArticleNotFound

	default:
		return nil, err
	}

	likes, err := s.getCount(articleID)
	if err != nil {
		return nil, err
	}
	return &dto.LikeResponse{Liked: true, Likes: likes}, nil
}

// notifyArticleAuthor 点赞后通知文章作者。
//
// 为什么单独抽一个方法：通知是「附加价值」，它失败或拿不到作者时
// 都不应该影响点赞主流程。这里静默处理所有异常——文章刚好被并发删除、
// notifier 为 nil、通知写失败，都只记日志或不处理，不让点赞报错。
func (s *likeService) notifyArticleAuthor(actorID, articleID uint) {
	if s.notifier == nil {
		return
	}

	article, err := s.articleRepo.FindByID(articleID)
	if err != nil {
		// 文章刚好被并发删除，拿不到作者，跳过通知
		return
	}

	// Notify 内部会跳过「自己点赞自己」的情况
	s.notifier.Notify(article.UserID, actorID, models.NotifyLike, &articleID, nil)
}

// Unlike 取消点赞。同样幂等：没点过赞时返回 liked=false，不报错。
func (s *likeService) Unlike(username string, articleID uint) (*dto.LikeResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	err = s.likeRepo.DeleteAndDecrement(user.ID, articleID)

	switch {
	case err == nil:
		s.invalidateCount(articleID)

	case errors.Is(err, repositories.ErrNotFound):
		// 没点过赞就取消：幂等成功，数据未变，无需失效缓存

	default:
		return nil, err
	}

	likes, err := s.getCount(articleID)
	if err != nil {
		return nil, err
	}
	return &dto.LikeResponse{Liked: false, Likes: likes}, nil
}

// GetStatus 查询当前用户对某文章的点赞状态与总数。
func (s *likeService) GetStatus(username string, articleID uint) (*dto.LikeStatusResponse, error) {
	user, err := s.userRepo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	liked, err := s.likeRepo.Exists(user.ID, articleID)
	if err != nil {
		return nil, err
	}

	likes, err := s.getCount(articleID)
	if err != nil {
		return nil, err
	}

	return &dto.LikeStatusResponse{Liked: liked, Likes: likes}, nil
}

// getCount 读取点赞总数：先查 Redis，未命中则回源 MySQL 并回填。
//
// 回填时的 key 与 TTL 策略：
//   - 正常计数 → TTL = 5min + 随机抖动
//   - 文章不存在 → 缓存负数标记，TTL 60s（缓存穿透防护）
func (s *likeService) getCount(articleID uint) (int64, error) {
	key := likeCountKey(articleID)

	val, err := s.rdb.Get(key).Int64()
	switch {
	case err == nil:
		if val == notFoundMark {
			return 0, ErrArticleNotFound
		}
		return val, nil

	case errors.Is(err, redis.Nil):
		// 缓存未命中（正常情况，不是故障），回源数据库
		count, dbErr := s.likeRepo.GetCount(articleID)
		if dbErr != nil {
			if errors.Is(dbErr, repositories.ErrNotFound) {
				// 缓存穿透防护：把「不存在」也缓存起来，避免反复打库
				s.cacheNotFound(articleID)
				return 0, ErrArticleNotFound
			}
			return 0, dbErr
		}

		s.rdb.Set(key, count, likeCountTTL())
		return count, nil

	default:
		// Redis 故障（连接失败、超时等）。
		// 策略：降级直接读数据库，不因为缓存不可用而让整个功能不可用。
		log.Printf("[warn] redis get %s failed: %v, fallback to db", key, err)
		count, dbErr := s.likeRepo.GetCount(articleID)
		if dbErr != nil {
			if errors.Is(dbErr, repositories.ErrNotFound) {
				return 0, ErrArticleNotFound
			}
			return 0, dbErr
		}
		return count, nil
	}
}

// invalidateCount 让缓存失效。
//
// 为什么是「删除」而不是「更新为新值」：
//
//	请求 A 落库成功，准备 SET count=101
//	请求 B 落库成功，准备 SET count=102
//	若 B 的 SET 先执行、A 的 SET 后执行 → 缓存永久停留在 101，实际 102
//
// 删除则没有顺序问题：下次读时从 articles.likes（已由事务保证正确）重建。
// 代价是下一次读会 miss 一次，但换来了正确性，值得。
//
// 删除失败只记日志不返回错误：缓存是「尽力而为」的加速层，
// 它出问题不应该让已经成功的业务操作变成失败。
func (s *likeService) invalidateCount(articleID uint) {
	if err := s.rdb.Del(likeCountKey(articleID)).Err(); err != nil {
		log.Printf("[warn] redis del %s failed: %v", likeCountKey(articleID), err)
	}
}

// cacheNotFound 缓存「文章不存在」标记，防止缓存穿透。
func (s *likeService) cacheNotFound(articleID uint) {
	key := likeCountKey(articleID)
	if err := s.rdb.Set(key, notFoundMark, likeCountNotFoundTTL).Err(); err != nil {
		log.Printf("[warn] redis set %s failed: %v", key, err)
	}
}

// likeCountTTL 返回带随机抖动的 TTL，避免大量 key 同时过期造成缓存雪崩。
func likeCountTTL() time.Duration {
	return likeCountTTLBase + time.Duration(rand.Int63n(int64(likeCountTTLJitter)))
}
