package repositories

import "errors"

// ErrDuplicateKey 表示违反唯一约束。
// 仓库层负责把具体数据库驱动的错误（如 MySQL 1062）翻译成这个领域错误，
// 使上层 service 无需感知数据库类型。
var ErrDuplicateKey = errors.New("duplicate key")
