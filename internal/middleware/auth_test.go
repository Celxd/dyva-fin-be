package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/auth"
	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func setupMiddlewareRouter(mgr auth.TokenManager) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/protected", JWTAuth(mgr), func(c *gin.Context) {
		userID, ok := UserIDFromContext(c)
		if !ok {
			c.Status(http.StatusInternalServerError)
			return
		}
		claims, ok := ClaimsFromContext(c)
		if !ok {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"userId": userID.String(),
			"email":  claims.Email,
		})
	})
	return r
}

func TestJWTAuth_MissingHeader(t *testing.T) {
	mgr := auth.NewJWTManager(config.JWTConfig{Secret: "secret", Issuer: "dyva", AccessTokenTTL: time.Hour})
	r := setupMiddlewareRouter(mgr)

	req, _ := http.NewRequest(http.MethodGet, "/protected", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}

	var errResp apierror.ErrorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if errResp.Error.Status != apierror.StatusUnauthenticated {
		t.Errorf("expected UNAUTHENTICATED, got %s", errResp.Error.Status)
	}
}

func TestJWTAuth_InvalidFormat(t *testing.T) {
	mgr := auth.NewJWTManager(config.JWTConfig{Secret: "secret", Issuer: "dyva", AccessTokenTTL: time.Hour})
	r := setupMiddlewareRouter(mgr)

	req, _ := http.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Basic abc123")
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestJWTAuth_ExpiredToken(t *testing.T) {
	mgr := auth.NewJWTManager(config.JWTConfig{Secret: "secret", Issuer: "dyva", AccessTokenTTL: -time.Minute})
	token, _, _ := mgr.GenerateToken(domain.User{ID: uuid.New(), Email: "alice@example.com"})
	r := setupMiddlewareRouter(mgr)

	req, _ := http.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestJWTAuth_ValidToken(t *testing.T) {
	mgr := auth.NewJWTManager(config.JWTConfig{Secret: "secret", Issuer: "dyva", AccessTokenTTL: time.Hour})
	userID := uuid.New()
	token, _, err := mgr.GenerateToken(domain.User{ID: userID, Email: "alice@example.com", Role: "user"})
	if err != nil {
		t.Fatalf("unexpected generate error: %v", err)
	}
	r := setupMiddlewareRouter(mgr)

	req, _ := http.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var payload map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if payload["userId"] != userID.String() || payload["email"] != "alice@example.com" {
		t.Errorf("unexpected context payload: %+v", payload)
	}
}
