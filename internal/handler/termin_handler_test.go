package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type mockTerminService struct {
	listByProjectFn func(ctx context.Context, projectID uuid.UUID) ([]domain.Termin, error)
	getByIDFn       func(ctx context.Context, id uuid.UUID) (domain.Termin, error)
	createFn        func(ctx context.Context, input domain.CreateTerminInput) (domain.Termin, error)
	updateFn        func(ctx context.Context, id uuid.UUID, input domain.UpdateTerminInput) (domain.Termin, error)
}

func (m *mockTerminService) ListByProject(ctx context.Context, projectID uuid.UUID) ([]domain.Termin, error) {
	return m.listByProjectFn(ctx, projectID)
}
func (m *mockTerminService) GetByID(ctx context.Context, id uuid.UUID) (domain.Termin, error) {
	return m.getByIDFn(ctx, id)
}
func (m *mockTerminService) Create(ctx context.Context, input domain.CreateTerminInput) (domain.Termin, error) {
	return m.createFn(ctx, input)
}
func (m *mockTerminService) Update(ctx context.Context, id uuid.UUID, input domain.UpdateTerminInput) (domain.Termin, error) {
	return m.updateFn(ctx, id, input)
}

func setupTerminRouter(svc domain.TerminService, authenticated bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	authMw := func(c *gin.Context) {
		if !authenticated {
			apierror.Unauthorized(c, "Unauthorized.")
			return
		}
		c.Next()
	}
	h := NewTerminHandler(svc, discardLogger())
	h.RegisterRoutes(r.Group("/api/v1"), authMw)
	return r
}

func TestTerminHandler_Endpoints(t *testing.T) {
	projID := uuid.New()
	terminID := uuid.New()

	svc := &mockTerminService{
		listByProjectFn: func(ctx context.Context, id uuid.UUID) ([]domain.Termin, error) {
			return []domain.Termin{{TerminID: terminID, ProjectID: id, Amount: 1000, PaymentStatus: domain.TerminStatusUnpaid}}, nil
		},
		getByIDFn: func(ctx context.Context, id uuid.UUID) (domain.Termin, error) {
			return domain.Termin{}, domain.ErrNotFound
		},
		createFn: func(ctx context.Context, input domain.CreateTerminInput) (domain.Termin, error) {
			if input.SequenceNo != nil && *input.SequenceNo == 99 {
				return domain.Termin{}, fmt.Errorf("%w: duplicate sequence", domain.ErrConflict)
			}
			return domain.Termin{TerminID: terminID, ProjectID: input.ProjectID, Amount: input.Amount}, nil
		},
		updateFn: func(ctx context.Context, id uuid.UUID, input domain.UpdateTerminInput) (domain.Termin, error) {
			return domain.Termin{}, fmt.Errorf("%w: cannot cancel", domain.ErrUnprocessable)
		},
	}

	// Unauthenticated -> 401
	unauth := setupTerminRouter(svc, false)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+projID.String()+"/termins", nil)
	rr := httptest.NewRecorder()
	unauth.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}

	r := setupTerminRouter(svc, true)

	// List -> 200
	req = httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+projID.String()+"/termins", nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var list []domain.Termin
	if err := json.Unmarshal(rr.Body.Bytes(), &list); err != nil || len(list) != 1 {
		t.Fatalf("unexpected termin list: %+v, err=%v", list, err)
	}

	// Create -> 201
	req = httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projID.String()+"/termins", bytes.NewBufferString(`{"amount":500000,"due_date":"2026-12-20"}`))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rr.Code, rr.Body.String())
	}

	// Create duplicate sequence -> 409
	req = httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projID.String()+"/termins", bytes.NewBufferString(`{"sequence_no":99,"amount":500000,"due_date":"2026-12-20"}`))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", rr.Code)
	}

	// Create validation error -> 400
	req = httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projID.String()+"/termins", bytes.NewBufferString(`{"amount":0,"due_date":"2026-12-20"}`))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}

	// Get missing -> 404
	req = httptest.NewRequest(http.MethodGet, "/api/v1/termins/"+terminID.String(), nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rr.Code)
	}

	// Patch rule violation -> 422
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/termins/"+terminID.String(), bytes.NewBufferString(`{"is_cancelled":true}`))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", rr.Code)
	}
}
