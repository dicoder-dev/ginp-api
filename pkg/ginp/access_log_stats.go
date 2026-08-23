package ginp

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

// 访问日志统计:
//   - <date>-api_stats.csv     METHOD+PATH 调用排名(覆写式)
//   - <date>-user_api_stats.csv USER_ID+PATH 调用排名
//
// 写入路径与请求日志共用同一个 logDir,文件名按日期分。

type accessLogStats struct {
	mu       sync.Mutex
	apiCount map[string]uint64 // key: METHOD+"\x00"+PATH
	userAPI  map[string]uint64 // key: USER_ID+"\x00"+PATH
	date     string            // YYYY-MM-DD,跨日清零
}

var defaultAccessLogStats = &accessLogStats{
	apiCount: make(map[string]uint64),
	userAPI:  make(map[string]uint64),
}

// AccessLogStats 暴露单例给 middleware / ticker 用。
func AccessLogStats() *accessLogStats { return defaultAccessLogStats }

// Record 把这次请求累加进 stats;key 用 \x00 分隔避免 METHOD/PATH 拼接冲突。
func (s *accessLogStats) Record(method, path string, userID uint) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().Format("2006-01-02")
	if now != s.date {
		// 跨日清零(目录内文件名也按日期分,清空正好)
		s.apiCount = make(map[string]uint64)
		s.userAPI = make(map[string]uint64)
		s.date = now
	}

	k1 := method + "\x00" + path
	s.apiCount[k1]++

	if userID > 0 {
		k2 := strconv.FormatUint(uint64(userID), 10) + "\x00" + path
		s.userAPI[k2]++
	}
}

// rotate 拉一份快照(锁内 copy,锁外排序),写完 csv 后清空当前日期。
// logDir 来自 writer 层共享的全局路径。
func (s *accessLogStats) Rotate(logDir string) error {
	s.mu.Lock()
	apiCopy := make(map[string]uint64, len(s.apiCount))
	for k, v := range s.apiCount {
		apiCopy[k] = v
	}
	userCopy := make(map[string]uint64, len(s.userAPI))
	for k, v := range s.userAPI {
		userCopy[k] = v
	}
	// 取当前日期,Rotate 后清空当日
	curDate := s.date
	if curDate == "" {
		curDate = time.Now().Format("2006-01-02")
	}
	s.apiCount = make(map[string]uint64)
	s.userAPI = make(map[string]uint64)
	s.date = curDate
	s.mu.Unlock()

	dir := filepath.Join(logDir, curDate)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建 stats 目录失败: %w", err)
	}

	if err := writeRankCSV(filepath.Join(dir, "api_stats.csv"), apiCopy, []string{"method", "path"}, 2); err != nil {
		return err
	}

	if err := writeRankCSV(filepath.Join(dir, "user_api_stats.csv"), userCopy, []string{"user_id", "path"}, 2); err != nil {
		return err
	}

	return nil
}

// writeRankCSV 按 count 倒序排,前 100 条入文件。
// headers: 表头列名(2 个);splitN: key 用 \x00 切分几段(必须等于 len(headers))
func writeRankCSV(path string, data map[string]uint64, headers []string, splitN int) error {
	type row struct {
		parts []string
		count uint64
	}
	rows := make([]row, 0, len(data))
	for k, v := range data {
		parts := make([]string, 0, splitN)
		last := 0
		count := 0
		for i := 0; i < len(k); i++ {
			if k[i] == '\x00' {
				parts = append(parts, k[last:i])
				last = i + 1
				count++
				if count == splitN-1 {
					break
				}
			}
		}
		parts = append(parts, k[last:])
		rows = append(rows, row{parts: parts, count: v})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].count != rows[j].count {
			return rows[i].count > rows[j].count
		}
		return rows[i].parts[0] < rows[j].parts[0]
	})

	// 截断到 top 100,避免极端长尾
	const topN = 100
	if len(rows) > topN {
		rows = rows[:topN]
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("打开 stats csv 失败 %s: %w", path, err)
	}
	defer f.Close()

	w := csv.NewWriter(f)
	if len(rows) > 0 {
		// 表头:rank + headers + count
		header := append([]string{"rank"}, headers...)
		header = append(header, "count")
		if err := w.Write(header); err != nil {
			return err
		}
	}
	for i, r := range rows {
		rec := []string{strconv.Itoa(i + 1)}
		rec = append(rec, r.parts...)
		rec = append(rec, strconv.FormatUint(r.count, 10))
		if err := w.Write(rec); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

// StartAccessLogTicker 启动后台 goroutine,每个 interval 把当前 stats 落盘。
// interval 0 或负值不启动。goroutine 持续运行直到 stopCh 关闭。
func StartAccessLogTicker(logDir string, interval time.Duration, stopCh <-chan struct{}) {
	if interval <= 0 {
		return
	}
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-stopCh:
				// 退出前再落一次
				_ = AccessLogStats().Rotate(logDir)
				return
			case <-t.C:
				_ = AccessLogStats().Rotate(logDir)
			}
		}
	}()
}
