package internal

import (
	"time"

	v1 "go_pan/internal/controllers/v1"
	"go_pan/internal/middlewares"
	"go_pan/internal/repositories"
	"go_pan/internal/services"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type factory struct {
	db       *gorm.DB
	repos    RepoContainer
	services ServiceContainer
}

func NewFactory(db *gorm.DB) *factory {
	return &factory{db: db}
}

type ServiceContainer struct {
	UserService services.UserService
	FileService services.FileService
}

type RepoContainer struct {
	UserRepo    repositories.UserRepository
	SessionRepo repositories.SessionRepository
	FileRepo    repositories.FileRepository
}

func (f *factory) initRepo() {
	f.repos = RepoContainer{
		UserRepo:    repositories.NewUserRepo(f.db),
		SessionRepo: repositories.NewSessionRepo(f.db),
		FileRepo:    repositories.NewFileRepo(f.db),
	}
}

func (f *factory) InitService() error {
	f.initRepo()
	userService, err := services.NewUserService(f.repos.UserRepo, f.repos.SessionRepo)
	if err != nil {
		return err
	}
	fileService, err := services.NewFileService(f.repos.FileRepo)
	if err != nil {
		return err
	}
	f.services = ServiceContainer{
		UserService: userService,
		FileService: fileService,
	}
	return nil
}
func (f *factory) Services() ServiceContainer {
	return f.services
}

func (f *factory) RegisterV1Routes(router *gin.Engine) {

	userController := v1.NewUserController(f.Services().UserService)
	fileController := v1.NewFileController(f.Services().FileService, f.Services().UserService)

	v1Group := router.Group("go-pan/v1")

	public := v1Group.Group("/public")
	public.Use(middlewares.RequestTimeout(5 * time.Second))
	public.POST("/reg", userController.Reg)
	public.POST("/login", userController.Login)
	public.POST("/refresh", userController.Refresh)

	auth := middlewares.JWTAuth(f.Services().UserService)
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
