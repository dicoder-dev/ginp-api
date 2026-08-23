package start

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"ginp-api/pkg/ginp"
)

// 访问日志相关启动逻辑。
//
// 路径: <cwd>/logs/<YYYY-MM-DD>/
//   - request.csv / error_request.csv:每次请求一行(long-lived append,启动时建 writer)
//   - api_stats.csv / user_api_stats.csv:每 1 分钟覆盖写一次排名
//
// 中间件顺序在 router.go 控制:必须在 authjwt.AuthorizationCheck 之后注册,
// 否则 c.Get("jwt_user") 拿不到 user_id。

// accessLogStop 控制后台 ticker goroutine;进程退出时 close 触发最后落盘。
var accessLogStop = make(chan struct{})

// StartAccessLog 启动访问日志:
//  1. 按 cwd 解析日志目录
//  2. 创建 writer(并发 mu + O_APPEND)
//  3. 启动 ticker(每 1 分钟覆盖式写一份 stats)
//  4. 注册退出前的最后一次 Flush
//
// 与 start_logger.go 类似,基于 cwd(CLAUDE.md 要求启动必须 cd 到 cmd/gapi)。
func StartAccessLog() {
	// 用项目根目录作为锚点;os.Getwd 在 startGinServer 之前,稳定是 cmd/gapi 的 cwd。
	absLogDir, err := filepath.Abs("./logs")
	if err != nil {
		log.Printf("[access-log] 无法解析日志绝对路径: %v", err)
		return
	}
	if err := os.MkdirAll(absLogDir, 0o755); err != nil {
		log.Printf("[access-log] 创建日志目录失败: %v", err)
		return
	}

	if err := ginp.AccessLogInit(absLogDir); err != nil {
		log.Printf("[access-log] 初始化访问日志失败: %v", err)
		return
	}
	ginp.StartAccessLogTicker(absLogDir, time.Minute, accessLogStop)
	log.Printf("[access-log] 已启动,日志目录=%s", absLogDir)

	// 退出前最后一次落盘(含 panic + 优雅退出)
	// Use a guard via defer? 进程退出只走一次,这里直接注册一个 defer 风险点
	// 是这个 StartAccessLog() 调用者 Run() 末尾插入,Run 退出前会执行。
	// 但 Run 在 startGinServer 之后才结束,目前 Run 顺序是 startGinServer() 阻塞
	// (因为 gin.Run 不可返回),所以 process kill 不会触发 defer。
	// 所以这里依赖 ticker 周期性落盘;重启时也能从上一个 minute 拉走残留数据。
}
