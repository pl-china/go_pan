package services

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"go_pan/internal/models"
	"go_pan/internal/repositories"

	"github.com/golang-jwt/jwt/v5"
	"github.com/rs/xid"
)

const (
	AccessTokenTTL  = 20 * time.Minute
	RefreshTokenTTL = 15 * 24 * time.Hour
	tokenIssuer     = "go_pan"
)

const (
	TokenTypeAccess  = "access"
	TokenTypeRefresh = "refresh"
)

type jwtClaims struct {
	SessionID string `json:"sid"`
	TokenType string `json:"token_type"`
	jwt.RegisteredClaims
}

// UserService provides user registration, authentication, and token operations.
// UserService 提供用户注册、登录和令牌相关操作。
type UserService interface {
	// UserReg registers a user.
	// UserReg 注册用户。
	// ctx is the request context; regInfo contains the new user's account details.
	// ctx 是请求上下文；regInfo 包含新用户的账户信息。
	UserReg(ctx context.Context, regInfo models.RegisterUserParams) models.CommonResult
	// UserLogin authenticates a user and creates a session.
	// UserLogin 验证用户身份并创建会话。
	// ctx is the request context; loginInfo contains the credentials and client type.
	// ctx 是请求上下文；loginInfo 包含登录凭据和客户端类型。
	UserLogin(ctx context.Context, loginInfo models.LoginUserParams) models.CommonResult
	// Refresh validates and rotates a refresh token.
	// Refresh 验证并轮换刷新令牌。
	// ctx is the request context; refreshToken is the refresh token supplied by the client.
	// ctx 是请求上下文；refreshToken 是客户端提供的刷新令牌。
	Refresh(ctx context.Context, refreshToken string) models.CommonResult
	// ValidateAccessToken validates an access token and returns its identity and status.
	// ValidateAccessToken 验证访问令牌，并返回身份信息和验证状态。
	// ctx is the request context; token is the access token to validate.
	// ctx 是请求上下文；token 是待验证的访问令牌。
	ValidateAccessToken(ctx context.Context, token string) (models.AuthIdentity, models.ErrorCode, error)

	GetUserWithId(ctx context.Context, uid string) models.CommonResult

	SignOut(ctx context.Context, uid, sid string) models.CommonResult
}

type userService struct {
	userRepo    repositories.UserRepository
	sessionRepo repositories.SessionRepository
	privateKey  ed25519.PrivateKey
	publicKey   ed25519.PublicKey
}

// NewUserService creates a user service using the provided repositories and configured JWT keys.
// NewUserService 使用给定的仓库和已配置的 JWT 密钥创建用户服务。
// userRepo handles user persistence and authentication; sessionRepo manages user sessions.
// userRepo 负责用户数据持久化和身份验证；sessionRepo 负责管理用户会话。
func NewUserService(
	userRepo repositories.UserRepository,
	sessionRepo repositories.SessionRepository,
) (UserService, error) {
	privateKey, publicKey, err := loadKeysFromEnv()
	if err != nil {
		return nil, err
	}
	return &userService{
		userRepo:    userRepo,
		sessionRepo: sessionRepo,
		privateKey:  privateKey,
		publicKey:   publicKey,
	}, nil
}

// UserReg creates a user account.
// UserReg 创建用户账户。
// ctx is the request context; regInfo contains the account, password, and display name.
// ctx 是请求上下文；regInfo 包含账户名、密码和显示名称。
func (us *userService) UserReg(ctx context.Context, regInfo models.RegisterUserParams) models.CommonResult {
	params := &repositories.CreateUserParams{
		Name:    regInfo.Name,
		Auth:    regInfo.Password,
		Account: regInfo.Account,
	}
	userInfo, err := us.userRepo.UserAdd(ctx, params)
	if err != nil {
		slog.Error("UserReg.UserAdd", "error", err)
		return models.CommonResult{
			Code: models.CodeUserRegistrationFail,
			Msg:  models.CodeUserRegistrationFail.Message(),
		}
	}
	return models.CommonResult{
		Code: models.CodeSuccess,
		Msg:  models.CodeSuccess.Message(),
		Data: userInfo,
	}
}

// UserLogin authenticates a user, creates a session, and returns an access/refresh token pair.
// UserLogin 验证用户身份、创建会话，并返回访问令牌和刷新令牌。
// ctx is the request context; loginInfo contains the account credentials and client type.
// ctx 是请求上下文；loginInfo 包含账户凭据和客户端类型。
func (us *userService) UserLogin(ctx context.Context, loginInfo models.LoginUserParams) models.CommonResult {
	user, err := us.userRepo.Authenticate(ctx, loginInfo.Account, loginInfo.Password)
	if err != nil {
		slog.Error("userService.UserLogin.Authenticate", "error", err)
		return models.CommonResult{Code: models.CodeUserLoginFail, Msg: models.CodeUserLoginFail.Message()}
	}

	nowMS := time.Now().UnixMilli()
	expiresAtMS := nowMS + RefreshTokenTTL.Milliseconds()
	sid := xid.New().String()
	refreshTokenID := xid.New().String()
	// Create the token pair.
	// 创建令牌。
	tokenPair, err := us.issueTokenPair(user.Uid, sid, refreshTokenID, nowMS, expiresAtMS)
	if err != nil {
		slog.Error("userService.UserLogin,issueTokenPair", "error", err)
		return models.CommonResult{Code: models.CodeServerError, Msg: models.CodeServerError.Message()}
	}

	session := &repositories.UserSession{
		SID:            sid,
		UID:            user.Uid,
		ClientType:     loginInfo.ClientType,
		ClientInfo:     loginInfo.ClientInfo,
		RefreshTokenID: refreshTokenID,
		CreatedAtMS:    nowMS,
		LastUsedAtMS:   nowMS,
		ExpiresAtMS:    expiresAtMS,
	}
	if err := us.sessionRepo.Create(ctx, session); err != nil {
		slog.Error("userService.UserLogin.Create", "error", err)
		return models.CommonResult{Code: models.CodeServerError, Msg: models.CodeServerError.Message()}
	}
	return models.CommonResult{
		Code: models.CodeSuccess,
		Msg:  models.CodeSuccess.Message(),
		Data: models.LoginData{
			Token:    tokenPair,
			UserInfo: user,
		},
	}
}

// Refresh validates a refresh token and rotates its ID within the existing session.
// Refresh 验证刷新令牌，并在现有会话中轮换令牌 ID。
// ctx is the request context; refreshToken is the refresh token supplied by the client.
// ctx 是请求上下文；refreshToken 是客户端提供的刷新令牌。
func (us *userService) Refresh(ctx context.Context, refreshToken string) models.CommonResult {
	claims, err := us.parseToken(refreshToken, TokenTypeRefresh)
	if err != nil {
		slog.Error("userService.Refresh.parseToken", "error", err)
		return models.CommonResult{Code: models.CodeForbidden, Msg: models.CodeForbidden.Message()}
	}
	nowMS := time.Now().UnixMilli()
	session, err := us.sessionRepo.FindActive(ctx, claims.SessionID, claims.Subject, nowMS)
	if err != nil {

		slog.Error("userService.Refresh.FindActive", "error", err)
		return models.CommonResult{Code: models.CodeForbidden, Msg: models.CodeForbidden.Message()}
	}
	if session.RefreshTokenID != claims.ID {
		return models.CommonResult{Code: models.CodeForbidden, Msg: models.CodeForbidden.Message()}
	}

	newRefreshTokenID := xid.New().String()
	tokenPair, err := us.issueTokenPair(claims.Subject, claims.SessionID, newRefreshTokenID, nowMS, session.ExpiresAtMS)
	if err != nil {
		slog.Error("userService.Refresh.issueTokenPair", "error", err)
		return models.CommonResult{Code: models.CodeServerError, Msg: models.CodeServerError.Message()}
	}

	rotated, err := us.sessionRepo.RotateRefreshToken(
		ctx,
		claims.SessionID,
		claims.Subject,
		claims.ID,
		newRefreshTokenID,
		nowMS,
	)
	if err != nil {
		slog.Error("userService.Refresh.RotateRefreshToken", "error", err)
		return models.CommonResult{Code: models.CodeServerError, Msg: models.CodeServerError.Message()}
	}
	if !rotated {
		slog.Error("userService.Refresh", "error", errors.New("refresh token was already rotated or the session expired"))
		return models.CommonResult{Code: models.CodeForbidden, Msg: models.CodeForbidden.Message()}
	}

	return models.CommonResult{
		Code: models.CodeSuccess,
		Msg:  models.CodeSuccess.Message(),
		Data: tokenPair,
	}
}

// ValidateAccessToken verifies an access token and checks that its session remains active.
// ValidateAccessToken 验证访问令牌，并检查对应会话是否仍然有效。
// ctx is the request context; token is the access token to validate.
// ctx 是请求上下文；token 是待验证的访问令牌。
func (us *userService) ValidateAccessToken(ctx context.Context, token string) (models.AuthIdentity, models.ErrorCode, error) {
	claims, err := us.parseToken(token, TokenTypeAccess)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			slog.Error("userService.ValidateAccessToken.parseToken", "error", err)
			return models.AuthIdentity{}, models.CodeAccessTokenExpired, err
		}
		slog.Error("userService.ValidateAccessToken", "error", err)
		return models.AuthIdentity{}, models.CodeForbidden, err
	}
	active, err := us.sessionRepo.TouchActiveSession(ctx, claims.SessionID, claims.Subject)
	if err != nil {
		slog.Error("userService.ValidateAccessToken", "error", err)
		return models.AuthIdentity{}, models.CodeServerError, err
	}
	if !active {
		err := errors.New("session is inactive")
		slog.Error("userService.ValidateAccessToken", "error", err)
		return models.AuthIdentity{}, models.CodeForbidden, err
	}
	return models.AuthIdentity{UID: claims.Subject, SID: claims.SessionID}, models.CodeSuccess, nil
}

func (us *userService) SignOut(ctx context.Context, uid, sid string) models.CommonResult {
	if uid == "" || sid == "" {
		return models.CommonResult{Code: models.CodeInvalidParams, Msg: models.CodeInvalidParams.Message()}
	}
	if err := us.sessionRepo.Delete(ctx, sid, uid); err != nil {
		slog.Error("userService.SignOut.Delete", "error", err)
		return models.CommonResult{Code: models.CodeServerError, Msg: models.CodeServerError.Message()}
	}
	return models.CommonResult{Code: models.CodeSuccess, Msg: models.CodeSuccess.Message()}
}

// issueTokenPair signs an access token and a refresh token for a session.
// issueTokenPair 为会话签发访问令牌和刷新令牌。
// uid and sid identify the user and session; refreshTokenID is the refresh token's ID.
// uid 和 sid 分别是用户 ID 和会话 ID；refreshTokenID 是刷新令牌的 ID。
// nowMS and sessionExpiresAtMS are Unix timestamps in milliseconds.
// nowMS 和 sessionExpiresAtMS 分别是当前时间和会话过期时间，单位为 Unix 毫秒。
func (us *userService) issueTokenPair(uid, sid, refreshTokenID string, nowMS, sessionExpiresAtMS int64) (models.TokenPair, error) {
	accessExpiresAtMS := nowMS + AccessTokenTTL.Milliseconds()
	if sessionExpiresAtMS < accessExpiresAtMS {
		accessExpiresAtMS = sessionExpiresAtMS
	}

	accessTokenID := xid.New().String()
	accessToken, err := us.signAccessToken(uid, sid, accessTokenID, nowMS, accessExpiresAtMS)
	if err != nil {
		return models.TokenPair{}, err
	}
	refreshToken, err := us.signRefreshToken(uid, sid, refreshTokenID, nowMS, sessionExpiresAtMS)
	if err != nil {
		return models.TokenPair{}, err
	}
	return models.TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    "Bearer",
		ExpiresInMS:  accessExpiresAtMS - nowMS,
	}, nil
}

func loadKeys(privateKeyPath, publicKeyPath string) (ed25519.PrivateKey, ed25519.PublicKey, error) {
	privatePEM, err := os.ReadFile(privateKeyPath)
	if err != nil {
		return nil, nil, fmt.Errorf("read JWT private key: %w", err)
	}
	privateKey, err := jwt.ParseEdPrivateKeyFromPEM(privatePEM)
	if err != nil {
		return nil, nil, fmt.Errorf("parse JWT private key: %w", err)
	}
	edPrivateKey, ok := privateKey.(ed25519.PrivateKey)
	if !ok {
		return nil, nil, fmt.Errorf("JWT private key is not Ed25519")
	}

	publicPEM, err := os.ReadFile(publicKeyPath)
	if err != nil {
		return nil, nil, fmt.Errorf("read JWT public key: %w", err)
	}
	publicKey, err := jwt.ParseEdPublicKeyFromPEM(publicPEM)
	if err != nil {
		return nil, nil, fmt.Errorf("parse JWT public key: %w", err)
	}
	edPublicKey, ok := publicKey.(ed25519.PublicKey)
	if !ok {
		return nil, nil, fmt.Errorf("JWT public key is not Ed25519")
	}
	if !edPrivateKey.Public().(ed25519.PublicKey).Equal(edPublicKey) {
		return nil, nil, fmt.Errorf("JWT private and public keys do not match")
	}

	return edPrivateKey, edPublicKey, nil
}

func loadKeysFromEnv() (ed25519.PrivateKey, ed25519.PublicKey, error) {
	privateKeyPath := os.Getenv("PRIVATE_KEY_PATH")
	publicKeyPath := os.Getenv("PUBLIC_KEY_PATH")
	if privateKeyPath == "" || publicKeyPath == "" {
		return nil, nil, fmt.Errorf("PRIVATE_KEY_PATH and PUBLIC_KEY_PATH must be set")
	}
	return loadKeys(privateKeyPath, publicKeyPath)
}

// signAccessToken signs an access token with the supplied claims and validity period.
// signAccessToken 根据给定声明和有效期签发访问令牌。
// uid, sid, and jti identify the user, session, and token; issuedAtMS and expiresAtMS
// uid、sid 和 jti 分别标识用户、会话和令牌；issuedAtMS 和 expiresAtMS
// are Unix timestamps in milliseconds.
// 分别是签发时间和过期时间，单位为 Unix 毫秒。
func (us *userService) signAccessToken(uid, sid, jti string, issuedAtMS, expiresAtMS int64) (string, error) {
	return us.sign(uid, sid, jti, TokenTypeAccess, issuedAtMS, expiresAtMS)
}

// signRefreshToken signs a refresh token with the supplied claims and validity period.
// signRefreshToken 根据给定声明和有效期签发刷新令牌。
// uid, sid, and jti identify the user, session, and token; issuedAtMS and expiresAtMS
// uid、sid 和 jti 分别标识用户、会话和令牌；issuedAtMS 和 expiresAtMS
// are Unix timestamps in milliseconds.
// 分别是签发时间和过期时间，单位为 Unix 毫秒。
func (us *userService) signRefreshToken(uid, sid, jti string, issuedAtMS, expiresAtMS int64) (string, error) {
	return us.sign(uid, sid, jti, TokenTypeRefresh, issuedAtMS, expiresAtMS)
}

// sign creates a signed JWT for the given token type and claims.
// sign 根据给定的令牌类型和声明签名生成 JWT。
// uid, sid, jti, and tokenType identify the subject, session, token, and token purpose.
// uid、sid、jti 和 tokenType 分别表示用户、会话、令牌 ID 和令牌用途；
// issuedAtMS and expiresAtMS are Unix timestamps in milliseconds.
// issuedAtMS 和 expiresAtMS 分别是签发时间和过期时间，单位为 Unix 毫秒。
func (us *userService) sign(uid, sid, jti, tokenType string, issuedAtMS, expiresAtMS int64) (string, error) {
	claims := jwtClaims{
		SessionID: sid,
		TokenType: tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			Subject:   uid,
			ID:        jti,
			IssuedAt:  jwt.NewNumericDate(time.UnixMilli(issuedAtMS)),
			ExpiresAt: jwt.NewNumericDate(time.UnixMilli(expiresAtMS)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	signed, err := token.SignedString(us.privateKey)
	if err != nil {
		return "", fmt.Errorf("sign JWT: %w", err)
	}
	return signed, nil
}

// parseToken verifies a JWT and checks its issuer, validity period, and token type.
// parseToken 验证 JWT，并检查签发者、有效期和令牌类型。
// rawToken is the encoded JWT; expectedType is the required access or refresh token type.
// rawToken 是编码后的 JWT；expectedType 是要求的访问令牌或刷新令牌类型。
func (us *userService) parseToken(rawToken, expectedType string) (*jwtClaims, error) {
	claims := &jwtClaims{}
	parsed, err := jwt.ParseWithClaims(
		rawToken,
		claims,
		func(token *jwt.Token) (any, error) {
			if token.Method != jwt.SigningMethodEdDSA {
				return nil, fmt.Errorf("unexpected signing method %q", token.Method.Alg())
			}
			return us.publicKey, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
		jwt.WithIssuer(tokenIssuer),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
	)
	if err != nil {
		return nil, fmt.Errorf("parse JWT: %w", err)
	}
	if parsed == nil || !parsed.Valid {
		return nil, fmt.Errorf("invalid JWT")
	}
	if claims.TokenType != expectedType {
		return nil, fmt.Errorf("unexpected JWT type %q", claims.TokenType)
	}
	if claims.Subject == "" || claims.SessionID == "" || claims.ID == "" {
		return nil, fmt.Errorf("JWT is missing required claims")
	}
	return claims, nil
}
func (us *userService) GetUserWithId(ctx context.Context, uid string) models.CommonResult {
	userInfo, err := us.userRepo.GetUserById(ctx, uid)
	if err != nil {
		slog.Error("userservice GetUserWithId ", "error", err)
		return models.CommonResult{Code: models.CodeServerError}
	}
	return models.CommonResult{Code: models.CodeSuccess, Data: userInfo}
}
