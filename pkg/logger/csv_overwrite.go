package logger

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"os"
)

// overwriteLine 把 CSV 文件中第 lineNo 行(从 1 开始;1 是表头)的内容替换为 newLine
// newLine 必须以 \n 结尾;若 newLine 比原行短,用空格填充到原行长度(避免污染下一行)
//
// 设计要点:
//   - CSV 是文本行格式,行长度变化会破坏后续行的对齐
//   - 用空格 padding 是安全的,因为 CSV 字段是被引号包裹的,空格不会改变解析语义
//   - 若 newLine 比原行长,直接 truncate(避免数据错位)
//
// 返回:实际写入的字节数(error 时为 0)
func overwriteLine(filePath string, lineNo int64, newLine []byte) (int, error) {
	if lineNo < 1 {
		return 0, fmt.Errorf("lineNo 必须 >= 1")
	}
	if len(newLine) == 0 || newLine[len(newLine)-1] != '\n' {
		return 0, fmt.Errorf("newLine 必须以 \\n 结尾")
	}

	f, err := os.OpenFile(filePath, os.O_RDWR, 0)
	if err != nil {
		return 0, fmt.Errorf("打开文件失败: %w", err)
	}
	defer f.Close()

	// 单次扫描定位「第 lineNo 行」的 [start, end) 字节区间
	// 每扫到一个 \n,curLineNo++;lineNo-1 个 \n 之后的字节 = lineNo 行起点,
	// lineNo 个 \n 之后 = lineNo 行终点
	var lineStart, lineEnd int64 = 0, 0
	var foundTarget bool
	offset := int64(0)
	curLineNo := int64(0)
	buf := make([]byte, 4096)

	for {
		n, rerr := f.Read(buf)
		for i := 0; i < n; i++ {
			if buf[i] != '\n' {
				continue
			}
			curLineNo++
			endPos := offset + int64(i+1)
			if curLineNo == lineNo-1 {
				lineStart = endPos
			} else if curLineNo == lineNo {
				lineEnd = endPos
				foundTarget = true
			}
			if curLineNo > lineNo {
				break
			}
		}
		offset += int64(n)
		if foundTarget {
			break
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return 0, fmt.Errorf("读取文件失败: %w", rerr)
		}
	}

	if !foundTarget {
		return 0, fmt.Errorf("lineNo %d 超出文件总行数", lineNo)
	}
	// lineNo=1 时 lineStart 保持初始值 0,正确

	prevLineLen := lineEnd - lineStart
	if prevLineLen <= 0 {
		return 0, fmt.Errorf("lineNo %d 行长度异常: %d", lineNo, prevLineLen)
	}

	// 准备 newLine:若短于原行用空格填充到原行长度
	padded := make([]byte, prevLineLen)
	nl := int64(len(newLine))
	if nl > prevLineLen {
		copy(padded, newLine[:prevLineLen])
		padded[prevLineLen-1] = '\n'
	} else {
		copy(padded, newLine)
		for i := nl; i < prevLineLen; i++ {
			padded[i] = ' '
		}
	}

	if _, err := f.WriteAt(padded, lineStart); err != nil {
		return 0, fmt.Errorf("覆写失败: %w", err)
	}
	return int(prevLineLen), nil
}

// encodeRecord 把 record 编码为单行 CSV bytes(含尾随 \n)
// 用 csv.Writer 写到 bytes.Buffer,确保引号/转义/换行处理正确
func encodeRecord(record []string) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write(record); err != nil {
		return nil, err
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	b := buf.Bytes()
	// csv.Writer 默认会写入 \n;但 Windows 下可能写 \r\n;统一替换
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	// 确保以 \n 结尾
	if len(b) == 0 || b[len(b)-1] != '\n' {
		b = append(b, '\n')
	}
	return b, nil
}

// lineLength 返回文件中第 lineNo 行的字节长度(含尾随 \n);lineNo 从 1 开始
// 主要给调用方用于「提前判断新行是否超过原行长度」
func lineLength(filePath string, lineNo int64) (int64, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	offset := int64(0)
	curLineNo := int64(0)
	var lineStart int64 = 0
	buf := make([]byte, 4096)
	for {
		n, rerr := f.Read(buf)
		for i := 0; i < n; i++ {
			if buf[i] == '\n' {
				curLineNo++
				if curLineNo == lineNo-1 {
					lineStart = offset + int64(i+1)
				}
				if curLineNo == lineNo {
					return offset + int64(i+1) - lineStart, nil
				}
			}
		}
		offset += int64(n)
		if rerr == io.EOF {
			return 0, fmt.Errorf("lineNo %d 超出文件总行数", lineNo)
		}
		if rerr != nil {
			return 0, rerr
		}
	}
}
