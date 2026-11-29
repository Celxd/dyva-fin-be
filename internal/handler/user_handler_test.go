package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type mockUserService struct {
	getUserProfileFunc func(ctx context.Context, id uuid.UUID) (domain.User, error)
}

func (m *mockUserService) GetUserProfile(ctx context.Context, id uuid.UUID) (domain.User, error) {
	return m.getUserProfileFunc(ctx, id)
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestUserHandler_GetUserProfile_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)

	expectedID := uuid.New()
	mockSvc := &mockUserService{
		getUserProfileFunc: func(ctx context.Context, id uuid.UUID) (domain.User, error) {
			return domain.User{
				ID:    expectedID,
				Name:  "Test User",
				Email: "test@example.com",
			}, nil
		},
	}

	h := NewUserHandler(mockSvc, discardLogger())
	router := gin.New()
	apiV1 := router.Group("/api/v1")
	h.RegisterRoutes(apiV1)

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/users/"+expectedID.String(), nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var payload map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if payload["id"] != expectedID.String() || payload["name"] != "Test User" || payload["email"] != "test@example.com" {
		t.Errorf("unexpected camelCase user payload: %+v", payload)
	}
}

func TestUserHandler_GetUserProfile_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mockSvc := &mockUserService{
		getUserProfileFunc: func(ctx context.Context, id uuid.UUID) (domain.User, error) {
			return domain.User{}, domain.ErrNotFound
		},
	}

	h := NewUserHandler(mockSvc, discardLogger())
	router := gin.New()
	apiV1 := router.Group("/api/v1")
	h.RegisterRoutes(apiV1)

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/users/"+uuid.New().String(), nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", rr.Code)
	}

	var errResp apierror.ErrorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if errResp.Error.Code != http.StatusNotFound || errResp.Error.Status != apierror.StatusNotFound {
		t.Errorf("unexpected error envelope: %+v", errResp)
	}
}

func TestUserHandler_GetUserProfile_InvalidUUID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	h := NewUserHandler(&mockUserService{}, discardLogger())
	router := gin.New()
	apiV1 := router.Group("/api/v1")
	h.RegisterRoutes(apiV1)

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/users/invalid-uuid", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rr.Code)
	}

	var errResp apierror.ErrorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if errResp.Error.Status != apierror.StatusInvalidArgument || len(errResp.Error.Details) == 0 {
		t.Errorf("expected INVALID_ARGUMENT with fieldViolations, got %+v", errResp)
	}
}

func TestUserHandler_GetUserProfile_InternalError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mockSvc := &mockUserService{
		getUserProfileFunc: func(ctx context.Context, id uuid.UUID) (domain.User, error) {
			return domain.User{}, errors.New("connection refused")
		},
	}

	h := NewUserHandler(mockSvc, discardLogger())
	router := gin.New()
	apiV1 := router.Group("/api/v1")
	h.RegisterRoutes(apiV1)

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/users/"+uuid.New().String(), nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", rr.Code)
	}

	var errResp apierror.ErrorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if errResp.Error.Code != http.StatusInternalServerError || errResp.Error.Status != apierror.StatusInternal {
		t.Errorf("unexpected error envelope: %+v", errResp)
	}
}
