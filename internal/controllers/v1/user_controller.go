package v1

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"go_pan/internal/models"
	"go_pan/internal/services"

	"github.com/gin-gonic/gin"
)

const (
	refreshTokenCookieName = "refresh_token"
	refreshTokenCookiePath = "/go-pan/v1/public/refresh"
	browserClientType      = "web"
)

type userController struct {
	userService services.UserService
}

type RegInfo struct {
}

// NewUserController creates a user controller backed by the supplied service.
// NewUserController 使用给定的用户服务创建用户控制器。
// userService handles registration, login, refresh, and access-token operations.
// userService 负责用户注册、登录、令牌刷新和访问令牌验证。
func NewUserController(userService services.UserService) *userController {
	return &userController{userService: userService}
}

// Reg handles POST /go-pan/v1/public/reg and registers a new user.
// Reg 处理 POST /go-pan/v1/public/reg 请求并注册新用户。
// The JSON body accepts name and requires account and pwd. The endpoint returns HTTP 200
// with a CommonResult; binding failures return CodeInvalidParams, and registration failures
// return the service error code.
// JSON 请求体可包含 name，必须包含 account 和 pwd。接口始终以 HTTP 200 返回 CommonResult；
// 参数绑定失败时返回 CodeInvalidParams，注册失败时返回服务层的错误码。
// ct is the Gin request context containing the JSON request and response writer.
// ct 是 Gin 请求上下文，包含 JSON 请求数据和响应写入器。
func (u *userController) Reg(ct *gin.Context) {
	var req models.RegisterUserParams
	if err := ct.ShouldBindJSON(&req); err != nil {
		slog.Error("userController.Reg", "error", err)
		ct.AbortWithStatusJSON(200, models.CommonResult{
			Code: models.CodeInvalidParams,
			Msg:  models.CodeInvalidParams.Message(),
		})
		return
	}
	result := u.userService.UserReg(ct.Request.Context(), req)
	ct.JSON(http.StatusOK, result)
}

// Login handles POST /go-pan/v1/public/login and authenticates a user.
// Login 处理 POST /go-pan/v1/public/login 请求并验证用户身份。
// The JSON body requires account, pwd, login_type, and client_type.
// When client_type is "web", the refresh token is returned in an HttpOnly cookie and
// omitted from JSON. Other client types receive both tokens in data.token.
// JSON 请求体必须包含 account、pwd、login_type 和 client_type。
// client_type 为 "web" 时，刷新令牌通过 HttpOnly Cookie 返回，并从 JSON 中省略；
// 其他客户端类型的 data.token 中包含访问令牌和刷新令牌。
// ct is the Gin request context containing the JSON body and response writer.
// ct 是 Gin 请求上下文，包含 JSON 请求体和响应写入器。
func (u *userController) Login(ct *gin.Context) {
	var req models.LoginUserParams
	if err := ct.ShouldBindJSON(&req); err != nil {
		slog.Error("userController.Login", "error", err)
		ct.AbortWithStatusJSON(http.StatusOK, models.CommonResult{
			Code: models.CodeInvalidParams,
			Msg:  models.CodeInvalidParams.Message(),
		})
		return
	}
	result := u.userService.UserLogin(ct.Request.Context(), req)
	if result.Code == models.CodeSuccess && req.ClientType == browserClientType {
		loginData := result.Data.(models.LoginData)
		setRefreshTokenCookie(ct, &loginData.Token)
		result.Data = loginData
	}
	ct.JSON(http.StatusOK, result)
}

// Refresh handles POST /go-pan/v1/public/refresh and exchanges a valid refresh token for a new token pair.
// Refresh 处理 POST /go-pan/v1/public/refresh 请求，并使用有效的刷新令牌换取新令牌对。
// The handler reads the refresh_token cookie when present; otherwise, the request body
// must contain refresh_token. Browser responses rotate the cookie and omit the token from JSON.
// 存在 refresh_token Cookie 时优先使用 Cookie；否则请求体必须包含 refresh_token。
// 浏览器刷新成功后会更新 Cookie，并从 JSON 响应中省略刷新令牌。
// ct is the Gin request context containing the JSON body and response writer.
// ct 是 Gin 请求上下文，包含 JSON 请求体和响应写入器。
func (u *userController) Refresh(ct *gin.Context) {
	refreshToken, cookieErr := ct.Cookie(refreshTokenCookieName)
	browserRequest := cookieErr == nil && refreshToken != ""
	if !browserRequest {
		var req models.RefreshTokenParams
		if err := ct.ShouldBindJSON(&req); err != nil {
			slog.Error("userController.Refresh", "error", err)
			ct.AbortWithStatusJSON(http.StatusOK, models.CommonResult{
				Code: models.CodeInvalidParams,
				Msg:  models.CodeInvalidParams.Message(),
			})
			return
		}
		refreshToken = req.RefreshToken
	}

	result := u.userService.Refresh(ct.Request.Context(), refreshToken)
	if browserRequest {
		if result.Code == models.CodeSuccess {
			tokenPair := result.Data.(models.TokenPair)
			setRefreshTokenCookie(ct, &tokenPair)
			result.Data = tokenPair
		} else if result.Code == models.CodeForbidden {
			clearRefreshTokenCookie(ct)
		}
	}
	ct.JSON(http.StatusOK, result)
}

func setRefreshTokenCookie(ct *gin.Context, tokenPair *models.TokenPair) {
	http.SetCookie(ct.Writer, &http.Cookie{
		Name:     refreshTokenCookieName,
		Value:    tokenPair.RefreshToken,
		Path:     refreshTokenCookiePath,
		MaxAge:   int(services.RefreshTokenTTL / time.Second),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
	tokenPair.RefreshToken = ""
}

func clearRefreshTokenCookie(ct *gin.Context) {
	http.SetCookie(ct.Writer, &http.Cookie{
		Name:     refreshTokenCookieName,
		Value:    "",
		Path:     refreshTokenCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (u *userController) GetUserInfoById(ctx *gin.Context) {
	uid := ctx.Param("uid")
	if strings.TrimSpace(uid) == "" {
		ctx.AbortWithStatusJSON(http.StatusOK, models.CommonResult{Code: models.CodeInvalidParams})
	}
	result := u.userService.GetUserWithId(ctx, uid)

	ctx.JSON(http.StatusOK, result)

}

func (u *userController) SignOut(ctx *gin.Context) {
	uid := ctx.GetString("uid")
	sid := ctx.GetString("sid")
	if strings.TrimSpace(uid) == "" || strings.TrimSpace(sid) == "" {
		ctx.AbortWithStatusJSON(http.StatusOK, models.CommonResult{Code: models.CodeInvalidParams})
		return
	}
	result := u.userService.SignOut(ctx, uid, sid)
	clearRefreshTokenCookie(ctx)
	ctx.JSON(http.StatusOK, result)
}
