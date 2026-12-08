package middlewares

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"go_pan/internal/models"

	"github.com/gin-gonic/gin"
)

type AccessTokenValidator interface {
	ValidateAccessToken(ctx context.Context, token string) (models.AuthIdentity, models.ErrorCode, error)
}

func JWTAuth(validator AccessTokenValidator) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		var header models.Header
		if err := ctx.ShouldBindHeader(&header); err != nil {
			slog.Error("JWTAuth", "error", err)
			abortForbidden(ctx)
			return
		}
		authorization := strings.Fields(header.Auth)
		if len(authorization) != 2 || !strings.EqualFold(authorization[0], "Bearer") {
			slog.Error("JWTAuth", "error", errors.New("missing or malformed Bearer authorization header"))
			abortForbidden(ctx)
			return
		}

		identity, code, err := validator.ValidateAccessToken(ctx.Request.Context(), authorization[1])
		if err != nil || code != 0 {

			abortWithCode(ctx, code)
			return
		}
		ctx.Set("uid", identity.UID)
		ctx.Set("sid", identity.SID)
		ctx.Next()
	}
}

func abortForbidden(ctx *gin.Context) {
	abortWithCode(ctx, models.CodeForbidden)
}

func abortWithCode(ctx *gin.Context, code models.ErrorCode) {
	statusCode := http.StatusOK
	if code == models.CodeAccessTokenExpired {
		statusCode = http.StatusUnauthorized
	}
	ctx.AbortWithStatusJSON(statusCode, models.CommonResult{
		Code: code,
		Msg:  code.Message(),
	})
}
