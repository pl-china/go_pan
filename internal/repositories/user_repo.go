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

	"go_pan/internal/model"

	"github.com/rs/xid"
	"golang.org/x/crypto/argon2"
	"gorm.io/gorm"
)

type UserRepository interface {
	GetUserById(ctx context.Context, id string) (*model.UserInfo, error)
	Authenticate(ctx context.Context, account, password string) (*model.UserInfo, error)
	UserAdd(ctx context.Context, user *model.CreateUserParams) (*model.UserInfo, error)
	UserUpdate(ctx context.Context, user *model.UpdateUserParams) (*model.UserInfo, error)
}

var ErrInvalidCredentials = errors.New("invalid account or password")

type userRepo struct {
	db *gorm.DB
}

func NewUserRepo(db *gorm.DB) UserRepository {
	return &userRepo{db: db}
}

// GetUserById finds a user by its unique identifier.
func (r *userRepo) GetUserById(ctx context.Context, id string) (*model.UserInfo, error) {
	if ctx == nil {
		return nil, errors.New("context must not be nil")
	}

	// Find returns all matching rows; the repository requires exactly one match.
	users, err := gorm.G[model.UserInfo](r.db).Where("uid=?", id).Find(ctx)
	if err != nil || len(users) > 1 || len(users) == 0 {
		return nil, err
	}
	return &users[0], nil
}
func (r *userRepo) Authenticate(ctx context.Context, account, password string) (*model.UserInfo, error) {
	if ctx == nil {
		return nil, errors.New("context must not be nil")
	}
	var accountInfo model.Account
	if err := r.db.WithContext(ctx).Where("account = ?", account).First(&accountInfo).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	var user model.UserInfo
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

func (r *userRepo) UserAdd(ctx context.Context, user *model.CreateUserParams) (*model.UserInfo, error) {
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

	addAccout := model.Account{Uid: xid, Aid: xid, Account: user.Account,
		CreatedTime: createdTime, UpdatedTime: updatedTime}

	addUser := model.UserInfo{Uid: xid, Name: user.Name, Auth: encodedAuth,
		Accounts: []model.Account{addAccout}, CreatedTime: createdTime, UpdatedTime: updatedTime}

	if err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := gorm.G[model.UserInfo](tx).Omit("Accounts").Create(ctx, &addUser); err != nil {
			return err
		}
		return gorm.G[model.Account](tx).Create(ctx, &addAccout)
	}); err != nil {
		return nil, err
	}

	return &addUser, nil
}

func (r *userRepo) UserUpdate(ctx context.Context, user *model.UpdateUserParams) (*model.UserInfo, error) {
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
