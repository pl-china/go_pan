package models

type RefreshTokenParams struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	TokenType    string `json:"token_type"`
	ExpiresInMS  int64  `json:"expires_in_ms"`
}

type LoginData struct {
	Token    TokenPair `json:"token"`
	UserInfo any       `json:"userInfo"`
}

type AuthIdentity struct {
	UID string
	SID string
}
