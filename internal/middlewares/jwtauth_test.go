package middlewares

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"go_pan/internal/models"

	"github.com/gin-gonic/gin"
)

type accessTokenValidatorStub struct {
	code models.ErrorCode
	err  error
}

func (s accessTokenValidatorStub) ValidateAccessToken(context.Context, string) (models.AuthIdentity, models.ErrorCode, error) {
	return models.AuthIdentity{}, s.code, s.err
}

func TestJWTAuthReturnsUnauthorizedForExpiredAccessToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(JWTAuth(accessTokenValidatorStub{
		code: models.CodeAccessTokenExpired,
		err:  errors.New("access token expired"),
	}))
	router.GET("/protected", func(ctx *gin.Context) {
		ctx.Status(http.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "Bearer expired-token")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status code = %d, want %d", response.Code, http.StatusUnauthorized)
	}

	var result models.CommonResult
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.Code != models.CodeAccessTokenExpired {
		t.Fatalf("response code = %d, want %d", result.Code, models.CodeAccessTokenExpired)
	}
}
