package middleware

import (
	"exchangeapp/dto"
	"net/http"

	"github.com/gin-gonic/gin"
)

// MaxBodySize 限制请求体大小。
//
// 为什么必须限制：
// 不加限制的话，攻击者 POST 一个 1GB 的 JSON，服务端会：
//  1. 读进内存 → 直接 OOM 被系统杀掉；
//  2. 或者磁盘/带宽被打满。
//
// 这是最容易被忽略、但成本最低的防护之一。
//
// 本项目最大的请求体是创建文章（标题 + 正文 + 标签），
// 正文没有硬性长度限制，1MB 足够放几万字的文章。
func MaxBodySize(limit int64) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		// MaxBytesReader 会在读取超过限制时返回错误，
		// 并且阻止继续读取剩余数据。
		ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, limit)

		// 提前检查 Content-Length，能更早拒绝（不用等读完）
		if ctx.Request.ContentLength > limit {
			ctx.JSON(http.StatusRequestEntityTooLarge,
				dto.Fail(dto.CodePayloadTooLarge, "请求内容过大"))
			ctx.Abort()
			return
		}

		ctx.Next()
	}
}
