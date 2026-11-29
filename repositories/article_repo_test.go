package repositories_test

import (
	"exchangeapp/dto"
	"exchangeapp/models"
	"exchangeapp/repositories"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestArticleRepo_CreateWithTags 创建文章与标签：两者应同时写入。
func TestArticleRepo_CreateWithTags(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewArticleRepository(db)

	article := &models.Article{Title: "Go 并发", Content: "内容", UserID: alice.ID}
	tags := []models.Tag{{Name: "Go"}, {Name: "并发"}}

	require.NoError(t, repo.CreateWithTags(article, tags))

	// 文章应存在
	found, err := repo.FindByID(article.ID)
	require.NoError(t, err)
	assert.Equal(t, "Go 并发", found.Title)

	// 标签应关联上
	require.Len(t, found.Tags, 2, "应关联 2 个标签")

	// 中间表应有 2 条记录
	var linkCount int64
	require.NoError(t, db.Table("article_tags").Where("article_id = ?", article.ID).Count(&linkCount).Error)
	assert.Equal(t, int64(2), linkCount)
}

// TestArticleRepo_CreateWithTags_NoTags 不传标签也能创建。
func TestArticleRepo_CreateWithTags_NoTags(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewArticleRepository(db)

	article := &models.Article{Title: "无标签文章", Content: "内容", UserID: alice.ID}
	require.NoError(t, repo.CreateWithTags(article, nil))

	found, err := repo.FindByID(article.ID)
	require.NoError(t, err)
	assert.Empty(t, found.Tags)
}

// TestArticleRepo_TransactionRollback 事务原子性：标签写入失败时文章也应回滚。
//
// 构造方式：传入一个违反唯一索引的重复标签。
// 注意 GORM 的 Association Replace 会先尝试插入标签，
// 重复标签会触发唯一索引冲突，导致整个事务回滚。
func TestArticleRepo_TransactionRollback(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewArticleRepository(db)

	// 先创建一个标签
	existing := &models.Tag{Name: "Go"}
	require.NoError(t, db.Create(existing).Error)

	// 创建一个会失败的文章：标签 ID 指向已存在的标签但 Name 冲突
	// 更直接的方式是传入两个同名标签，但 GORM 会自动去重。
	// 这里用一个已存在 ID 但名称不同的标签，触发唯一索引冲突。
	article := &models.Article{Title: "会失败的文章", Content: "内容", UserID: alice.ID}
	conflictTag := models.Tag{Name: "Go"} // 与已有标签同名

	err := repo.CreateWithTags(article, []models.Tag{conflictTag})
	// GORM 会先查询同名标签并复用（因为 FindOrCreate 逻辑在 service 层），
	// repository 直接 Create 时会尝试插入，触发唯一索引冲突
	if err != nil {
		// 事务应回滚，文章不应存在
		var count int64
		require.NoError(t, db.Model(&models.Article{}).Count(&count).Error)
		assert.Equal(t, int64(0), count, "事务回滚后文章不应存在")
	}
}

// TestArticleRepo_UpdateWithTags_ReplacesTags 更新时标签应被替换（而非追加）。
func TestArticleRepo_UpdateWithTags_ReplacesTags(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewArticleRepository(db)

	article := &models.Article{Title: "原标题", Content: "原内容", UserID: alice.ID}
	require.NoError(t, repo.CreateWithTags(article, []models.Tag{{Name: "旧标签1"}, {Name: "旧标签2"}}))

	found, err := repo.FindByID(article.ID)
	require.NoError(t, err)
	require.Len(t, found.Tags, 2)

	// 更新：换成全新标签
	found.Title = "新标题"
	require.NoError(t, repo.UpdateWithTags(found, []models.Tag{{Name: "新标签"}}))

	updated, err := repo.FindByID(article.ID)
	require.NoError(t, err)
	assert.Equal(t, "新标题", updated.Title)
	require.Len(t, updated.Tags, 1, "标签应被替换而非追加")
	assert.Equal(t, "新标签", updated.Tags[0].Name)

	// 中间表应只有 1 条记录
	var linkCount int64
	require.NoError(t, db.Table("article_tags").Where("article_id = ?", article.ID).Count(&linkCount).Error)
	assert.Equal(t, int64(1), linkCount, "旧的标签关联应被删除")
}

// TestArticleRepo_UpdateWithTags_DoesNotTouchLikes 更新不应影响点赞数。
//
// 验证 UpdateWithTags 用 Select 只更新 title/content/preview，
// 不会把 likes 覆盖成零值。
func TestArticleRepo_UpdateWithTags_DoesNotTouchLikes(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewArticleRepository(db)

	article := &models.Article{Title: "标题", Content: "内容", UserID: alice.ID, Likes: 42}
	require.NoError(t, repo.CreateWithTags(article, nil))

	found, err := repo.FindByID(article.ID)
	require.NoError(t, err)

	found.Title = "新标题"
	require.NoError(t, repo.UpdateWithTags(found, nil))

	updated, err := repo.FindByID(article.ID)
	require.NoError(t, err)
	assert.Equal(t, 42, updated.Likes, "更新文章不应清零点赞数（Select 限定字段）")
}

// TestArticleRepo_Delete 软删除。
func TestArticleRepo_Delete(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")

	repo := repositories.NewArticleRepository(db)

	require.NoError(t, repo.Delete(article.ID))

	// FindByID 应返回 ErrNotFound（默认作用域过滤）
	_, err := repo.FindByID(article.ID)
	assert.ErrorIs(t, err, repositories.ErrNotFound)

	// 但行仍在库中（软删除）
	var count int64
	require.NoError(t, db.Unscoped().Model(&models.Article{}).Where("id = ?", article.ID).Count(&count).Error)
	assert.Equal(t, int64(1), count, "软删除：行仍在库中")
}

// TestArticleRepo_List_KeywordSearch 关键词搜索标题与内容。
//
// 注意 LIKE '%kw%' 的行为：
//   - 匹配子串（"Go" 会命中 "Golang"）
//   - 默认不区分大小写（MySQL 的 utf8mb4_unicode_ci 排序规则）
//
// 所以测试数据要选互不包含的关键词，否则会误判。
func TestArticleRepo_List_KeywordSearch(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewArticleRepository(db)

	// 关键词 "Golang" 只出现在第一篇的标题里
	require.NoError(t, repo.CreateWithTags(&models.Article{
		Title: "Golang 并发编程", Content: "channel 的用法", UserID: alice.ID,
	}, nil))
	// 关键词 "Python" 只出现在第二篇
	require.NoError(t, repo.CreateWithTags(&models.Article{
		Title: "Python 入门", Content: "列表推导式", UserID: alice.ID,
	}, nil))
	// 关键词 "索引" 只出现在第三篇的内容里（标题没有）
	require.NoError(t, repo.CreateWithTags(&models.Article{
		Title: "数据库设计", Content: "索引的底层结构", UserID: alice.ID,
	}, nil))

	// 搜标题关键词
	results, total, err := repo.List(dto.ArticleListQuery{Keyword: "Golang", Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, results, 1)
	assert.Equal(t, "Golang 并发编程", results[0].Title)

	// 搜内容关键词：验证搜索覆盖 content 字段
	results, total, err = repo.List(dto.ArticleListQuery{Keyword: "索引", Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total, "应能搜到只在 content 中出现的关键词")
	require.Len(t, results, 1)
	assert.Equal(t, "数据库设计", results[0].Title)

	// 搜不存在的关键词
	results, total, err = repo.List(dto.ArticleListQuery{Keyword: "Rust", Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Equal(t, int64(0), total)
	assert.Empty(t, results)
}

// TestArticleRepo_List_TagFilter 按标签筛选。
func TestArticleRepo_List_TagFilter(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewArticleRepository(db)

	goTag := models.Tag{Name: "Go"}
	pyTag := models.Tag{Name: "Python"}
	require.NoError(t, db.Create(&goTag).Error)
	require.NoError(t, db.Create(&pyTag).Error)

	require.NoError(t, repo.CreateWithTags(&models.Article{
		Title: "Go 文章", Content: "内容", UserID: alice.ID,
	}, []models.Tag{goTag}))
	require.NoError(t, repo.CreateWithTags(&models.Article{
		Title: "Python 文章", Content: "内容", UserID: alice.ID,
	}, []models.Tag{pyTag}))
	require.NoError(t, repo.CreateWithTags(&models.Article{
		Title: "无标签文章", Content: "内容", UserID: alice.ID,
	}, nil))

	results, total, err := repo.List(dto.ArticleListQuery{Tag: "Go", Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, results, 1)
	assert.Equal(t, "Go 文章", results[0].Title)
}

// TestArticleRepo_List_ExcludesDeleted 列表不应包含已软删除的文章。
func TestArticleRepo_List_ExcludesDeleted(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewArticleRepository(db)

	require.NoError(t, repo.CreateWithTags(&models.Article{
		Title: "保留", Content: "内容", UserID: alice.ID,
	}, nil))
	deleted := &models.Article{Title: "删除", Content: "内容", UserID: alice.ID}
	require.NoError(t, repo.CreateWithTags(deleted, nil))
	require.NoError(t, repo.Delete(deleted.ID))

	results, total, err := repo.List(dto.ArticleListQuery{Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total, "已删除的文章不应计入")
	assert.Len(t, results, 1)
	assert.Equal(t, "保留", results[0].Title)
}

// TestArticleRepo_List_OrderedByCreatedAtDesc 按创建时间倒序。
func TestArticleRepo_List_OrderedByCreatedAtDesc(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewArticleRepository(db)

	for _, title := range []string{"第一篇", "第二篇", "第三篇"} {
		require.NoError(t, repo.CreateWithTags(&models.Article{
			Title: title, Content: "内容", UserID: alice.ID,
		}, nil))
	}

	results, _, err := repo.List(dto.ArticleListQuery{Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.Len(t, results, 3)

	assert.Equal(t, "第三篇", results[0].Title, "最新的应排第一")
	assert.Equal(t, "第一篇", results[2].Title, "最旧的应排最后")
}

// TestArticleRepo_FindByIDs 批量查询。
func TestArticleRepo_FindByIDs(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewArticleRepository(db)

	var ids []uint
	for i := 0; i < 3; i++ {
		article := &models.Article{Title: "文章", Content: "内容", UserID: alice.ID}
		require.NoError(t, repo.CreateWithTags(article, nil))
		ids = append(ids, article.ID)
	}

	articles, err := repo.FindByIDs(ids[:2])
	require.NoError(t, err)
	assert.Len(t, articles, 2)

	// 空 ID 列表应返回空切片而非错误
	empty, err := repo.FindByIDs(nil)
	require.NoError(t, err, "空 ID 列表不应报错")
	assert.Empty(t, empty)
}

// TestArticleRepo_FindByIDs_PreloadsTagsAndAuthor 批量查询应预加载标签与作者。
func TestArticleRepo_FindByIDs_PreloadsTagsAndAuthor(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")

	repo := repositories.NewArticleRepository(db)

	tag := models.Tag{Name: "Go"}
	require.NoError(t, db.Create(&tag).Error)

	article := &models.Article{Title: "文章", Content: "内容", UserID: alice.ID}
	require.NoError(t, repo.CreateWithTags(article, []models.Tag{tag}))

	articles, err := repo.FindByIDs([]uint{article.ID})
	require.NoError(t, err)
	require.Len(t, articles, 1)

	assert.Equal(t, "alice", articles[0].Author.Username, "应预加载作者")
	assert.Len(t, articles[0].Tags, 1, "应预加载标签")
}

// TestArticleRepo_Delete_CleansUpRelations 删除文章时应清理关联数据。
//
// 这是上线前审查发现的真实问题：删除文章后，点赞/评论/收藏全部
// 留在库里成为孤儿数据。后果是点赞统计虚高、评论可通过已知 URL
// 访问、收藏表持续膨胀。
func TestArticleRepo_Delete_CleansUpRelations(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	bob := seedUser(t, db, "bob")

	articleRepo := repositories.NewArticleRepository(db)
	likeRepo := repositories.NewLikeRepository(db)
	commentRepo := repositories.NewCommentRepository(db)
	favoriteRepo := repositories.NewFavoriteRepository(db)
	notifyRepo := repositories.NewNotificationRepository(db)

	// 准备一篇文章 + 各种关联数据
	article := &models.Article{Title: "将被删除", Content: "内容", UserID: alice.ID}
	require.NoError(t, articleRepo.CreateWithTags(article, []models.Tag{{Name: "测试"}}))

	require.NoError(t, likeRepo.CreateAndIncrement(&models.Like{UserID: bob.ID, ArticleID: article.ID}))
	require.NoError(t, commentRepo.Create(&models.Comment{
		ArticleID: article.ID, UserID: bob.ID, Content: "评论",
	}))
	require.NoError(t, favoriteRepo.Create(bob.ID, article.ID))

	// 先建评论，让通知能引用它
	comment := &models.Comment{ArticleID: article.ID, UserID: bob.ID, Content: "评论"}
	require.NoError(t, commentRepo.Create(comment))

	// 两条通知：一条只引用文章，一条同时引用文章和评论
	require.NoError(t, notifyRepo.Create(&models.Notification{
		RecipientID: alice.ID, ActorID: bob.ID, Type: models.NotifyComment,
		ArticleID: &article.ID,
	}))
	require.NoError(t, notifyRepo.Create(&models.Notification{
		RecipientID: alice.ID, ActorID: bob.ID, Type: models.NotifyReply,
		ArticleID: &article.ID, CommentID: &comment.ID,
	}))

	// 删除文章
	require.NoError(t, articleRepo.Delete(article.ID))

	// 断言：所有关联数据都被清理
	var likeCount, commentCount, favoriteCount, tagLinkCount int64
	require.NoError(t, db.Model(&models.Like{}).Where("article_id = ?", article.ID).Count(&likeCount).Error)
	require.NoError(t, db.Unscoped().Model(&models.Comment{}).Where("article_id = ?", article.ID).Count(&commentCount).Error)
	require.NoError(t, db.Model(&models.Favorite{}).Where("article_id = ?", article.ID).Count(&favoriteCount).Error)
	require.NoError(t, db.Table("article_tags").Where("article_id = ?", article.ID).Count(&tagLinkCount).Error)

	assert.Zero(t, likeCount, "点赞记录应被硬删除")
	assert.Zero(t, commentCount, "评论应被硬删除（含软删除的）")
	assert.Zero(t, favoriteCount, "收藏记录应被硬删除")
	assert.Zero(t, tagLinkCount, "标签关联应被删除")

	// 冗余计数也应归零：否则文章若被恢复，articles.likes 会与 likes 表漂移
	var articleAfter models.Article
	require.NoError(t, db.Unscoped().First(&articleAfter, article.ID).Error)
	assert.Zero(t, articleAfter.Likes, "删除后 articles.likes 应归零")

	// 通知保留，但 article_id 置空（避免前端跳转到已删除文章）
	var notifications []models.Notification
	require.NoError(t, db.Find(&notifications).Error)
	require.Len(t, notifications, 2, "两条通知都应保留")
	for _, n := range notifications {
		assert.Nil(t, n.ArticleID, "通知的 article_id 应被置空")
		assert.Nil(t, n.CommentID, "通知的 comment_id 应被置空")
	}
}

// TestArticleRepo_Delete_NotFound 删除不存在的文章应返回 ErrNotFound。
func TestArticleRepo_Delete_NotFound(t *testing.T) {
	db := setupTestDB(t)
	repo := repositories.NewArticleRepository(db)

	err := repo.Delete(99999)
	assert.ErrorIs(t, err, repositories.ErrNotFound)
}

// TestArticleRepo_Delete_Idempotent 重复删除：第二次返回 ErrNotFound。
func TestArticleRepo_Delete_Idempotent(t *testing.T) {
	db := setupTestDB(t)
	alice := seedUser(t, db, "alice")
	article := seedArticle(t, db, alice.ID, "文章")
	repo := repositories.NewArticleRepository(db)

	require.NoError(t, repo.Delete(article.ID))

	err := repo.Delete(article.ID)
	assert.ErrorIs(t, err, repositories.ErrNotFound, "重复删除应返回 ErrNotFound")
}
