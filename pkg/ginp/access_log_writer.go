package ginp

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// 访问日志输出:
//   - request.csv      每条请求一行(全量)
//   - error_request.csv 错误请求镜像(字段同 request.csv)
//
// 设计要点:
//   - 单进程共享 1 个 writer,用 mu 串行化 csv.Write + Flush,避免多 goroutine 字段交叠。
//   - 文件用 O_APPEND 长连接,启动时检查 size==0 才写表头。
//   - 默认路径 <cwd>/logs/<YYYY-MM-DD>/,允许 SetAccessLogPath 改位置。
//   - SetAccessLogEnabled(false) 时 Record/RecordError 静默 noop,不报错(便于测试)。

const (
	accessLogDirPrefix = "logs"
	// 请求体/响应体单字段上限,防止 SSE 或异常响应把一行写满几 MB。
	// 截断策略:超过此长度就截断到 maxBodyFieldLen,标记 `(truncated,N)` 后缀。
	maxBodyFieldLen = 4096
)

// request / error 请求日志的列名(总长 12)
var accessLogHeader = []string{
	"time",
	"method",
	"path",
	"status",
	"ip",
	"user_id",
	"ua",
	"referer",
	"auth",
	"latency_ms",
	"req_body",
	"resp_body",
}

var (
	accessLogEnabled = true
	accessLogPath    = "" // 由 SetAccessLogPath 设置;默认空字符串,首次按 cwd 解析

	accessLogMu          sync.Mutex
	accessLogRequest     *csv.Writer
	accessLogRequestFile *os.File
	accessLogError       *csv.Writer
	accessLogErrorFile   *os.File
	accessLogDate        string // YYYY-MM-DD,跨日时重新打开文件
)

// SetAccessLogEnabled 全局访问日志开关(测试或运维手动关闭用)。
func SetAccessLogEnabled(b bool) {
	accessLogMu.Lock()
	accessLogEnabled = b
	accessLogMu.Unlock()
}

// SetAccessLogPath 显式设置日志目录。
// 留空则默认 ./logs/(基于 cwd 解析,启动时调用一次)。
func SetAccessLogPath(dir string) {
	accessLogMu.Lock()
	accessLogPath = dir
	accessLogMu.Unlock()
}

// AccessLogInit 初始化访问日志 writer,启动时调一次。
// logDir 是绝对路径,cmd/gapi 那边按 cwd 拼好再传。
func AccessLogInit(logDir string) error {
	accessLogMu.Lock()
	defer accessLogMu.Unlock()

	accessLogPath = logDir
	return reopenAccessLogFilesLocked(time.Now())
}

func accessLogDateKey(t time.Time) string { return t.Format("2006-01-02") }

// reopenAccessLogFilesLocked 关闭旧 file / writer,按当日日期 open 新一组。
// 调用前需持 accessLogMu。
func reopenAccessLogFilesLocked(now time.Time) error {
	dir := filepath.Join(accessLogPath, accessLogDateKey(now))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建访问日志目录失败: %w", err)
	}

	// 关旧的
	if accessLogRequestFile != nil {
		_ = accessLogRequestFile.Close()
	}
	if accessLogErrorFile != nil {
		_ = accessLogErrorFile.Close()
	}

	var err error
	accessLogRequestFile, accessLogRequest, err = openAccessLogCSV(filepath.Join(dir, "request.csv"))
	if err != nil {
		return err
	}
	accessLogErrorFile, accessLogError, err = openAccessLogCSV(filepath.Join(dir, "error_request.csv"))
	if err != nil {
		return err
	}
	accessLogDate = accessLogDateKey(now)
	return nil
}

// openAccessLogCSV 打开文件(O_APPEND,长连接),size==0 时写表头。
func openAccessLogCSV(path string) (*os.File, *csv.Writer, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, nil, fmt.Errorf("打开访问日志失败 %s: %w", path, err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	w := csv.NewWriter(f)
	if info.Size() == 0 {
		// 表头 12 列
		if err := w.Write(accessLogHeader); err != nil {
			_ = f.Close()
			return nil, nil, err
		}
		w.Flush()
	}
	return f, w, nil
}

// RecordAccessLog 写一条访问日志;isError=true 时同时写 error_request.csv。
// fields 长度必须 == 12,与 accessLogHeader 一致。
func RecordAccessLog(fields []string, isError bool) {
	accessLogMu.Lock()
	defer accessLogMu.Unlock()

	if !accessLogEnabled {
		return
	}

	if len(fields) != len(accessLogHeader) {
		// 防御:程序错误,字段数对不齐就别写,免得污染 csv。
		return
	}

	// 切日判断:跨日了重新打开文件
	today := accessLogDateKey(time.Now())
	if today != accessLogDate {
		if err := reopenAccessLogFilesLocked(time.Now()); err != nil {
			// 打不开也别让请求 panic,丢日志而已
			return
		}
	}

	// request.csv 主记录
	if err := accessLogRequest.Write(fields); err == nil {
		accessLogRequest.Flush()
	}
	if isError {
		if err := accessLogError.Write(fields); err == nil {
			accessLogError.Flush()
		}
	}
}

// truncateBody 把 body 截断到 maxBodyFieldLen,带 (truncated,N) 标记。
// nil 或空也安全。
func truncateBody(body []byte) string {
	s := strings.TrimSpace(string(body))
	if len(s) == 0 {
		return "-"
	}
	if len(s) <= maxBodyFieldLen {
		return s
	}
	// 截到 maxBodyFieldLen,附加元信息便于排障
	return s[:maxBodyFieldLen] + "...(截断,原长度=" + fmtInt(len(s)) + ")"
}

func fmtInt(n int) string {
	const digits = "0123456789"
	if n == 0 {
		return "0"
	}
	neg := false
	if n < 0 {
		neg = true
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = digits[n%10]
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
