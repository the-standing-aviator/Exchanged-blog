package controllers

import (
	"exchangeapp/web"
	"net/http"

	"github.com/gin-gonic/gin"
)

// PageController 提供前端页面。
//
// 用 Go 的 html/template 渲染：模板负责页面骨架，
// 具体的列表/详情由前端 JS 调 API 后填充。
//
// 这样做的理由：
//   - 前端与后端同源部署，不存在 CORS 问题；
//   - 静态资源通过 go:embed 打包进二进制，部署只需一个文件；
//   - 模板可以在服务端注入配置（如 API 根地址），无需前端硬编码。
type PageController struct{}

func NewPageController() *PageController {
	return &PageController{}
}

// Index 渲染首页。
//
//	@Summary		前端页面
//	@Description	返回单页应用的外壳。页面内的数据由前端 JS 调用 API 填充。
//	@Tags			页面
//	@Produce		html
//	@Success		200	{string}	string	"HTML 页面"
//	@Router			/ [get]
func (c *PageController) Index(ctx *gin.Context) {
	ctx.Header("Content-Type", "text/html; charset=utf-8")
	ctx.Status(http.StatusOK)

	data := struct {
		Title string
	}{
		Title: "金融社区 · 读写与汇率",
	}

	if err := web.IndexTemplate.ExecuteTemplate(ctx.Writer, "index.html", data); err != nil {
		// 模板执行失败通常意味着 Writer 已写入部分内容，无法再改状态码。
		// 记录到 gin 的错误集合，由日志中间件输出。
		_ = ctx.Error(err)
	}
}
