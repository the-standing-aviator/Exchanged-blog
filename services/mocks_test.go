package services_test

import (
	"exchangeapp/dto"
	"exchangeapp/models"
	"exchangeapp/repositories"
	"strconv"
	"sync"
	"time"
)

// 本文件为 service 层单元测试提供 repository 接口的 mock 实现。
//
// 为什么手写 mock 而不用 mockgen 生成：
//   - 接口方法少（每个 3~5 个），手写更直观、无额外构建步骤；
//   - 可以针对测试场景定制行为（如「第二次调用返回重复键」），
//     生成器只能返回固定值，需要在测试里再包一层。
//
// 所有 mock 都记录调用次数与参数，便于断言「某方法没被调用」
// （例如：幂等路径不应重复写库）。

// ---- UserRepository ----

type mockUserRepo struct {
	users map[string]*models.User
	// byID 用 ID 索引，供 FindByID 使用
	byID map[uint]*models.User

	// forceDuplicateOnCreate 让 Create 总是返回 ErrDuplicateKey，
	// 用于模拟「查重通过但插入时撞唯一索引」的并发竞态。
	forceDuplicateOnCreate bool

	createCalls        int
	findByUsernameCall int
	findByIDCalls      int
}

func newMockUserRepo() *mockUserRepo {
	return &mockUserRepo{
		users: make(map[string]*models.User),
		byID:  make(map[uint]*models.User),
	}
}

// seed 预置一个用户，返回其指针便于测试中引用。
func (m *mockUserRepo) seed(id uint, username string) *models.User {
	user := &models.User{Username: username}
	user.ID = id
	m.users[username] = user
	m.byID[id] = user
	return user
}

func (m *mockUserRepo) Create(user *models.User) error {
	m.createCalls++
	if m.forceDuplicateOnCreate {
		return repositories.ErrDuplicateKey
	}
	if _, ok := m.users[user.Username]; ok {
		return repositories.ErrDuplicateKey
	}
	m.users[user.Username] = user
	m.byID[user.ID] = user
	return nil
}

func (m *mockUserRepo) FindByUsername(username string) (*models.User, error) {
	m.findByUsernameCall++
	if user, ok := m.users[username]; ok {
		return user, nil
	}
	return nil, repositories.ErrNotFound
}

func (m *mockUserRepo) FindByID(id uint) (*models.User, error) {
	m.findByIDCalls++
	if user, ok := m.byID[id]; ok {
		return user, nil
	}
	return nil, repositories.ErrNotFound
}

// UpdateProfile 更新用户名与简介。
// 与真实实现一致：用户名冲突返回 ErrDuplicateKey。
func (m *mockUserRepo) UpdateProfile(id uint, username, bio string) error {
	user, ok := m.byID[id]
	if !ok {
		return repositories.ErrNotFound
	}
	// 改名撞了别人的用户名
	if existing, ok := m.users[username]; ok && existing.ID != id {
		return repositories.ErrDuplicateKey
	}

	delete(m.users, user.Username)
	user.Username = username
	user.Bio = bio
	m.users[username] = user
	return nil
}

// ---- ArticleRepository ----

type mockArticleRepo struct {
	articles map[uint]*models.Article
	nextID   uint

	createWithTagsCalls int
	updateWithTagsCalls int
	deleteCalls         int
	// lastTags 记录最后一次写入的标签，供断言
	lastTags []models.Tag
}

func newMockArticleRepo() *mockArticleRepo {
	return &mockArticleRepo{
		articles: make(map[uint]*models.Article),
		nextID:   1,
	}
}

func (m *mockArticleRepo) seed(article *models.Article) *models.Article {
	if article.ID == 0 {
		article.ID = m.nextID
		m.nextID++
	}
	if article.ID >= m.nextID {
		m.nextID = article.ID + 1
	}
	m.articles[article.ID] = article
	return article
}

func (m *mockArticleRepo) CreateWithTags(article *models.Article, tags []models.Tag) error {
	m.createWithTagsCalls++
	m.lastTags = tags
	article.ID = m.nextID
	m.nextID++
	article.Tags = tags
	m.articles[article.ID] = article
	return nil
}

func (m *mockArticleRepo) FindByID(id uint) (*models.Article, error) {
	if article, ok := m.articles[id]; ok {
		return article, nil
	}
	return nil, repositories.ErrNotFound
}

func (m *mockArticleRepo) FindByIDs(ids []uint) ([]models.Article, error) {
	result := make([]models.Article, 0, len(ids))
	for _, id := range ids {
		if article, ok := m.articles[id]; ok {
			result = append(result, *article)
		}
	}
	return result, nil
}

func (m *mockArticleRepo) List(query dto.ArticleListQuery) ([]models.Article, int64, error) {
	result := make([]models.Article, 0, len(m.articles))
	for _, article := range m.articles {
		result = append(result, *article)
	}
	return result, int64(len(result)), nil
}

// ListByAuthor 查某作者的文章。
func (m *mockArticleRepo) ListByAuthor(authorID uint, offset, limit int) ([]models.Article, int64, error) {
	matched := make([]models.Article, 0)
	for _, a := range m.articles {
		if a.UserID == authorID {
			matched = append(matched, *a)
		}
	}
	total := int64(len(matched))
	// 模拟分页
	if offset >= len(matched) {
		return []models.Article{}, total, nil
	}
	end := offset + limit
	if end > len(matched) {
		end = len(matched)
	}
	return matched[offset:end], total, nil
}

// ListByIDsOrdered 按给定 ID 顺序返回文章。
func (m *mockArticleRepo) ListByIDsOrdered(ids []uint) ([]models.Article, error) {
	ordered := make([]models.Article, 0, len(ids))
	for _, id := range ids {
		if a, ok := m.articles[id]; ok {
			ordered = append(ordered, *a)
		}
	}
	return ordered, nil
}

func (m *mockArticleRepo) UpdateWithTags(article *models.Article, tags []models.Tag) error {
	m.updateWithTagsCalls++
	m.lastTags = tags
	article.Tags = tags
	m.articles[article.ID] = article
	return nil
}

func (m *mockArticleRepo) Delete(id uint) error {
	m.deleteCalls++
	if _, ok := m.articles[id]; !ok {
		return repositories.ErrNotFound
	}
	delete(m.articles, id)
	return nil
}

// ---- TagRepository ----

type mockTagRepo struct {
	existing map[string]models.Tag
	calls    int
}

func newMockTagRepo() *mockTagRepo {
	return &mockTagRepo{existing: make(map[string]models.Tag)}
}

func (m *mockTagRepo) FindOrCreateByNames(names []string) ([]models.Tag, error) {
	m.calls++
	result := make([]models.Tag, 0, len(names))
	nextID := uint(len(m.existing) + 1)
	for _, name := range names {
		if tag, ok := m.existing[name]; ok {
			result = append(result, tag)
			continue
		}
		tag := models.Tag{Name: name}
		tag.ID = nextID
		nextID++
		m.existing[name] = tag
		result = append(result, tag)
	}
	return result, nil
}

// ---- LikeRepository ----

type mockLikeRepo struct {
	// likes 以 "userID:articleID" 为键
	likes map[string]*models.Like

	createCalls   int
	deleteCalls   int
	getCountCalls int
	counts        map[uint]int64
}

func newMockLikeRepo() *mockLikeRepo {
	return &mockLikeRepo{
		likes:  make(map[string]*models.Like),
		counts: make(map[uint]int64),
	}
}

func likeKey(userID, articleID uint) string {
	return strconv.FormatUint(uint64(userID), 10) + ":" + strconv.FormatUint(uint64(articleID), 10)
}

func (m *mockLikeRepo) CreateAndIncrement(like *models.Like) error {
	m.createCalls++
	key := likeKey(like.UserID, like.ArticleID)
	if _, ok := m.likes[key]; ok {
		return repositories.ErrDuplicateKey
	}
	m.likes[key] = like
	m.counts[like.ArticleID]++
	return nil
}

func (m *mockLikeRepo) DeleteAndDecrement(userID, articleID uint) error {
	m.deleteCalls++
	key := likeKey(userID, articleID)
	if _, ok := m.likes[key]; !ok {
		return repositories.ErrNotFound
	}
	delete(m.likes, key)
	m.counts[articleID]--
	return nil
}

func (m *mockLikeRepo) Exists(userID, articleID uint) (bool, error) {
	_, ok := m.likes[likeKey(userID, articleID)]
	return ok, nil
}

func (m *mockLikeRepo) GetCount(articleID uint) (int64, error) {
	m.getCountCalls++
	return m.counts[articleID], nil
}

func (m *mockLikeRepo) CountByArticle(articleID uint) (int64, error) {
	return m.counts[articleID], nil
}

// ListArticleIDsByUser 查某人点赞过的文章 ID，按点赞顺序倒序（后点的在前）。
func (m *mockLikeRepo) ListArticleIDsByUser(userID uint, offset, limit int) ([]uint, int64, error) {
	var ids []uint
	for _, like := range m.likes {
		if like.UserID == userID {
			ids = append(ids, like.ArticleID)
		}
	}
	total := int64(len(ids))
	if offset >= len(ids) {
		return []uint{}, total, nil
	}
	end := offset + limit
	if end > len(ids) {
		end = len(ids)
	}
	return ids[offset:end], total, nil
}

// ---- CommentRepository ----

type mockCommentRepo struct {
	comments map[uint]*models.Comment
	nextID   uint
	// users 用于填充评论的 Author 关联，模拟真实实现的 Preload("Author")。
	// 不填的话 toResponse 拿不到作者名，测试无法验证占位渲染所需的字段。
	users map[uint]*models.User

	createCalls int
	deleteCalls int
}

func newMockCommentRepo() *mockCommentRepo {
	return &mockCommentRepo{
		comments: make(map[uint]*models.Comment),
		users:    make(map[uint]*models.User),
		nextID:   1,
	}
}

// setUsers 注入用户表，供填充 Author 关联。
func (m *mockCommentRepo) setUsers(users *mockUserRepo) *mockCommentRepo {
	m.users = users.byID
	return m
}

// withAuthor 填充评论的 Author 字段，模拟 Preload。
func (m *mockCommentRepo) withAuthor(comment *models.Comment) *models.Comment {
	if user, ok := m.users[comment.UserID]; ok {
		comment.Author = *user
	}
	return comment
}

func (m *mockCommentRepo) seed(comment *models.Comment) *models.Comment {
	if comment.ID == 0 {
		comment.ID = m.nextID
		m.nextID++
	}
	if comment.ID >= m.nextID {
		m.nextID = comment.ID + 1
	}
	m.comments[comment.ID] = comment
	return comment
}

func (m *mockCommentRepo) Create(comment *models.Comment) error {
	m.createCalls++
	comment.ID = m.nextID
	m.nextID++
	m.comments[comment.ID] = comment
	return nil
}

// FindByID 模拟真实实现的 Unscoped 语义：已删除的也能查到。
// 这是删除幂等的前提——重复删除时要能识别「已删除」状态。
func (m *mockCommentRepo) FindByID(id uint) (*models.Comment, error) {
	if comment, ok := m.comments[id]; ok {
		return comment, nil
	}
	return nil, repositories.ErrNotFound
}

// ListTopLevel 模拟真实实现的「双作用域」行为：
//   - 列表用 Unscoped：已删除的评论也返回（作为占位）
//   - 计数用默认作用域：已删除的不计入 total
//
// 这个差异是真实设计的一部分，mock 必须如实模拟，
// 否则测试无法验证「total 不含已删除」这条规则。
func (m *mockCommentRepo) ListTopLevel(articleID uint, offset, limit int) ([]models.Comment, int64, error) {
	result := make([]models.Comment, 0)
	var total int64
	for _, comment := range m.comments {
		if comment.ArticleID != articleID || comment.ParentID != nil {
			continue
		}
		// 列表包含已删除的（Unscoped 语义），并填充作者（Preload 语义）
		result = append(result, *m.withAuthor(comment))
		// 计数排除已删除的（默认作用域语义）
		if !comment.DeletedAt.Valid {
			total++
		}
	}
	return result, total, nil
}

func (m *mockCommentRepo) ListReplies(parentIDs []uint) ([]models.Comment, error) {
	wanted := make(map[uint]struct{}, len(parentIDs))
	for _, id := range parentIDs {
		wanted[id] = struct{}{}
	}

	result := make([]models.Comment, 0)
	for _, comment := range m.comments {
		if comment.ParentID == nil {
			continue
		}
		if _, ok := wanted[*comment.ParentID]; ok {
			result = append(result, *m.withAuthor(comment))
		}
	}
	return result, nil
}

func (m *mockCommentRepo) Delete(id uint) error {
	m.deleteCalls++
	comment, ok := m.comments[id]
	if !ok {
		return repositories.ErrNotFound
	}
	comment.DeletedAt.Time = time.Now()
	comment.DeletedAt.Valid = true
	return nil
}

// ListArticleIDsByUser 查某人评论过的文章 ID（去重，排除已删除的评论）。
func (m *mockCommentRepo) ListArticleIDsByUser(userID uint, offset, limit int) ([]uint, int64, error) {
	seen := make(map[uint]struct{})
	var ids []uint
	for _, c := range m.comments {
		if c.UserID != userID || c.DeletedAt.Valid {
			continue
		}
		if _, ok := seen[c.ArticleID]; ok {
			continue
		}
		seen[c.ArticleID] = struct{}{}
		ids = append(ids, c.ArticleID)
	}
	total := int64(len(ids))
	if offset >= len(ids) {
		return []uint{}, total, nil
	}
	end := offset + limit
	if end > len(ids) {
		end = len(ids)
	}
	return ids[offset:end], total, nil
}

// ---- FavoriteRepository ----

type mockFavoriteRepo struct {
	favorites map[string]bool
	createErr error
}

func newMockFavoriteRepo() *mockFavoriteRepo {
	return &mockFavoriteRepo{favorites: make(map[string]bool)}
}

func (m *mockFavoriteRepo) Create(userID, articleID uint) error {
	if m.createErr != nil {
		return m.createErr
	}
	key := likeKey(userID, articleID)
	if m.favorites[key] {
		return repositories.ErrDuplicateKey
	}
	m.favorites[key] = true
	return nil
}

func (m *mockFavoriteRepo) Delete(userID, articleID uint) error {
	key := likeKey(userID, articleID)
	if !m.favorites[key] {
		return repositories.ErrNotFound
	}
	delete(m.favorites, key)
	return nil
}

func (m *mockFavoriteRepo) Exists(userID, articleID uint) (bool, error) {
	return m.favorites[likeKey(userID, articleID)], nil
}

func (m *mockFavoriteRepo) ListByUser(userID uint, offset, limit int) ([]models.Article, []time.Time, int64, error) {
	return nil, nil, 0, nil
}

// ---- FollowRepository ----

type mockFollowRepo struct {
	follows map[string]bool
}

func newMockFollowRepo() *mockFollowRepo {
	return &mockFollowRepo{follows: make(map[string]bool)}
}

func (m *mockFollowRepo) Create(followerID, followingID uint) error {
	key := likeKey(followerID, followingID)
	if m.follows[key] {
		return repositories.ErrDuplicateKey
	}
	m.follows[key] = true
	return nil
}

func (m *mockFollowRepo) Delete(followerID, followingID uint) error {
	key := likeKey(followerID, followingID)
	if !m.follows[key] {
		return repositories.ErrNotFound
	}
	delete(m.follows, key)
	return nil
}

func (m *mockFollowRepo) Exists(followerID, followingID uint) (bool, error) {
	return m.follows[likeKey(followerID, followingID)], nil
}

func (m *mockFollowRepo) ListFollowing(userID uint, offset, limit int) ([]repositories.UserFollowRow, int64, error) {
	return nil, 0, nil
}

func (m *mockFollowRepo) ListFollowers(userID uint, offset, limit int) ([]repositories.UserFollowRow, int64, error) {
	return nil, 0, nil
}

func (m *mockFollowRepo) CountFollowing(userID uint) (int64, error) {
	return 0, nil
}

func (m *mockFollowRepo) CountFollowers(userID uint) (int64, error) {
	return 0, nil
}

// ---- NotificationCreator ----

// mockNotifier 记录收到的通知，供测试断言。
type mockNotifier struct {
	notifications []mockNotification
}

type mockNotification struct {
	RecipientID uint
	ActorID     uint
	Type        string
	ArticleID   *uint
	CommentID   *uint
}

func (m *mockNotifier) Notify(recipientID, actorID uint, notifyType string, articleID, commentID *uint) {
	m.notifications = append(m.notifications, mockNotification{
		RecipientID: recipientID,
		ActorID:     actorID,
		Type:        notifyType,
		ArticleID:   articleID,
		CommentID:   commentID,
	})
}

// ---- NotificationRepository ----

type mockNotifyRepo struct {
	mu     sync.Mutex
	items  []models.Notification
	nextID uint
}

func newMockNotifyRepo() *mockNotifyRepo {
	return &mockNotifyRepo{nextID: 1}
}

// Create 加锁：通知 service 的 Notify 用 goroutine 异步写库，
// 测试里会与主 goroutine 并发访问 items，必须加锁避免数据竞争。
func (m *mockNotifyRepo) Create(n *models.Notification) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	n.ID = m.nextID
	m.nextID++
	m.items = append(m.items, *n)
	return nil
}

func (m *mockNotifyRepo) ListByRecipient(recipientID uint, unreadOnly bool, offset, limit int) ([]models.Notification, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var matched []models.Notification
	for _, n := range m.items {
		if n.RecipientID != recipientID {
			continue
		}
		if unreadOnly && n.IsRead {
			continue
		}
		matched = append(matched, n)
	}
	total := int64(len(matched))
	if offset >= len(matched) {
		return []models.Notification{}, total, nil
	}
	end := offset + limit
	if end > len(matched) {
		end = len(matched)
	}
	return matched[offset:end], total, nil
}

func (m *mockNotifyRepo) CountUnread(recipientID uint) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var count int64
	for _, n := range m.items {
		if n.RecipientID == recipientID && !n.IsRead {
			count++
		}
	}
	return count, nil
}

func (m *mockNotifyRepo) MarkRead(id, recipientID uint) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.items {
		if m.items[i].ID == id && m.items[i].RecipientID == recipientID {
			m.items[i].IsRead = true
			return nil
		}
	}
	return repositories.ErrNotFound
}

func (m *mockNotifyRepo) MarkAllRead(recipientID uint) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.items {
		if m.items[i].RecipientID == recipientID {
			m.items[i].IsRead = true
		}
	}
	return nil
}

// ---- ExchangeRateRepository ----

type mockRateRepo struct {
	rates map[string]*models.ExchangeRate
}

func newMockRateRepo() *mockRateRepo {
	return &mockRateRepo{rates: make(map[string]*models.ExchangeRate)}
}

func rateKey(from, to string) string {
	return from + ":" + to
}

func (m *mockRateRepo) Create(rate *models.ExchangeRate) error {
	m.rates[rateKey(rate.FromCurrency, rate.ToCurrency)] = rate
	return nil
}

func (m *mockRateRepo) List(query dto.ExchangeRateListQuery, offset, limit int) ([]models.ExchangeRate, int64, error) {
	result := make([]models.ExchangeRate, 0, len(m.rates))
	for _, rate := range m.rates {
		result = append(result, *rate)
	}
	return result, int64(len(result)), nil
}

func (m *mockRateRepo) FindLatest(from, to string) (*models.ExchangeRate, error) {
	if rate, ok := m.rates[rateKey(from, to)]; ok {
		return rate, nil
	}
	return nil, repositories.ErrNotFound
}
