package router

import (
	"ginp-api/pkg/ginp"

	"github.com/gin-gonic/gin"
)

func Register(r *gin.Engine) {

	//1.------------中间件---------------
	//跨域设置
	r.Use(ginp.CORSMiddleware())

	//请求日志记录
	r.Use(ginp.LoggingMiddleware())

	//全量访问日志(request.csv / error_request.csv / stats)
	//user_id 兜底从 Authorization Bearer token 解析;若上游有 authjwt 中间件
	//(放在 LoggingMiddleware 之后,AccessLogMiddleware 之前),c.Get("jwt_user")
	//会被优先使用。
	r.Use(ginp.AccessLogMiddleware())

	//登录鉴权检验
	// r.Use(ginp.RegisterHandler(AuthorizationCheck))

	//权限验证
	// r.Use(ginp.ConvHandler(permissionCheck))

	//2.-----------------路由注册---------------
	// InitRouters()          //路由定义
	ginp.RegisterRouter(r) //注册路由

	//注册公共视图路由
	//registerRouter(r, PublicViewRoutes)

}
