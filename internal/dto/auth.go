package dto

// RefreshTokenParams 是刷新令牌接口的请求参数。
type RefreshTokenParams struct {
	RefreshToken string `json:"refresh_token" binding:"required"` // 刷新令牌。
}

// TokenPair 是签发给客户端的访问令牌和刷新令牌。
type TokenPair struct {
	AccessToken  string `json:"access_token"`            // 访问令牌。
	RefreshToken string `json:"refresh_token,omitempty"` // 刷新令牌，浏览器端通过 Cookie 返回时为空。
	TokenType    string `json:"token_type"`              // 令牌类型，固定为 Bearer。
	ExpiresInMS  int64  `json:"expires_in_ms"`           // 访问令牌剩余有效期，单位毫秒。
}

// LoginData 是登录成功后的响应数据。
type LoginData struct {
	Token    TokenPair `json:"token"`    // 令牌对。
	UserInfo any       `json:"userInfo"` // 用户信息。
}
