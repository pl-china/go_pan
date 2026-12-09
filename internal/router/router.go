package router

import (
	"time"

	"go_pan/internal/app"
	v1 "go_pan/internal/controllers/v1"
	"go_pan/internal/middlewares"

	"github.com/gin-gonic/gin"
)

// RegisterV1 注册 v1 版本下的全部 HTTP 路由。
func RegisterV1(engine *gin.Engine, services app.ServiceContainer) {
	userController := v1.NewUserController(services.UserService)
	fileController := v1.NewFileController(services.FileService, services.UserService)

	v1Group := engine.Group("go-pan/v1")

	public := v1Group.Group("/public")
	public.Use(middlewares.RequestTimeout(5 * time.Second))
	public.POST("/reg", userController.Reg)
	public.POST("/login", userController.Login)
	public.POST("/refresh", userController.Refresh)

	auth := middlewares.JWTAuth(services.UserService)
	shortprivate := v1Group.Group("")
	shortprivate.Use(middlewares.RequestTimeout(5 * time.Second))
	shortprivate.Use(auth)
	shortprivate.POST("/user/:uid", userController.GetUserInfoById)
	shortprivate.POST("/user/signout", userController.SignOut)
	//单独设置超时时间
	longprivate := v1Group.Group("")
	longprivate.Use(middlewares.RequestTimeout(2 * time.Minute))
	longprivate.Use(auth)

	longprivate.POST("/upload/before", fileController.BeforeUploadFile)

	longprivate.POST("/upload", fileController.UploadFile)
	longprivate.GET("/getmyfiles", fileController.GetMyFiles)
	longprivate.GET("/download/:fid", fileController.DownLoadMyFile)
}
