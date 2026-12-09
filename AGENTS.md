# AGENTS.md

## 1. 项目基础信息
- 技术栈:go1.27+vue3+gorm
- go根目录是C:\\go\\go1.27.4
- 模块名 `go_pan`，入口 `main.go` 保留在仓库根目录

## 2. 项目目录
```
go_pan/
├── main.go                    程序入口：初始化日志/数据库、注册中间件与路由、优雅关闭
├── go.mod / go.sum            模块依赖
├── AGENTS.md                  工程约定
├── README.md                  项目说明
├── docs/
│   └── api_zh.md              接口文档
└── internal/
    ├── app/
    │   └── app.go             依赖装配：初始化仓库与服务（Factory/容器），不注册路由
    ├── config/                配置与基础设施初始化
    │   ├── database.go        数据库连接与连接池
    │   └── log.go             全局日志初始化
    ├── router/
    │   └── router.go          HTTP 路由注册（public、短超时私有、长超时私有三组）
    ├── controllers/
    │   └── v1/                对外 HTTP 接口：参数绑定、调用 service、输出响应
    ├── dto/                   跨层传输的请求/响应结构
    │   ├── common.go          CommonResult、Header、ErrorCode
    │   ├── auth.go            RefreshTokenParams、TokenPair、LoginData
    │   ├── user.go            注册/登录请求参数
    │   └── file.go            上传/下载请求参数与结果
    ├── model/                 数据库实体（GORM Model）与实体常量
    │   ├── user.go            UserInfo、Account、CreateUserParams、AuthIdentity
    │   ├── session.go         UserSession
    │   └── file.go            GoPanFile、FileContent、文件类型/状态常量
    ├── repositories/          数据库访问层：Repository 接口与实现，只依赖 model
    ├── services/              业务逻辑层：依赖 repositories、model、dto
    └── middlewares/           Gin 中间件（日志、恢复、CORS、JWT、超时等）
```

### 分层依赖规则
- 调用方向：`controllers → services → repositories → model`
- 实体（GORM Model）统一放 `model`，禁止在 `repositories` 内定义实体
- `repositories` 只做数据访问，不返回 `dto`；查询结果结构体可留在 `repositories`
- `services` 负责业务逻辑，方法入参/返回值使用 `dto` 或 `model`
- `dto` 只放跨层传递的请求/响应数据，不放 GORM 实体
- `app` 负责仓库与服务的装配，`router` 只负责路由注册，`main` 只负责启动
- 新增接口：`dto` 定义参数/响应 → `services` 实现 → `controllers` 绑定 → `router` 注册
- 新增表：`model` 定义实体 → `repositories` 提供接口与实现 → `services` 调用

## 3. 代码要求
- gorm使用泛型接口
- id生成都使用xid
- 方法需要有注释说明用途和字段含义
- 尽量使用兼容各个数据库的sql方式,少使用各个数据库方言差异大的语句
- 文件名不重复所在包的包名前缀（如 `config/database.go`，不用 `database_config.go`）