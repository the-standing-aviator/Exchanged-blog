package repositories

import "errors"

// 仓库层领域错误：把具体数据库/ORM 的错误翻译成语义化错误，
// 这样 service 层不必 import gorm，换 ORM 时只需改仓库实现。
var (
	// ErrDuplicateKey 唯一键冲突（如用户名、标签名重复）。
	ErrDuplicateKey = errors.New("duplicate key")
	// ErrNotFound 记录不存在。
	ErrNotFound = errors.New("record not found")
)
