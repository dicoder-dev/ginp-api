package start

import (
	"io"
	"log"
	"os"
	"time"

	"github.com/gin-gonic/gin"
)

func startGinLogger() {
	// 按日期建立子目录(基于进程 cwd,相对路径稳定)
	// 日志文件名固定为 app.log,便于按天归档
	logDir := "logs/" + time.Now().Format("2006-01-02") + "/"
	if err := os.MkdirAll(logDir, os.ModePerm); err != nil {
		log.Fatalf("Failed to create log directory: %v", err)
	}

	logFile := logDir + "app.log"

	// 创建日志文件,追加模式写入
	f, _ := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)

	// 设置日志输出到文件
	gin.DefaultWriter = io.MultiWriter(f)

	log.SetOutput(io.MultiWriter(f, os.Stdout))
}
