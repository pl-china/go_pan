package dto

// RegisterUserParams 是注册接口的请求参数。
type RegisterUserParams struct {
	Name     string `json:"name"`                       // 显示名称。
	Account  string `json:"account" binding:"required"` // 登录账号。
	Password string `json:"pwd" binding:"required"`     // 登录密码。
}

// LoginUserParams 是登录接口的请求参数。
type LoginUserParams struct {
	Account    string `json:"account" binding:"required"`     // 登录账号。
	Password   string `json:"pwd" binding:"required"`         // 登录密码。
	LoginType  int8   `json:"login_type" binding:"required"`  // 登录方式。
	ClientType string `json:"client_type" binding:"required"` // 客户端类型，如 web、app。
	ClientInfo string `json:"client_info"`                    // 客户端信息。
}
