// Package web 打包前端静态资源与模板。
//
// 用 go:embed 把 templates/ 和 static/ 编进二进制，
// 部署时只需一个可执行文件，不需要额外拷贝目录。
//
// 注意 embed 的路径限制：只能嵌入当前包目录及其子目录下的文件，
// 不能用 ../ 跳出。所以本文件必须放在 web/ 目录里。
package web

import (
	"embed"
	"html/template"
	"io/fs"
	"net/http"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

// IndexTemplate 是首页模板，在包初始化时解析一次。
//
// 为什么用 template.Must：模板语法错误属于编程错误，
// 应该在启动时就 panic，而不是等到第一次请求才 500。
var IndexTemplate = template.Must(
	template.ParseFS(templateFS, "templates/*.html"),
)

// StaticFS 是 static/ 目录的文件系统，已剥离 "static" 前缀。
//
// fs.Sub 把 embed 里的 "static" 目录映射为根路径，
// 这样 gin 的 /static/*filepath 就能命中 app.css 等文件。
var StaticFS http.FileSystem = mustSubFS()

func mustSubFS() http.FileSystem {
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		// 只有 embed 指令写错才会到这里，属于编程错误
		panic("web: 无法定位 static 目录: " + err.Error())
	}
	return http.FS(sub)
}
