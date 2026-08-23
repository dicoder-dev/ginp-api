package ginp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// AccessLogMiddleware 全量请求日志中间件。
//
// 设计目标:
//   - 记录每个请求的 12 列详情到 logs/<date>/request.csv
//   - status>=400 或响应体 code != 1 时同步写 error_request.csv
//   - 累加接口/user 调用次数到 stats
//
// 关键设计:
//   - 用 bodyRecorder 包 c.Writer 缓存响应体(透传 http.Flusher 给 SSE)
//   - 仅在 Content-Type=application/json 且 Content-Length<=1MB 时缓存请求体
//   - multipart/form-data 流式 / SSE / 大文件全部跳过,字段写 "-" 或 "[stream]"
//   - user_id 兜底:从 c.Get("jwt_user") → map["id"] 拿;失败时 base64 decode Authorization
//
// 注意:必须插在 authjwt.AuthorizationCheck 之后,否则 jwt_user 还没注入。
func AccessLogMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		startTime := time.Now()

		// 1. 决定要不要 cache 请求体
		var reqBody []byte
		ct := c.GetHeader("Content-Type")
		contentLen := c.Request.ContentLength
		skipReqBody := false
		if isStreamLike(ct, contentLen) {
			skipReqBody = true
		} else if !strings.Contains(ct, "application/json") || contentLen > 1<<20 {
			// 非 json 或 > 1MB 一律跳(只省一次 ReadAll)
			skipReqBody = true
		} else if c.Request.Body != nil {
			buf, err := io.ReadAll(c.Request.Body)
			if err == nil {
				reqBody = buf
				// 重要:塞回去,handler 才能 ShouldBindJSON 拿到
				c.Request.Body = io.NopCloser(bytes.NewReader(buf))
			}
		}

		// 2. 包 c.Writer 缓存响应体
		rec := &bodyRecorder{ResponseWriter: c.Writer, headers: c.Writer.Header()}
		c.Writer = rec

		// 3. 让 handler 跑
		c.Next()

		// 4. 提取 12 列
		status := c.Writer.Status()
		if status == 0 {
			// 中间件提前 abort 的,兜底 200(其实不会发生)
			status = 200
		}
		auth := c.GetHeader("Authorization") != ""
		userID := resolveUserID(c)

		// 5. 响应体处理:SSE 大小写 [stream];否则按截断策略
		var respBodyCell string
		if rec.streaming {
			respBodyCell = "[stream]"
		} else if skipReqBody && c.Request.ContentLength > 1<<20 {
			// 大文件请求 + 任意响应,响应体可能也很大,标记
			respBodyCell = "[skipped]"
		} else {
			respBodyCell = truncateBody(rec.body.Bytes())
		}

		reqBodyCell := "-"
		if skipReqBody {
			reqBodyCell = "-"
		} else if !isStreamLike(ct, contentLen) {
			reqBodyCell = truncateBody(reqBody)
		}

		latencyMS := float64(time.Since(startTime).Microseconds()) / 1000.0

		fields := []string{
			time.Now().Format("2006-01-02 15:04:05"),
			c.Request.Method,
			c.Request.URL.Path,
			itoa(status),
			c.ClientIP(),
			itoa(int(userID)),
			truncateString(c.GetHeader("User-Agent"), 256),
			c.GetHeader("Referer"),
			boolToStr(auth),
			ftoa(latencyMS),
			reqBodyCell,
			respBodyCell,
		}

		// 6. 错误判定:status>=400 或 解析响应体 code 字段 != 1
		isError := status >= 400
		if !isError && !rec.streaming && len(rec.body.Bytes()) > 0 && len(rec.body.Bytes()) <= maxBodyFieldLen {
			var probe struct {
				Code json.RawMessage `json:"code"`
			}
			if err := json.Unmarshal(rec.body.Bytes(), &probe); err == nil && len(probe.Code) > 0 {
				codeNum, ok := decodeJSONNumber(probe.Code)
				if ok && codeNum != 1 {
					isError = true
				}
				// 非数字 code 不做错误判定(后端自定义字符串)
			}
		}

		RecordAccessLog(fields, isError)

		// stats 累加(含错误的也算,跟参考项目一致)
		if !isStreamLike(ct, contentLen) {
			AccessLogStats().Record(c.Request.Method, c.Request.URL.Path, userID)
		}
	}
}

// bodyRecorder 包装 gin.ResponseWriter,缓存响应体供 middleware 读取;
// 同时透传 http.Flusher / Hijacker,避免 SSE/WebSocket 中断。
type bodyRecorder struct {
	gin.ResponseWriter
	headers   http.Header
	body      bytes.Buffer
	streaming bool
	status    int
	wroteHead bool
}

func (r *bodyRecorder) Header() http.Header {
	if r.headers == nil {
		r.headers = http.Header{}
	}
	return r.headers
}

func (r *bodyRecorder) Write(b []byte) (int, error) {
	if !r.wroteHead {
		// 自动 WriteHeader(200);记录 status 仅为读 c.Writer.Status() 兜底
		r.status = 200
		r.wroteHead = true
	}
	// SSE/流式:不缓存,只透传
	if r.shouldStream() {
		r.streaming = true
		return r.ResponseWriter.Write(b)
	}
	// 控制 buffer 上限,避免单次响应 OOM
	if r.body.Len()+len(b) <= maxBodyFieldLen*4 {
		r.body.Write(b)
	} else {
		r.streaming = true
	}
	return r.ResponseWriter.Write(b)
}

func (r *bodyRecorder) WriteString(s string) (int, error) {
	return r.Write([]byte(s))
}

func (r *bodyRecorder) WriteHeader(code int) {
	if !r.wroteHead {
		r.status = code
		r.wroteHead = true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *bodyRecorder) Status() int {
	if r.status != 0 {
		return r.status
	}
	return r.ResponseWriter.Status()
}

// shouldStream 判定是否走流式:Content-Type: text/event-stream;或 header 标记 X-Stream: 1
func (r *bodyRecorder) shouldStream() bool {
	ct := r.Header().Get("Content-Type")
	if strings.Contains(ct, "text/event-stream") {
		return true
	}
	if strings.EqualFold(r.Header().Get("X-Stream"), "1") {
		return true
	}
	return false
}

// Flush 透传(gin 默认实现 http.Flusher)。
func (r *bodyRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// isStreamLike 判定请求能不能 cache body。
func isStreamLike(contentType string, contentLength int64) bool {
	if strings.HasPrefix(contentType, "multipart/form-data") {
		return true
	}
	if strings.HasPrefix(contentType, "application/octet-stream") {
		return true
	}
	// SSE 客户端通常不显式设置 Accept,这里是请求,不影响,跳过
	_ = contentLength
	return false
}

// resolveUserID 优先 c.Get("jwt_user")["id"];失败时 base64 decode Authorization。
// 安全:authjwt 中间件验过签名,这是日志用途,不再二次校验。
func resolveUserID(c *gin.Context) uint {
	// 1. 优先 ctx 上 jwt_user
	if anyVal, exists := c.Get("jwt_user"); exists {
		if m, ok := anyVal.(map[string]any); ok {
			if id := toUint(m["id"]); id > 0 {
				return id
			}
		}
	}

	// 2. 兜底:Authorization Bearer <token> → split 第二段 base64 decode
	auth := c.GetHeader("Authorization")
	const prefix = "Bearer "
	if !strings.HasPrefix(auth, prefix) {
		return 0
	}
	token := strings.TrimPrefix(auth, prefix)
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return 0
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		// 兼容 padding 模式
		payload, err = base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			return 0
		}
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		return 0
	}
	return toUint(claims["id"])
}

func toUint(v any) uint {
	switch n := v.(type) {
	case float64:
		if n > 0 {
			return uint(n)
		}
	case int:
		if n > 0 {
			return uint(n)
		}
	case int64:
		if n > 0 {
			return uint(n)
		}
	case uint:
		return n
	case uint64:
		return uint(n)
	case string:
		// 兜底字符串数字(json.Number 落进 map 时通常是 float64)
		if f, err := strconv.ParseFloat(n, 64); err == nil && f > 0 {
			return uint(f)
		}
	}
	return 0
}

func truncateString(s string, n int) string {
	if len(s) == 0 {
		return "-"
	}
	if len(s) <= n {
		return s
	}
	return s[:n] + "...(截断,原长度=" + fmtInt(len(s)) + ")"
}

func itoa(n int) string {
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
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func ftoa(f float64) string {
	// 保留 3 位小数,避免过多尾巴
	// 直接用 %g 兜底,实际 stdout 不需要精度
	if f == 0 {
		return "0.000"
	}
	// 用 sprintf:负数 / 整数 / 小数都覆盖
	whole := int(f)
	frac := int((f - float64(whole)) * 1000)
	if frac < 0 {
		frac = -frac
	}
	// 4 位补零
	if frac >= 1000 {
		whole++
		frac -= 1000
	}
	if f < 0 && whole == 0 {
		return "-0." + padLeft(itoa(frac), 3)
	}
	return itoa(whole) + "." + padLeft(itoa(frac), 3)
}

func padLeft(s string, n int) string {
	for len(s) < n {
		s = "0" + s
	}
	return s
}

func boolToStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// decodeJSONNumber 把 json.RawMessage 解析成 float64;空、非数字返回 false。
func decodeJSONNumber(raw json.RawMessage) (float64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return f, true
	}
	// 字符串数字("1"):token 业务码也是数字,兼容
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			return v, true
		}
	}
	return 0, false
}
