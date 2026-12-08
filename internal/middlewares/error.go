package middlewares

import (
	"log/slog"
	"net/http"

	"go_pan/internal/models"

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

		errResult := models.CommonResult{
			Code: models.CodeServerError,
			Msg:  models.CodeServerError.Message(),
		}
		ctx.AbortWithStatusJSON(http.StatusInternalServerError, errResult)
	}
}
