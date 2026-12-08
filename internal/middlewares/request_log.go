package middlewares

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

const requestLogTimeLayout = "2006-01-02 15:04:05.000"

// RequestLog records request timing at info level and parameters at debug level.
func RequestLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		slog.Info(
			"http request parameters",
			"method", c.Request.Method,
			"route", routeName(c),
			"path_params", pathParams(c),
			"request_start", start.Format(requestLogTimeLayout),
			"query", c.Request.URL.Query(),
		)

		c.Next()

		end := time.Now()
		slog.Info(
			"http request completed",
			"method", c.Request.Method,
			"route", routeName(c),
			"request_end", end.Format(requestLogTimeLayout),
			"duration_ms", end.Sub(start).Milliseconds(),
			"status", c.Writer.Status(),
		)
	}
}

func routeName(c *gin.Context) string {
	if route := c.FullPath(); route != "" {
		return route
	}
	return "<unmatched>"
}

func pathParams(c *gin.Context) map[string]string {
	params := make(map[string]string, len(c.Params))
	for _, param := range c.Params {
		params[param.Key] = param.Value
	}
	return params
}
