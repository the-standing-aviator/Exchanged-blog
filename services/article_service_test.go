package services_test

import (
	"exchangeapp/dto"
	"exchangeapp/models"
	"exchangeapp/repositories"
	"exchangeapp/services"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newArticleService 构造被测对象。三个依赖全部 mock。
func newArticleService(
	articleRepo *mockArticleRepo,
	tagRepo *mockTagRepo,
	userRepo *mockUserRepo,
) services.ArticleService {
	return services.NewArticleService(articleRepo, tagRepo, userRepo)
}

// articleFixture 预置「alice 写了一篇文章」的场景，返回各 mock 与文章 ID。
func articleFixture(t *testing.T) (*mockArticleRepo, *mockTagRepo, *mockUserRepo, uint) {
	t.Helper()

	userRepo := newMockUserRepo()
	alice := userRepo.seed(1, "alice")

	articleRepo := newMockArticleRepo()
	tagRepo := newMockTagRepo()

	article := articleRepo.seed(&models.Article{
		Title:   "原标题",
		Content: "原内容",
		Preview: "原摘要",
		UserID:  alice.ID,
	})

	return articleRepo, tagRepo, userRepo, article.ID
}

// TestCreateArticle_Success 创建文章：应把 username 解析为 UserID 并写入。
func TestCreateArticle_Success(t *testing.T) {
	userRepo := newMockUserRepo()
	alice := userRepo.seed(1, "alice")
	articleRepo := newMockArticleRepo()
	tagRepo := newMockTagRepo()

	svc := newArticleService(articleRepo, tagRepo, userRepo)

	resp, err := svc.Create("alice", dto.CreateArticleRequest{
		Title:   "Go 并发入门",
		Content: "goroutine 基础",
		Tags:    []string{"Go", "并发"},
	})

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "Go 并发入门", resp.Title)
	assert.Equal(t, alice.ID, resp.AuthorID, "作者 ID 应来自 username 解析，而非请求体")
	assert.Equal(t, "alice", resp.AuthorName)
	assert.ElementsMatch(t, []string{"Go", "并发"}, resp.Tags)
	assert.Equal(t, 1, articleRepo.createWithTagsCalls, "应通过事务方法写入")
}

// TestCreateArticle_UserNotFound token 有效但用户已被删除。
func TestCreateArticle_UserNotFound(t *testing.T) {
	articleRepo := newMockArticleRepo()
	svc := newArticleService(articleRepo, newMockTagRepo(), newMockUserRepo())

	resp, err := svc.Create("ghost", dto.CreateArticleRequest{Title: "t", Content: "c"})

	assert.Nil(t, resp)
	assert.ErrorIs(t, err, repositories.ErrNotFound)
	assert.Zero(t, articleRepo.createWithTagsCalls, "用户不存在时不应写库")
}

// TestUpdateArticle_Owner 作者本人更新：应成功。
func TestUpdateArticle_Owner(t *testing.T) {
	articleRepo, tagRepo, userRepo, articleID := articleFixture(t)
	svc := newArticleService(articleRepo, tagRepo, userRepo)

	resp, err := svc.Update("alice", articleID, dto.UpdateArticleRequest{
		Title:   "新标题",
		Content: "新内容",
		Tags:    []string{"Go"},
	})

	require.NoError(t, err)
	assert.Equal(t, "新标题", resp.Title)
	assert.Equal(t, 1, articleRepo.updateWithTagsCalls)
}

// TestUpdateArticle_Forbidden 非作者更新：应返回 ErrForbidden（IDOR 防护）。
//
// 这是本文件最重要的测试：没有归属校验的话，任何登录用户都能改别人的文章。
func TestUpdateArticle_Forbidden(t *testing.T) {
	articleRepo, tagRepo, userRepo, articleID := articleFixture(t)
	userRepo.seed(2, "bob") // bob 是另一个用户
	svc := newArticleService(articleRepo, tagRepo, userRepo)

	resp, err := svc.Update("bob", articleID, dto.UpdateArticleRequest{
		Title:   "恶意修改",
		Content: "恶意内容",
	})

	assert.Nil(t, resp)
	assert.ErrorIs(t, err, services.ErrForbidden)
	assert.Zero(t, articleRepo.updateWithTagsCalls, "越权时绝不能写库")
}

// TestUpdateArticle_NotFound 文章不存在。
func TestUpdateArticle_NotFound(t *testing.T) {
	userRepo := newMockUserRepo()
	userRepo.seed(1, "alice")
	articleRepo := newMockArticleRepo()
	svc := newArticleService(articleRepo, newMockTagRepo(), userRepo)

	resp, err := svc.Update("alice", 9999, dto.UpdateArticleRequest{Title: "t"})

	assert.Nil(t, resp)
	assert.ErrorIs(t, err, services.ErrArticleNotFound)
}

// TestDeleteArticle_Forbidden 非作者删除：应返回 ErrForbidden。
func TestDeleteArticle_Forbidden(t *testing.T) {
	articleRepo, tagRepo, userRepo, articleID := articleFixture(t)
	userRepo.seed(2, "bob")
	svc := newArticleService(articleRepo, tagRepo, userRepo)

	err := svc.Delete("bob", articleID)

	assert.ErrorIs(t, err, services.ErrForbidden)
	assert.Zero(t, articleRepo.deleteCalls, "越权时绝不能删除")
}

// TestDeleteArticle_Owner 作者删除成功。
func TestDeleteArticle_Owner(t *testing.T) {
	articleRepo, tagRepo, userRepo, articleID := articleFixture(t)
	svc := newArticleService(articleRepo, tagRepo, userRepo)

	err := svc.Delete("alice", articleID)

	require.NoError(t, err)
	assert.Equal(t, 1, articleRepo.deleteCalls)
}

// TestList_PaginationNormalization 分页参数归一化。
//
// 这是安全相关的：page_size=99999 会造成全表扫描 + 内存暴涨，
// 必须被截断到上限而非直接传给数据库。
func TestList_PaginationNormalization(t *testing.T) {
	tests := []struct {
		name         string
		page         int
		pageSize     int
		wantPage     int
		wantPageSize int
	}{
		{"未传参数用默认值", 0, 0, 1, 10},
		{"负数归一化为默认值", -5, -10, 1, 10},
		{"超上限截断", 1, 99999, 1, 100},
		{"正常值保持不变", 3, 20, 3, 20},
		{"边界值 100 不截断", 1, 100, 1, 100},
		{"边界值 101 截断到 100", 1, 101, 1, 100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			articleRepo := newMockArticleRepo()
			svc := newArticleService(articleRepo, newMockTagRepo(), newMockUserRepo())

			resp, err := svc.List(dto.ArticleListQuery{Page: tt.page, PageSize: tt.pageSize})

			require.NoError(t, err)
			assert.Equal(t, tt.wantPage, resp.Page, "页码归一化错误")
			assert.Equal(t, tt.wantPageSize, resp.PageSize, "每页条数归一化错误")
		})
	}
}

// TestGetByID_NotFound 文章不存在应翻译为 ErrArticleNotFound。
func TestGetByID_NotFound(t *testing.T) {
	svc := newArticleService(newMockArticleRepo(), newMockTagRepo(), newMockUserRepo())

	resp, err := svc.GetByID(9999)

	assert.Nil(t, resp)
	assert.ErrorIs(t, err, services.ErrArticleNotFound)
}
