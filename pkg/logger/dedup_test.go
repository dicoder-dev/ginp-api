package logger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// resetForTest 清空全局缓存,避免不同测试间相互影响
// 注意:仅在单线程测试中使用;并发场景下应使用 sync.Map.Clear()
func resetForTest() {
	dedupCache.Range(func(k, v any) bool {
		dedupCache.Delete(k)
		return true
	})
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取文件失败: %v", err)
	}
	s := strings.TrimRight(string(data), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func todayDir(tmp string) string {
	return filepath.Join(tmp, time.Now().Format("2006-01-02"))
}

func TestDedup_SameContentCollapses(t *testing.T) {
	resetForTest()
	tmp := t.TempDir()
	SetLogPath(tmp)

	// 同一内容连续 5 次
	for i := 0; i < 5; i++ {
		Error("[upstream-dispatcher] task=TASK-abc self submit failed: 400")
	}

	csvPath := filepath.Join(todayDir(tmp), "ERROR.csv")
	lines := readLines(t, csvPath)
	// 期望:1 行表头 + 1 行数据 = 2 行
	if len(lines) != 2 {
		t.Fatalf("期望 2 行(表头+1条合并),实际 %d 行:\n%s", len(lines), strings.Join(lines, "\n"))
	}

	// 验证数据行包含「[*5」合并前缀
	// 注:若新行比原行长,前缀中的「最近时间戳」会被截掉以保留原始内容(参见 logger.go truncate 逻辑)
	// 测试 content 较长,即使去掉时间戳仍可能超出原行长度,content 末尾会被截断
	data := lines[1]
	if !strings.Contains(data, "[*5") {
		t.Errorf("数据行缺少合并前缀: %s", data)
	}
	if !strings.Contains(data, "self submit failed") {
		t.Errorf("数据行缺少原始内容前缀: %s", data)
	}
}

func TestDedup_DifferentContentSeparateLines(t *testing.T) {
	resetForTest()
	tmp := t.TempDir()
	SetLogPath(tmp)

	Error("error A")        // 第 1 条
	Error("error B")        // 第 2 条(独立)
	Error("error A")        // 第 3 条 = 与第 1 条相同,应合并(此时文件共 3 条数据行)
	Error("error C")        // 第 4 条(独立)

	csvPath := filepath.Join(todayDir(tmp), "ERROR.csv")
	lines := readLines(t, csvPath)
	// 期望:表头 + A(合并 2 次) + B + C = 4 行
	if len(lines) != 4 {
		t.Fatalf("期望 4 行,实际 %d 行:\n%s", len(lines), strings.Join(lines, "\n"))
	}
}

func TestDedup_DifferentLevelsIndependent(t *testing.T) {
	resetForTest()
	tmp := t.TempDir()
	SetLogPath(tmp)

	Error("same content here")
	Warn("same content here") // 不同 level 不应合并
	Info("same content here")

	dir := todayDir(tmp)

	eLines := readLines(t, filepath.Join(dir, "ERROR.csv"))
	wLines := readLines(t, filepath.Join(dir, "WARN.csv"))
	iLines := readLines(t, filepath.Join(dir, "INFO.csv"))

	if len(eLines) != 2 || len(wLines) != 2 || len(iLines) != 2 {
		t.Fatalf("各 level 应独立各占 1 行: ERROR=%d WARN=%d INFO=%d",
			len(eLines), len(wLines), len(iLines))
	}
}

func TestOverwriteLine_PadsToOriginalLength(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "test.csv")
	// 写 3 行,每行长度不同
	original := "short\nmedium line here\nlong line content here that is much longer\n"
	if err := os.WriteFile(path, []byte(original), 0644); err != nil {
		t.Fatal(err)
	}

	// 覆写第 2 行(长度 17 含 \n),新内容 "tiny\n" 5 字节;padding 在尾部填空格
	newLine := []byte("tiny\n")
	n, err := overwriteLine(path, 2, newLine)
	if err != nil {
		t.Fatal(err)
	}
	if int(n) != len("medium line here\n") {
		t.Errorf("覆写长度不匹配: got %d want %d", n, len("medium line here\n"))
	}

	got, _ := os.ReadFile(path)
	// newLine="tiny\n" 5 字节,原行 17 字节,padded = "tiny\n" + 12 空格
	want := "short\ntiny\n            long line content here that is much longer\n"
	if string(got) != want {
		t.Errorf("覆写结果不符:\ngot:  %q\nwant: %q", string(got), want)
	}
}

func TestRecordHit_BasicCounter(t *testing.T) {
	resetForTest()

	// 首次
	e, first := recordHit("ERROR", "msg1")
	if !first || e != nil {
		t.Fatalf("首次应为 firstWrite=true existing=nil, got first=%v e=%v", first, e)
	}

	// 第二次
	e2, first2 := recordHit("ERROR", "msg1")
	if first2 || e2 == nil {
		t.Fatalf("第二次应为 firstWrite=false existing!=nil")
	}
	if e2.Count != 2 {
		t.Errorf("Count 应为 2, got %d", e2.Count)
	}

	// 不同内容
	e3, first3 := recordHit("ERROR", "msg2")
	if !first3 || e3 != nil {
		t.Fatalf("不同内容应视为首次")
	}
}

func TestFormatDedupPrefix(t *testing.T) {
	cases := []struct {
		count int
		want  string
	}{
		{1, ""},
		{2, "[*2,最近2026-08-19 14:36:56] "},
		{5, "[*5,最近2026-08-19 14:36:56] "},
		{123, "[*123,最近2026-08-19 14:36:56] "},
	}
	for _, c := range cases {
		got := formatDedupPrefix(c.count, "2026-08-19 14:36:56")
		if got != c.want {
			t.Errorf("count=%d: got %q want %q", c.count, got, c.want)
		}
	}
}

// TestDedup_LineNoOutOfRange_FallbackToAppend 模拟「lineNo 超出文件总行数」场景
// 期望:不 panic,不报错,而是降级为 appendDirectly,并清空 entry.Location 让后续也走降级
func TestDedup_LineNoOutOfRange_FallbackToAppend(t *testing.T) {
	resetForTest()
	tmp := t.TempDir()
	SetLogPath(tmp)

	// 首次写入
	Error("error X")
	// 第二次同 content,但人为把 lineNo 改到超大值(模拟文件被 rotate / race)
	key := "ERROR\x00error X"
	v, ok := dedupCache.Load(key)
	if !ok {
		t.Fatal("entry 应已存在")
	}
	entry := v.(*dedupEntry)
	entry.mu.Lock()
	entry.LineNo = 99999 // 远超实际行数
	entry.mu.Unlock()

	// 第二次同 content:应降级为追加,而不是 return
	Error("error X")

	csvPath := filepath.Join(todayDir(tmp), "ERROR.csv")
	lines := readLines(t, csvPath)
	// 期望:表头 + 首次 + 降级追加 = 3 行
	if len(lines) != 3 {
		t.Fatalf("期望 3 行(表头+首次+降级追加),实际 %d 行:\n%s", len(lines), strings.Join(lines, "\n"))
	}

	// 验证后续第三次还能正常写(降级 entry 的 location 已清空)
	Error("error X")
	lines = readLines(t, csvPath)
	if len(lines) != 4 {
		t.Fatalf("第三次后应 4 行,实际 %d 行", len(lines))
	}
}

// TestDebug_GoesToDebugFile 验证 Debug 不再误写 WARN.csv
func TestDebug_GoesToDebugFile(t *testing.T) {
	resetForTest()
	tmp := t.TempDir()
	SetLogPath(tmp)

	Debug("debug info here")

	dir := todayDir(tmp)
	warnPath := filepath.Join(dir, "WARN.csv")
	debugPath := filepath.Join(dir, "DEBUG.csv")

	if _, err := os.Stat(warnPath); !os.IsNotExist(err) {
		t.Errorf("Debug 不应写到 WARN.csv")
	}
	if _, err := os.Stat(debugPath); err != nil {
		t.Errorf("Debug 应写到 DEBUG.csv,实际未生成: %v", err)
	}
}
