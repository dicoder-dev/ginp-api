package start

// 程序入口
func Run() {
	startDB()
	initOptions()
	startTask()      //启动定时任务
	StartAccessLog() //启动访问日志(request.csv / api_stats / ticker)
	startGinLogger() //启动日志
	startGinServer() //启动http服务
}
