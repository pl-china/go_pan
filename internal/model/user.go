package model

// Account 是用户的登录账号记录，一个用户可以有多个账号。
type Account struct {
	Uid         string // User identifier that owns this account.
	Aid         string `gorm:"primaryKey"` // Unique account identifier.
	Account     string // Login account value, such as a username or email address.
	CreatedTime int64  // Unix timestamp in milliseconds when the account was created.
	UpdatedTime int64  // Unix timestamp in milliseconds when the account was last updated.
}

// TableName 指定账号表的表名。
func (Account) TableName() string {
	return "user.account_info"
}

// UserInfo 是用户主记录。
type UserInfo struct {
	Uid         string    `gorm:"primaryKey" json:"uid"`                  // Unique user identifier.
	Name        string    `json:"name"`                                   // Display name of the user.
	Accounts    []Account `gorm:"foreignKey:Uid;references:Uid" json:"-"` // Accounts associated with the user.
	Auth        string    `json:"-"`                                      // Encoded Argon2 password hash and parameters.
	CreatedTime int64     `json:"created_time"`                           // Unix timestamp in milliseconds when the user was created.
	UpdatedTime int64     `json:"updated_time"`                           // Unix timestamp in milliseconds when the user was last updated.
}

// TableName 指定用户表的表名。
func (UserInfo) TableName() string {
	return "user.user_info"
}

// CreateUserParams 是创建用户时仓库层需要的参数。
type CreateUserParams struct {
	Name    string // Display name of the user.
	Auth    string // Plaintext password before Argon2 encoding.
	Account string // Initial login account value.
}

// UpdateUserParams 是更新用户时仓库层需要的参数。
type UpdateUserParams struct {
	Name string // New display name.
}

// AuthIdentity 表示一次请求认证成功后得到的身份信息。
type AuthIdentity struct {
	UID string // 用户 ID。
	SID string // 会话 ID。
}
