package repositories

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rs/xid"
	"golang.org/x/crypto/argon2"
	"gorm.io/gorm"
)

type UserRepository interface {
	GetUserById(ctx context.Context, id string) (*UserInfo, error)
	Authenticate(ctx context.Context, account, password string) (*UserInfo, error)
	UserAdd(ctx context.Context, user *CreateUserParams) (*UserInfo, error)
	UserUpdate(ctx context.Context, user *UpdateUserParams) (*UserInfo, error)
}

var ErrInvalidCredentials = errors.New("invalid account or password")

type Account struct {
	Uid         string // User identifier that owns this account.
	Aid         string `gorm:"primaryKey"` // Unique account identifier.
	Account     string // Login account value, such as a username or email address.
	CreatedTime int64  // Unix timestamp in milliseconds when the account was created.
	UpdatedTime int64  // Unix timestamp in milliseconds when the account was last updated.
}

func (Account) TableName() string {
	return "user.account_info"
}

type userRepo struct {
	db *gorm.DB
}

func NewUserRepo(db *gorm.DB) UserRepository {
	return &userRepo{db: db}
}

type UserInfo struct {
	Uid         string    `gorm:"primaryKey" json:"uid"`                  // Unique user identifier.
	Name        string    `json:"name"`                                   // Display name of the user.
	Accounts    []Account `gorm:"foreignKey:Uid;references:Uid" json:"-"` // Accounts associated with the user.
	Auth        string    `json:"-"`                                      // Encoded Argon2 password hash and parameters.
	CreatedTime int64     `json:"created_time"`                           // Unix timestamp in milliseconds when the user was created.
	UpdatedTime int64     `json:"updated_time"`                           // Unix timestamp in milliseconds when the user was last updated.
}

func (UserInfo) TableName() string {
	return "user.user_info"
}

type UpdateUserParams struct {
	Name string // New display name.
}

type CreateUserParams struct {
	Name    string // Display name of the user.
	Auth    string // Plaintext password before Argon2 encoding.
	Account string // Initial login account value.
}

// GetUserById finds a user by its unique identifier.
func (r *userRepo) GetUserById(ctx context.Context, id string) (*UserInfo, error) {
	if ctx == nil {
		return nil, errors.New("context must not be nil")
	}

	// Find returns all matching rows; the repository requires exactly one match.
	users, err := gorm.G[UserInfo](r.db).Where("uid=?", id).Find(ctx)
	if err != nil || len(users) > 1 || len(users) == 0 {
		return nil, err
	}
	return &users[0], nil
}
func (r *userRepo) Authenticate(ctx context.Context, account, password string) (*UserInfo, error) {
	if ctx == nil {
		return nil, errors.New("context must not be nil")
	}
	var accountInfo Account
	if err := r.db.WithContext(ctx).Where("account = ?", account).First(&accountInfo).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	var user UserInfo
	if err := r.db.WithContext(ctx).Where("uid = ?", accountInfo.Uid).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}
	if !verifyPassword(password, user.Auth) {
		return nil, ErrInvalidCredentials
	}
	return &user, nil
}

func (r *userRepo) UserAdd(ctx context.Context, user *CreateUserParams) (*UserInfo, error) {
	if ctx == nil {
		return nil, errors.New("context must not be nil")
	}

	xid := xid.New().String()

	// Use a fresh random salt for each password hash.
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("generate  salt: %w", err)
	}

	// Derive a 32-byte Argon2id hash from the plaintext password.
	hash := argon2.IDKey([]byte(user.Auth), salt, 3, 64*1024, 2, 32)

	// Store parameters, salt, and hash together so authentication can reproduce the hash.
	encodedAuth := fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		64*1024,
		3,
		2,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	)

	// Initialize created and updated timestamps with the same millisecond value.
	createdTime, updatedTime := getCreatedTime()

	addAccout := Account{Uid: xid, Aid: xid, Account: user.Account,
		CreatedTime: createdTime, UpdatedTime: updatedTime}

	addUser := UserInfo{Uid: xid, Name: user.Name, Auth: encodedAuth,
		Accounts: []Account{addAccout}, CreatedTime: createdTime, UpdatedTime: updatedTime}

	if err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := gorm.G[UserInfo](tx).Omit("Accounts").Create(ctx, &addUser); err != nil {
			return err
		}
		return gorm.G[Account](tx).Create(ctx, &addAccout)
	}); err != nil {
		return nil, err
	}

	return &addUser, nil
}

func (r *userRepo) UserUpdate(ctx context.Context, user *UpdateUserParams) (*UserInfo, error) {
	if ctx == nil {
		return nil, errors.New("context must not be nil")
	}
	return nil, nil
}

// getCreatedTime returns the same timestamp for the created and updated fields.
func getCreatedTime() (int64, int64) {
	now := time.Now().UnixMilli()
	return now, now
}

// getUpdatedTime returns the current timestamp in milliseconds.
func getUpdatedTime() int64 {
	return time.Now().UnixMilli()
}

func verifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	version, err := strconv.Atoi(strings.TrimPrefix(parts[2], "v="))
	if err != nil || version != argon2.Version {
		return false
	}

	var memory, iterations uint64
	var parallelism uint64
	for _, parameter := range strings.Split(parts[3], ",") {
		keyValue := strings.SplitN(parameter, "=", 2)
		if len(keyValue) != 2 {
			return false
		}
		value, err := strconv.ParseUint(keyValue[1], 10, 32)
		if err != nil {
			return false
		}
		switch keyValue[0] {
		case "m":
			memory = value
		case "t":
			iterations = value
		case "p":
			parallelism = value
		default:
			return false
		}
	}
	if memory == 0 || memory > 256*1024 || iterations == 0 || iterations > 10 || parallelism == 0 || parallelism > 8 {
		return false
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return false
	}
	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expectedHash) < 16 || len(expectedHash) > 64 {
		return false
	}
	actualHash := argon2.IDKey(
		[]byte(password),
		salt,
		uint32(iterations),
		uint32(memory),
		uint8(parallelism),
		uint32(len(expectedHash)),
	)
	return subtle.ConstantTimeCompare(actualHash, expectedHash) == 1
}
