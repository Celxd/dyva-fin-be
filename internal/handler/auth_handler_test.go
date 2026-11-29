package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/auth"
	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type mockAuthService struct {
	registerFunc func(ctx context.Context, input domain.RegisterInput) (domain.AuthResult, error)
	loginFunc    func(ctx context.Context, input domain.LoginInput) (domain.AuthResult, error)
	logoutFunc   func(ctx context.Context, userID uuid.UUID) error
}

func (m *mockAuthService) Register(ctx context.Context, input domain.RegisterInput) (domain.AuthResult, error) {
	return m.registerFunc(ctx, input)
}

func (m *mockAuthService) Login(ctx context.Context, input domain.LoginInput) (domain.AuthResult, error) {
	return m.loginFunc(ctx, input)
}

func (m *mockAuthService) Logout(ctx context.Context, userID uuid.UUID) error {
	return m.logoutFunc(ctx, userID)
}

func setupAuthTestRouter(svc domain.AuthService, mgr auth.TokenManager) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	apiV1 := r.Group("/api/v1")
	h := NewAuthHandler(svc, discardLogger())
	h.RegisterRoutes(apiV1, middleware.JWTAuth(mgr))
	return r
}

func newHandlerTestJWTManager() auth.TokenManager {
	return auth.NewJWTManager(config.JWTConfig{
		Secret:         "handler-test-secret",
		Issuer:         "dyva-fin-be",
		AccessTokenTTL: time.Hour,
	})
}

func TestAuthHandler_Register_Success(t *testing.T) {
	userID := uuid.New()
	svc := &mockAuthService{
		registerFunc: func(ctx context.Context, input domain.RegisterInput) (domain.AuthResult, error) {
			return domain.AuthResult{
				AccessToken: "jwt-token",
				TokenType:   "Bearer",
				ExpiresIn:   3600,
				User:        domain.User{ID: userID, Name: input.Name, Email: input.Email},
			}, nil
		},
	}
	r := setupAuthTestRouter(svc, newHandlerTestJWTManager())

	body, _ := json.Marshal(map[string]string{
		"name":     "Alice",
		"email":    "alice@example.com",
		"password": "password123",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/register", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp authResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp.AccessToken != "jwt-token" || resp.TokenType != "Bearer" || resp.User.ID != userID {
		t.Errorf("unexpected auth response: %+v", resp)
	}
}

func TestAuthHandler_Register_Conflict(t *testing.T) {
	svc := &mockAuthService{
		registerFunc: func(ctx context.Context, input domain.RegisterInput) (domain.AuthResult, error) {
			return domain.AuthResult{}, domain.ErrConflict
		},
	}
	r := setupAuthTestRouter(svc, newHandlerTestJWTManager())

	body, _ := json.Marshal(map[string]string{
		"name":     "Alice",
		"email":    "alice@example.com",
		"password": "password123",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/register", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", rr.Code)
	}
}

func TestAuthHandler_Register_ValidationError(t *testing.T) {
	r := setupAuthTestRouter(&mockAuthService{}, newHandlerTestJWTManager())

	body, _ := json.Marshal(map[string]string{
		"name":     "A",
		"email":    "not-an-email",
		"password": "short",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/register", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}

	var errResp apierror.ErrorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("failed to decode error: %v", err)
	}
	if errResp.Error.Status != apierror.StatusInvalidArgument || len(errResp.Error.Details) == 0 {
		t.Errorf("expected INVALID_ARGUMENT with details, got %+v", errResp)
	}
}

func TestAuthHandler_Login_Success(t *testing.T) {
	userID := uuid.New()
	svc := &mockAuthService{
		loginFunc: func(ctx context.Context, input domain.LoginInput) (domain.AuthResult, error) {
			return domain.AuthResult{
				AccessToken: "jwt-token",
				TokenType:   "Bearer",
				ExpiresIn:   3600,
				User:        domain.User{ID: userID, Name: "Alice", Email: input.Email},
			}, nil
		},
	}
	r := setupAuthTestRouter(svc, newHandlerTestJWTManager())

	body, _ := json.Marshal(map[string]string{
		"email":    "alice@example.com",
		"password": "password123",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestAuthHandler_Login_InvalidCredentials(t *testing.T) {
	svc := &mockAuthService{
		loginFunc: func(ctx context.Context, input domain.LoginInput) (domain.AuthResult, error) {
			return domain.AuthResult{}, domain.ErrInvalidCredentials
		},
	}
	r := setupAuthTestRouter(svc, newHandlerTestJWTManager())

	body, _ := json.Marshal(map[string]string{
		"email":    "alice@example.com",
		"password": "wrongpassword",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestAuthHandler_Logout_UnauthorizedWithoutToken(t *testing.T) {
	r := setupAuthTestRouter(&mockAuthService{}, newHandlerTestJWTManager())

	req, _ := http.NewRequest(http.MethodPost, "/api/v1/logout", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestAuthHandler_Logout_Success(t *testing.T) {
	mgr := newHandlerTestJWTManager()
	userID := uuid.New()
	token, _, err := mgr.GenerateToken(domain.User{ID: userID, Email: "alice@example.com"})
	if err != nil {
		t.Fatalf("unexpected token error: %v", err)
	}

	var loggedOutID uuid.UUID
	svc := &mockAuthService{
		logoutFunc: func(ctx context.Context, id uuid.UUID) error {
			loggedOutID = id
			return nil
		},
	}
	r := setupAuthTestRouter(svc, mgr)

	req, _ := http.NewRequest(http.MethodPost, "/api/v1/logout", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	if loggedOutID != userID {
		t.Errorf("expected logout for user %s, got %s", userID, loggedOutID)
	}
}
