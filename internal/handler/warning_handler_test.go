package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type mockWarningService struct {
	listFn       func(ctx context.Context, filter service.WarningFilter) ([]domain.BudgetLineUsage, int, error)
	summaryFn    func(ctx context.Context, filter service.WarningFilter) (service.WarningSummaryResponse, error)
	thresholdsFn func() config.BudgetThresholdConfig
}

func (m *mockWarningService) ListWarnings(ctx context.Context, filter service.WarningFilter) ([]domain.BudgetLineUsage, int, error) {
	return m.listFn(ctx, filter)
}
func (m *mockWarningService) GetSummary(ctx context.Context, filter service.WarningFilter) (service.WarningSummaryResponse, error) {
	return m.summaryFn(ctx, filter)
}
func (m *mockWarningService) GetThresholds() config.BudgetThresholdConfig {
	return m.thresholdsFn()
}

func setupWarningRouter(svc service.WarningService, authenticated bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	authMw := func(c *gin.Context) {
		if !authenticated {
			apierror.Unauthorized(c, "Unauthorized.")
			return
		}
		c.Next()
	}
	h := NewWarningHandler(svc, discardLogger())
	h.RegisterRoutes(r.Group("/api/v1"), authMw)
	return r
}

func TestWarningHandler_Endpoints(t *testing.T) {
	svc := &mockWarningService{
		listFn: func(ctx context.Context, filter service.WarningFilter) ([]domain.BudgetLineUsage, int, error) {
			return []domain.BudgetLineUsage{{ProjectID: uuid.New(), Level: domain.BudgetStatusKritis}}, 1, nil
		},
		summaryFn: func(ctx context.Context, filter service.WarningFilter) (service.WarningSummaryResponse, error) {
			return service.WarningSummaryResponse{Total: 1, ByLevel: map[string]int{"kritis": 1}}, nil
		},
		thresholdsFn: func() config.BudgetThresholdConfig {
			return config.BudgetThresholdConfig{Waspada: 70, Kritis: 90, Melebihi: 100}
		},
	}

	unauth := setupWarningRouter(svc, false)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/warnings", nil)
	rr := httptest.NewRecorder()
	unauth.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}

	r := setupWarningRouter(svc, true)

	// List -> 200
	req = httptest.NewRequest(http.MethodGet, "/api/v1/warnings?level=kritis,melebihi", nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	// Invalid level -> 400
	req = httptest.NewRequest(http.MethodGet, "/api/v1/warnings?level=aman", nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}

	// Summary -> 200
	req = httptest.NewRequest(http.MethodGet, "/api/v1/warnings/summary", nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	// Thresholds -> 200
	req = httptest.NewRequest(http.MethodGet, "/api/v1/warnings/thresholds", nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var thr config.BudgetThresholdConfig
	if err := json.Unmarshal(rr.Body.Bytes(), &thr); err != nil || thr.Waspada != 70 || thr.Kritis != 90 || thr.Melebihi != 100 {
		t.Fatalf("unexpected thresholds response: %+v", thr)
	}
}
