package middlewares

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"go_pan/internal/models"

	"github.com/gin-gonic/gin"
)

// Recovery converts panics into a safe HTTP 500 response.
func Recovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(ctx *gin.Context, recovered any) {
		slog.Error(
			"panic recovered",
			"error", recovered,
			"stack", string(debug.Stack()),
		)

		errResult := models.CommonResult{
			Code: models.CodeServerError,
			Msg:  models.CodeServerError.Message(),
		}
		ctx.AbortWithStatusJSON(http.StatusInternalServerError, errResult)
	})
}
