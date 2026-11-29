package config

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/gin-gonic/gin"
)

// 日志配置。
//
// 为什么生产环境必须落盘：
//   - 容器重启后 stdout 日志就没了，出问题无从追查；
//   - 排查线上问题时需要看「昨天下午发生了什么」，只有文件能提供。
//
// 为什么自己实现轮转而不引第三方库：
//   - 需求很简单（按大小切分 + 保留 N 个），标准库足够；
//   - 少一个依赖，也少一处潜在的安全更新负担。
//     如果将来需要压缩、按天切分等复杂功能，再换 lumberjack。
const (
	logMaxSize  = 10 * 1024 * 1024 // 单文件 10MB
	logMaxFiles = 5                // 保留 5 个历史文件
)

// rotatingWriter 按大小切分日志文件。
//
// 写入时检查当前文件大小，超过上限就：
//  1. 把 app.log 改名成 app.log.1
//  2. 把 app.log.1 改名成 app.log.2（依次类推）
//  3. 删除最老的
//  4. 创建新的 app.log
type rotatingWriter struct {
	mu       sync.Mutex
	dir      string
	filename string
	file     *os.File
	size     int64
}

func newRotatingWriter(dir, filename string) (*rotatingWriter, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create log dir: %w", err)
	}

	w := &rotatingWriter{dir: dir, filename: filename}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *rotatingWriter) path() string {
	return filepath.Join(w.dir, w.filename)
}

func (w *rotatingWriter) open() error {
	f, err := os.OpenFile(w.path(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return err
	}
	w.file = f
	w.size = info.Size()
	return nil
}

func (w *rotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.size+int64(len(p)) > logMaxSize {
		if err := w.rotate(); err != nil {
			// 轮转失败不能让日志写入中断，继续写当前文件
			// （宁可文件超限，也不能丢日志）
			fmt.Fprintf(os.Stderr, "log rotate failed: %v\n", err)
		}
	}

	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *rotatingWriter) rotate() error {
	if err := w.file.Close(); err != nil {
		return err
	}

	// 从最老的开始删，避免覆盖还没挪走的历史文件
	oldest := fmt.Sprintf("%s.%d", w.path(), logMaxFiles-1)
	_ = os.Remove(oldest)

	// 依次改名：app.log.3 → app.log.4，app.log.2 → app.log.3 ...
	for i := logMaxFiles - 2; i >= 1; i-- {
		from := fmt.Sprintf("%s.%d", w.path(), i)
		to := fmt.Sprintf("%s.%d", w.path(), i+1)
		_ = os.Rename(from, to)
	}

	// 当前文件 → .1
	if err := os.Rename(w.path(), w.path()+".1"); err != nil && !os.IsNotExist(err) {
		return err
	}

	return w.open()
}

func (w *rotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file != nil {
		return w.file.Close()
	}
	return nil
}

// InitLogger 初始化日志输出。
//
// 开发环境：同时写 stdout（方便直接看）和文件。
// 生产环境：只写文件（stdout 交给容器日志驱动，避免重复）。
//
// 同时会重定向 gin 的 DefaultWriter/DefaultErrorWriter——
// gin 的访问日志和错误日志默认写 os.Stdout，不走标准库 log，
// 不重定向的话访问日志不会进 app.log。
//
// 返回的 close 函数需要在程序退出前调用，确保缓冲区刷盘。
func InitLogger(logDir string) (func(), error) {
	w, err := newRotatingWriter(logDir, "app.log")
	if err != nil {
		return nil, err
	}

	var out io.Writer = w
	if os.Getenv("GIN_MODE") != "release" {
		// 开发时双写：控制台能实时看到，文件里也有记录
		out = io.MultiWriter(os.Stdout, w)
	}

	log.SetOutput(out)
	log.SetFlags(log.LstdFlags | log.Lshortfile)

	// gin 的访问日志走自己的 writer，必须单独设置
	gin.DefaultWriter = out
	gin.DefaultErrorWriter = out

	return func() { _ = w.Close() }, nil
}
