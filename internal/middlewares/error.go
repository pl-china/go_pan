package middlewares

import (
	"log/slog"
	"net/http"

	"go_pan/internal/dto"

	"github.com/gin-gonic/gin"
)

// ErrorHandler converts recorded Gin errors into a safe server response.
func ErrorHandler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Next()

		if len(ctx.Errors) == 0 {
			return
		}

		err := ctx.Errors.Last().Err
		slog.Error("request error", "error", err)

		errResult := dto.CommonResult{
			Code: dto.CodeServerError,
			Msg:  dto.CodeServerError.Message(),
		}
		ctx.AbortWithStatusJSON(http.StatusInternalServerError, errResult)
	}
}
