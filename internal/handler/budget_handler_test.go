package handler

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type mockBudgetService struct {
	getFn    func(ctx context.Context, projectID uuid.UUID) (domain.ProjectUsage, error)
	createFn func(ctx context.Context, projectID uuid.UUID, input domain.BudgetLineInput) (domain.CategoryUsage, error)
	updateFn func(ctx context.Context, projectID, budgetID uuid.UUID, amount int64) (domain.CategoryUsage, error)
	deleteFn func(ctx context.Context, projectID, budgetID uuid.UUID) error
	upsertFn func(ctx context.Context, projectID uuid.UUID, lines []domain.BudgetLineInput) (domain.ProjectUsage, error)
}

func (m *mockBudgetService) GetProjectBudgets(ctx context.Context, projectID uuid.UUID) (domain.ProjectUsage, error) {
	return m.getFn(ctx, projectID)
}
func (m *mockBudgetService) CreateBudgetLine(ctx context.Context, projectID uuid.UUID, input domain.BudgetLineInput) (domain.CategoryUsage, error) {
	return m.createFn(ctx, projectID, input)
}
func (m *mockBudgetService) UpdateBudgetLine(ctx context.Context, projectID, budgetID uuid.UUID, amount int64) (domain.CategoryUsage, error) {
	return m.updateFn(ctx, projectID, budgetID, amount)
}
func (m *mockBudgetService) DeleteBudgetLine(ctx context.Context, projectID, budgetID uuid.UUID) error {
	return m.deleteFn(ctx, projectID, budgetID)
}
func (m *mockBudgetService) UpsertBudgetLines(ctx context.Context, projectID uuid.UUID, lines []domain.BudgetLineInput) (domain.ProjectUsage, error) {
	return m.upsertFn(ctx, projectID, lines)
}

func setupBudgetRouter(svc domain.BudgetService, authenticated bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	authMw := func(c *gin.Context) {
		if !authenticated {
			apierror.Unauthorized(c, "Unauthorized.")
			return
		}
		c.Next()
	}
	h := NewBudgetHandler(svc, discardLogger())
	h.RegisterRoutes(r.Group("/api/v1"), authMw)
	return r
}

func TestBudgetHandler_Endpoints(t *testing.T) {
	projID := uuid.New()
	catID := uuid.New()
	budgetID := uuid.New()

	svc := &mockBudgetService{
		getFn: func(ctx context.Context, id uuid.UUID) (domain.ProjectUsage, error) {
			return domain.ProjectUsage{Totals: domain.UsageTotals{Budget: 1000, BudgetStatus: domain.BudgetStatusAman}}, nil
		},
		createFn: func(ctx context.Context, id uuid.UUID, input domain.BudgetLineInput) (domain.CategoryUsage, error) {
			if input.BudgetAmount == 999 {
				return domain.CategoryUsage{}, fmt.Errorf("%w: inactive category", domain.ErrUnprocessable)
			}
			return domain.CategoryUsage{ID: budgetID, CategoryID: input.CategoryID, BudgetAmount: input.BudgetAmount}, nil
		},
		updateFn: func(ctx context.Context, pID, bID uuid.UUID, amount int64) (domain.CategoryUsage, error) {
			return domain.CategoryUsage{}, domain.ErrNotFound
		},
		deleteFn: func(ctx context.Context, pID, bID uuid.UUID) error {
			return fmt.Errorf("%w: transactions exist", domain.ErrConflict)
		},
	}

	unauth := setupBudgetRouter(svc, false)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+projID.String()+"/budgets", nil)
	rr := httptest.NewRecorder()
	unauth.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}

	r := setupBudgetRouter(svc, true)

	// GET -> 200
	req = httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+projID.String()+"/budgets", nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	// POST -> 201
	body := fmt.Sprintf(`{"category_id":%q,"budget_amount":5000}`, catID.String())
	req = httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projID.String()+"/budgets", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rr.Code, rr.Body.String())
	}

	// POST inactive category -> 422
	body = fmt.Sprintf(`{"category_id":%q,"budget_amount":999}`, catID.String())
	req = httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projID.String()+"/budgets", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", rr.Code)
	}

	// PATCH missing -> 404
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/projects/"+projID.String()+"/budgets/"+budgetID.String(), bytes.NewBufferString(`{"budget_amount":2000}`))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rr.Code)
	}

	// DELETE blocked -> 409
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/projects/"+projID.String()+"/budgets/"+budgetID.String(), nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", rr.Code)
	}
}
