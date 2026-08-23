package logger

import (
	"sync"
	"time"
)

// dedupEntry 单条日志的合并状态
// key 用 level+content 区分;value 记录「首次写入的文件路径+行号」「累计次数」「最近一次时间」
//
// 设计取舍:
//   - 整个进程周期内合并(不设时间窗口):实现最简,符合推荐方案
//   - 重复时不写新行,而是覆写已写入的那一行;实时可见,无延迟
//   - 进程崩溃后内存丢失,最坏情况是某行 count 偏小/最近时间停在崩溃点;
//     但不会丢日志、不丢原始内容;接受这个小偏差
type dedupEntry struct {
	Count     int        // 累计出现次数(>=1)
	FirstTime string     // 首次出现的时间,格式 2006-01-02 15:04:05
	LastTime  string     // 最近一次出现的时间
	FilePath  string     // 已写入的 CSV 文件绝对路径
	LineNo    int64      // 已写入的行号(从 1 开始;1 是表头,2 起是数据)
	mu        sync.Mutex // 保护本 entry 的并发读写
}

// dedupCache 进程级去重缓存
// key 格式: "<level>\x00<content>";level 用 \x00 隔开,content 自身不会含 \x00
var dedupCache sync.Map

// recordHit 把一条重复日志登记到去重缓存;如果 level+content 已存在则返回旧 entry
//   - firstWrite = true: 该日志从未出现过,返回 nil + 由调用方执行首次写入
//   - firstWrite = false: 已有重复,返回已存在的 entry(调用方要更新计数/时间)
//
// 调用方在写文件前必须先调本函数拿到决策,避免「先写文件再发现重复」导致漏写。
func recordHit(level, content string) (existing *dedupEntry, firstWrite bool) {
	key := level + "\x00" + content
	now := time.Now().Format("2006-01-02 15:04:05")

	if v, ok := dedupCache.Load(key); ok {
		entry := v.(*dedupEntry)
		entry.mu.Lock()
		entry.Count++
		entry.LastTime = now
		entry.mu.Unlock()
		return entry, false
	}

	// LoadOrStore 处理并发首次写入:只有一个 goroutine 能写入成功,其他人读到的也是同一个 entry
	newEntry := &dedupEntry{
		Count:     1,
		FirstTime: now,
		LastTime:  now,
	}
	actual, loaded := dedupCache.LoadOrStore(key, newEntry)
	entry := actual.(*dedupEntry)
	if loaded {
		// 别人先到了,沿用别人的 entry;自己的 newEntry 丢弃
		entry.mu.Lock()
		entry.Count++
		entry.LastTime = now
		entry.mu.Unlock()
		return entry, false
	}
	// 自己抢到了首次位
	return nil, true
}

// setEntryLocation 首次写入成功后,把文件路径+行号回填到 entry
// 让后续重复日志能定位到要覆写的那一行
// key 必须传入,因为首次写入时 entry 是 nil,需要从 dedupCache 反查回 entry
func setEntryLocation(key, filePath string, lineNo int64) {
	v, ok := dedupCache.Load(key)
	if !ok {
		return
	}
	entry := v.(*dedupEntry)
	entry.mu.Lock()
	entry.FilePath = filePath
	entry.LineNo = lineNo
	entry.mu.Unlock()
}

// formatDedupPrefix 生成日志内容前缀 "[*N,最近时间]"
// 例: "[*5,最近2026-08-19 14:36:56] "
// 仅在 Count>=2 时才有意义;Count==1 仍返回空,首次写入不需要前缀
func formatDedupPrefix(count int, lastTime string) string {
	if count <= 1 {
		return ""
	}
	return "[*" + itoa(count) + ",最近" + lastTime + "] "
}

// itoa 小工具,避免引入 strconv 的额外 import 开销(实际差别极小,这里只是显式表达)
// 计数最多 6 位数,足够
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	buf := make([]byte, 0, 8)
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}
	return string(buf)
}
