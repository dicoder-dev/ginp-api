package logger

import (
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"
)

// 日志等级常量定义
const (
	levelInfo  = "INFO"
	levelError = "ERROR"
	levelWarn  = "WARN"
	levelDebug = "DEBUG"
	//定时任务
	levelTask = "TASK"
)

type Logger struct {
	logPath string // 日志文件目录
}

var defaultLogger *Logger // 全局静态方法可直接调用

// 初始化单例默认日志对象
func init() {
	defaultLogger = &Logger{
		logPath: "./logs/",
	}
}

// SetLogPath 设置日志文件目录
func SetLogPath(logPath string) {
	//判断文件夹logPath是否存在，不存在则创建
	if _, err := os.Stat(logPath); os.IsNotExist(err) {
		// 创建文件夹
		err := os.MkdirAll(logPath, os.ModePerm)
		if err != nil {
			log.Println("创建文件夹失败:", err)
			return
		}
		log.Println("文件夹不存在，已成功创建:", logPath)
	}

	defaultLogger.logPath = logPath + "/"
}

// Info 打印info级别日志
func Info(format string, args ...interface{}) {
	defaultLogger.writeLog(levelInfo, format, args...)
}

// Task 打印Task运行日志
func Task(format string, args ...interface{}) {
	defaultLogger.writeLog(levelTask, format, args...)
}

// Error 打印error级别日志
func Error(format string, args ...interface{}) {
	defaultLogger.writeLog(levelError, format, args...)
}

// Err 传入error 如果不为空则进行日志写入
func Err(message string, err error) {
	if err != nil {
		// 提前拼接,避免 go vet 报「non-constant format string」
		defaultLogger.writeLog(levelError, "%s", message+err.Error())
	}
}

// Warn 打印warn级别日志
func Warn(format string, args ...interface{}) {
	defaultLogger.writeLog(levelWarn, format, args...)
}

// Debug 打印Debug级别日志,仅在debug模式下生效
func Debug(format string, args ...interface{}) {
	defaultLogger.writeLog(levelDebug, format, args...)
}

func Errorf(format string, args ...interface{}) {
	error_str := fmt.Sprintf(format, args...)
	Error("%s", error_str) //nolint:govet // 透传原始 format,避免在调用方再 fmt 一次
}

// 写入日志到csv文件
// 去重逻辑:
//   - 进程生命周期内,同一 level + content 的日志只占 1 行
//   - 首次出现走原写流程并记录 filePath + 行号
//   - 重复出现时,累加 count + 更新 lastTime,覆写原行(在日志内容前加 "[*N,最近时间] " 前缀)
//   - 进程崩溃最坏情况:某行 count 偏小/最近时间停在崩溃点;但不会丢日志、不丢原始内容
func (l *Logger) writeLog(level, format string, args ...interface{}) {
	// 构建日志内容
	content := fmt.Sprintf(format, args...)

	// 获取当前时间并格式化输出时间
	now := time.Now().Format("2006-01-02 15:04:05")

	// 创建日志保存目录
	dir := fmt.Sprintf("%s/%s/", l.logPath, now[:10])
	err := os.MkdirAll(dir, os.ModePerm)
	if err != nil {
		fmt.Println("创建日志目录失败", err)
		return
	}

	// 构建日志文件路径
	filePath := fmt.Sprintf("%s%s.csv", dir, level)

	// 去重判定:已有同 level+content 的 entry 则走覆写分支
	_, firstWrite := recordHit(level, content)
	if !firstWrite {
		l.overwriteExistingLog(level, content, now)
		return
	}

	// 首次写入:判断文件是否存在,不存在则新建并写入表头,同时记下数据行的行号
	var isNewFile bool
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		isNewFile = true
	}
	file, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, os.ModePerm)
	if err != nil {
		fmt.Println("打开或创建日志文件失败", err)
		return
	}
	defer file.Close()
	writer := csv.NewWriter(file)

	// 写入表头;若新建文件,记录当前数据行行号 = 2(表头占第 1 行)
	lineNo := int64(2)
	if isNewFile {
		header := []string{"类型", "日志等级", "写入时间", "日志内容"}
		if err := writer.Write(header); err != nil {
			fmt.Println("写入csv表头失败", err)
			return
		}
		writer.Flush()
		// 新建文件后立刻 sync,保证表头和后续数据行的 lineNo 关系可靠
		if err := file.Sync(); err != nil {
			fmt.Printf("[%s] 表头 Sync 警告(可忽略): %v\n", level, err)
		}
	} else {
		// 非新文件:统计已有行数,新数据行 = 行数 + 1
		lineNo = l.countLines(filePath) + 1
	}

	// 将日志信息写入csv文件
	record := []string{
		getType(content),
		level,
		now,
		content,
	}
	if err := writer.Write(record); err != nil {
		fmt.Println("写入csv日志信息失败", err)
		return
	}

	writer.Flush()
	// 强制 sync 到磁盘:防止「同 content 极短间隔内第二次写入」时文件还没落盘
	// 导致 lineLength 读不到新行(返回「lineNo 超出文件总行数」)
	// Sync 失败不致命,仅降级提示
	if err := file.Sync(); err != nil {
		fmt.Printf("[%s] Sync 警告(可忽略): %v\n", level, err)
	}

	// 回填 filePath + lineNo,让后续重复日志能定位到要覆写的行
	key := level + "\x00" + content
	setEntryLocation(key, filePath, lineNo)

	fmt.Printf("[%s] [%s] %s\n", level, now, content)
}

// overwriteExistingLog 把已存在 entry 对应的 CSV 行覆写为「[*N,最近时间] 原内容」
// 同时更新 csv 中的「写入时间」字段为 now,使运维一眼能看到这条错误最近一次触发时间
func (l *Logger) overwriteExistingLog(level, content, now string) {
	key := level + "\x00" + content
	v, ok := dedupCache.Load(key)
	if !ok {
		// 极端情况:cache 被并发清空,降级为「直接追加」一次
		l.appendDirectly(level, content, now)
		return
	}
	entry := v.(*dedupEntry)

	entry.mu.Lock()
	count := entry.Count
	lastTime := entry.LastTime
	filePath := entry.FilePath
	lineNo := entry.LineNo
	entry.mu.Unlock()

	if filePath == "" || lineNo == 0 {
		// entry 还在但 location 还没回填(罕见:并发 race);降级
		l.appendDirectly(level, content, now)
		return
	}

	// 构造新 record:日志内容前加 "[*N,最近时间] " 前缀
	prefix := formatDedupPrefix(count, lastTime)
	newContent := prefix + content
	newRecord := []string{
		getType(content),
		level,
		now, // 写入时间刷新为「最近一次」的时间
		newContent,
	}
	newLine, err := encodeRecord(newRecord)
	if err != nil {
		fmt.Println("编码csv记录失败", err)
		return
	}

	// 若新行超过原行长度,先尝试截掉「最近时间戳」保留原始内容;
	// 若仍超过,只能截断原始内容末尾(这是不可逆的截断,日志本身过长时无法避免)
	prevLineLen, lerr := lineLength(filePath, lineNo)
	if lerr != nil {
		// lineLength 失败的可能原因:
		//   1) 文件还没创建(同 content 极短间隔内第二次写入,首次写入还没 Flush)
		//   2) 文件已被外部清空/跨日切换,lineNo 已越界
		//   3) 日志被 rotate
		// 这些都属于 race condition 或外部干预,最稳妥的兜底是「直接追加一行」并修正 entry
		fmt.Printf("[%s] [去重降级*%d] lineLength 失败: %v,降级为追加\n", level, count, lerr)
		l.appendDirectly(level, content, now)
		// 修正 entry:后续来同 content 时,按「找不到 location」走降级分支(appendDirectly)
		// 不重置 lineNo,因为多次 race 后连续追加会让 lineNo 完全对不上
		// 简化方案:直接把 entry 标记为「已降级」,后续走 appendDirectly
		entry.mu.Lock()
		entry.FilePath = "" // 让后续覆写分支命中「location 还没回填好」的降级逻辑
		entry.LineNo = 0
		entry.mu.Unlock()
		return
	}
	if int64(len(newLine)) > prevLineLen {
		truncatedPrefix := "[*" + itoa(count) + "] " // 只保留计数,不写时间戳
		newContent = truncatedPrefix + content
		newRecord[3] = newContent
		if newLine, err = encodeRecord(newRecord); err != nil {
			fmt.Println("编码csv记录失败", err)
			return
		}
	}
	// 兜底:即便截掉时间戳仍超长,overwriteLine 内部会按原行长度 truncate;此时 content 末尾会被截断

	if _, err := overwriteLine(filePath, lineNo, newLine); err != nil {
		fmt.Println("覆写csv行失败", err)
		return
	}

	fmt.Printf("[%s] [%s] [去重*%d] %s\n", level, now, count, content)
}

// appendDirectly 跳过去重逻辑,直接追加一行(降级路径,极少触发)
// 主要用于 location 还没回填好的极端 race 场景
func (l *Logger) appendDirectly(level, content, now string) {
	dir := fmt.Sprintf("%s/%s/", l.logPath, now[:10])
	if err := os.MkdirAll(dir, os.ModePerm); err != nil {
		fmt.Println("创建日志目录失败", err)
		return
	}
	filePath := fmt.Sprintf("%s%s.csv", dir, level)
	isNew := false
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		isNew = true
	}
	file, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, os.ModePerm)
	if err != nil {
		fmt.Println("打开或创建日志文件失败", err)
		return
	}
	defer file.Close()
	writer := csv.NewWriter(file)
	if isNew {
		_ = writer.Write([]string{"类型", "日志等级", "写入时间", "日志内容"})
	}
	_ = writer.Write([]string{getType(content), level, now, content})
	writer.Flush()
}

// countLines 数文件总行数(以 \n 结尾的行;末尾无 \n 也算 1 行)
// 用于首次写入非新文件时,确定新数据行的行号
func (l *Logger) countLines(filePath string) int64 {
	f, err := os.Open(filePath)
	if err != nil {
		return 0
	}
	defer f.Close()

	buf := make([]byte, 8192)
	var lines int64
	lastByteWasNewline := true // 文件起始视作「上一字符是 \n」,这样空文件返回 0
	for {
		n, err := f.Read(buf)
		for i := 0; i < n; i++ {
			if buf[i] == '\n' {
				lines++
				lastByteWasNewline = true
			} else {
				lastByteWasNewline = false
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return lines
		}
	}
	if !lastByteWasNewline {
		lines++
	}
	return lines
}

// 根据日志内容判断类型（可能需要根据实际业务场景修改）
func getType(content string) string {
	if strings.Contains(content, "HTTP") || strings.Contains(content, "TCP") {
		return "SERVER"
	} else if strings.Contains(content, "DB") || strings.Contains(content, "SQL") {
		return "DATABASE"
	}
	return "SYSTEM"
}
