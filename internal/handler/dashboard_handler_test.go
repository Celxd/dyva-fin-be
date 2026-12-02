package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type mockDashboardService struct {
	summaryFn  func(ctx context.Context, clientID *uuid.UUID, projectStatus *string) (service.DashboardSummaryResponse, error)
	projectsFn func(ctx context.Context, filter service.DashboardProjectsFilter) ([]domain.ProjectUsageSummary, int, error)
	breakdownFn func(ctx context.Context, projectID uuid.UUID) (service.ProjectBudgetSummaryResponse, error)
}

func (m *mockDashboardService) GetSummary(ctx context.Context, clientID *uuid.UUID, projectStatus *string) (service.DashboardSummaryResponse, error) {
	return m.summaryFn(ctx, clientID, projectStatus)
}
func (m *mockDashboardService) ListProjects(ctx context.Context, filter service.DashboardProjectsFilter) ([]domain.ProjectUsageSummary, int, error) {
	return m.projectsFn(ctx, filter)
}
func (m *mockDashboardService) GetProjectBudgetSummary(ctx context.Context, projectID uuid.UUID) (service.ProjectBudgetSummaryResponse, error) {
	return m.breakdownFn(ctx, projectID)
}

func setupDashboardRouter(svc service.DashboardService, authenticated bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	authMw := func(c *gin.Context) {
		if !authenticated {
			apierror.Unauthorized(c, "Unauthorized.")
			return
		}
		c.Next()
	}
	h := NewDashboardHandler(svc, discardLogger())
	h.RegisterRoutes(r.Group("/api/v1"), authMw)
	return r
}

func TestDashboardHandler_Endpoints(t *testing.T) {
	projID := uuid.New()
	svc := &mockDashboardService{
		summaryFn: func(ctx context.Context, clientID *uuid.UUID, projectStatus *string) (service.DashboardSummaryResponse, error) {
			return service.DashboardSummaryResponse{ProjectsCount: 2, ProjectsWithBudget: 1}, nil
		},
		projectsFn: func(ctx context.Context, filter service.DashboardProjectsFilter) ([]domain.ProjectUsageSummary, int, error) {
			return []domain.ProjectUsageSummary{{ProjectID: projID, Name: "Event", BudgetStatus: domain.BudgetStatusAman}}, 1, nil
		},
		breakdownFn: func(ctx context.Context, id uuid.UUID) (service.ProjectBudgetSummaryResponse, error) {
			return service.ProjectBudgetSummaryResponse{}, domain.ErrNotFound
		},
	}

	unauth := setupDashboardRouter(svc, false)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/summary", nil)
	rr := httptest.NewRecorder()
	unauth.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}

	r := setupDashboardRouter(svc, true)

	// Summary -> 200
	req = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/summary", nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	// Projects -> 200
	req = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/projects?sort=percentage_desc", nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var listResp PaginatedResponse[domain.ProjectUsageSummary]
	if err := json.Unmarshal(rr.Body.Bytes(), &listResp); err != nil || listResp.Total != 1 {
		t.Fatalf("unexpected dashboard projects response: %+v, err=%v", listResp, err)
	}

	// Invalid sort -> 400
	req = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/projects?sort=invalid", nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}

	// Missing project breakdown -> 404
	req = httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+projID.String()+"/budget-summary", nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rr.Code)
	}
}
