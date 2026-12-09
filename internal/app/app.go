package app

import (
	"go_pan/internal/repositories"
	"go_pan/internal/services"

	"gorm.io/gorm"
)

// Factory 负责装配仓库层与服务层依赖。
type Factory struct {
	db       *gorm.DB
	repos    RepoContainer
	services ServiceContainer
}

// RepoContainer 汇总所有仓库实例。
type RepoContainer struct {
	UserRepo    repositories.UserRepository
	SessionRepo repositories.SessionRepository
	FileRepo    repositories.FileRepository
}

// ServiceContainer 汇总所有服务实例。
type ServiceContainer struct {
	UserService services.UserService
	FileService services.FileService
}

// NewFactory 创建依赖装配工厂。
func NewFactory(db *gorm.DB) *Factory {
	return &Factory{db: db}
}

// initRepo 初始化仓库实例。
func (f *Factory) initRepo() {
	f.repos = RepoContainer{
		UserRepo:    repositories.NewUserRepo(f.db),
		SessionRepo: repositories.NewSessionRepo(f.db),
		FileRepo:    repositories.NewFileRepo(f.db),
	}
}

// InitService 初始化仓库和服务，返回初始化过程中的错误。
func (f *Factory) InitService() error {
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

// Services 返回已初始化完成的服务集合。
func (f *Factory) Services() ServiceContainer {
	return f.services
}
