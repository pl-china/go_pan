package middlewares

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"

	"go_pan/internal/models"

	"github.com/gin-gonic/gin"
)

// CORS applies an explicit origin allowlist and handles preflight requests.
func CORS() gin.HandlerFunc {
	allowedDomains := make(map[string]struct{})
	for _, domain := range strings.Split(os.Getenv("CORS_ALLOWED_ORIGINS"), ",") {
		domain = normalizeDomain(domain)
		if domain != "" {
			allowedDomains[domain] = struct{}{}
		}
	}

	return func(ctx *gin.Context) {
		var header models.Header
		if err := ctx.ShouldBindHeader(&header); err != nil {
			slog.Error("CORS", "error", err)
			ctx.AbortWithStatusJSON(http.StatusBadRequest, models.CommonResult{
				Code: models.CodeInvalidParams,
				Msg:  models.CodeInvalidParams.Message(),
			})
			return
		}
		origin := header.Origin
		if origin == "" {
			ctx.Next()
			return
		}
		if origin != "" {
			domain, valid := originDomain(origin)
			slog.Info("CORS", "origin", origin, "domain", domain, "valid", valid)
			slog.Info("CORS", "allowedDomains", allowedDomains)
			if _, allowed := allowedDomains[domain]; !valid || !allowed {
				slog.Error("CORS", "error", errors.New("origin is not allowed"))
				ctx.AbortWithStatusJSON(http.StatusForbidden, models.CommonResult{
					Code: models.CodeForbidden,
					Msg:  models.CodeForbidden.Message(),
				})
				return
			}

			ctx.Header("Access-Control-Allow-Origin", origin)
			ctx.Header("Vary", "Origin")
			ctx.Header("Access-Control-Allow-Credentials", "true")
			ctx.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
			ctx.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		}

		if ctx.Request.Method == http.MethodOptions {
			ctx.AbortWithStatus(http.StatusNoContent)
			return
		}

		ctx.Next()
	}
}

func originDomain(origin string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(origin))
	if err != nil ||
		parsed.Host == "" ||
		parsed.User != nil ||
		parsed.Path != "" ||
		parsed.RawQuery != "" ||
		parsed.Fragment != "" ||
		(!strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https")) {
		return "", false
	}

	domain := normalizeDomain(parsed.Scheme + "://" + parsed.Host)
	return domain, domain != ""
}

func normalizeDomain(domain string) string {
	domain = strings.TrimSpace(domain)
	domain = strings.ToLower(domain)
	domain = strings.TrimSuffix(domain, "/")
	domain = strings.TrimSuffix(domain, ".")
	return domain
}
