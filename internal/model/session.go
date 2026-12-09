package model

// UserSession 是用户登录会话记录。
type UserSession struct {
	SID        string `gorm:"column:sid;primaryKey"` // 会话 ID。
	UID        string `gorm:"column:uid"`            // 用户 ID。
	ClientType string `gorm:"column:client_type"`    // 客户端类型，如 web、app。
	ClientInfo string `gorm:"column:client_info"`    // 客户端信息。

	RefreshTokenID string  `gorm:"column:refresh_token_id"` // 当前有效的刷新令牌 ID。
	CreatedAtMS    int64   `gorm:"column:created_at"`       // 创建时间，Unix 毫秒时间戳。
	LastUsedAtMS   int64   `gorm:"column:last_used_at"`     // 最近使用时间，Unix 毫秒时间戳。
	ExpiresAtMS    int64   `gorm:"column:expires_at"`       // 过期时间，Unix 毫秒时间戳。
	RevokedAtMS    *int64  `gorm:"column:revoked_at"`       // 注销时间，NULL 表示未注销。
	RevokeReason   *string `gorm:"column:revoke_reason"`    // 注销原因，可为空。
}

// TableName 指定会话表的表名。
func (UserSession) TableName() string {
	return "user.user_sessions"
}
