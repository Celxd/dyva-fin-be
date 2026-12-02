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

type mockProjectService struct {
	listFn   func(ctx context.Context, filter domain.ProjectFilter) ([]domain.Project, int, error)
	getFn    func(ctx context.Context, id uuid.UUID) (domain.Project, error)
	createFn func(ctx context.Context, input domain.CreateProjectInput) (domain.Project, error)
	updateFn func(ctx context.Context, id uuid.UUID, input domain.UpdateProjectInput) (domain.Project, error)
	deleteFn func(ctx context.Context, id uuid.UUID) error
}

func (m *mockProjectService) ListProjects(ctx context.Context, f domain.ProjectFilter) ([]domain.Project, int, error) {
	return m.listFn(ctx, f)
}
func (m *mockProjectService) GetProject(ctx context.Context, id uuid.UUID) (domain.Project, error) {
	return m.getFn(ctx, id)
}
func (m *mockProjectService) CreateProject(ctx context.Context, in domain.CreateProjectInput) (domain.Project, error) {
	return m.createFn(ctx, in)
}
func (m *mockProjectService) UpdateProject(ctx context.Context, id uuid.UUID, in domain.UpdateProjectInput) (domain.Project, error) {
	return m.updateFn(ctx, id, in)
}
func (m *mockProjectService) DeleteProject(ctx context.Context, id uuid.UUID) error {
	return m.deleteFn(ctx, id)
}

func setupProjectRouter(svc domain.ProjectService, authenticated bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	authMw := func(c *gin.Context) {
		if !authenticated {
			apierror.Unauthorized(c, "Unauthorized.")
			return
		}
		c.Next()
	}
	h := NewProjectHandler(svc, discardLogger())
	h.RegisterRoutes(r.Group("/api/v1"), authMw)
	return r
}

func TestProjectHandler_CRUDAndErrors(t *testing.T) {
	projID := uuid.New()
	clientID := uuid.New()

	svc := &mockProjectService{
		listFn: func(ctx context.Context, f domain.ProjectFilter) ([]domain.Project, int, error) {
			return []domain.Project{{ProjectID: projID, ClientID: clientID, Name: "Event"}}, 1, nil
		},
		getFn: func(ctx context.Context, id uuid.UUID) (domain.Project, error) {
			return domain.Project{}, domain.ErrNotFound
		},
		createFn: func(ctx context.Context, in domain.CreateProjectInput) (domain.Project, error) {
			if in.Code != nil && *in.Code == "DUP" {
				return domain.Project{}, fmt.Errorf("%w: duplicate code", domain.ErrConflict)
			}
			return domain.Project{ProjectID: projID, ClientID: in.ClientID, Name: in.Name, ContractAmount: in.ContractAmount}, nil
		},
		deleteFn: func(ctx context.Context, id uuid.UUID) error {
			return fmt.Errorf("%w: has 1 termin(s)", domain.ErrConflict)
		},
	}

	r := setupProjectRouter(svc, true)

	// List
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var listResp PaginatedResponse[domain.Project]
	if err := json.Unmarshal(rr.Body.Bytes(), &listResp); err != nil || listResp.Total != 1 {
		t.Fatalf("unexpected list response: %+v", listResp)
	}

	// Create duplicate code -> 409
	body := fmt.Sprintf(`{"client_id":%q,"code":"DUP","name":"Proj","contract_amount":1000}`, clientID.String())
	req = httptest.NewRequest(http.MethodPost, "/api/v1/projects", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rr.Code, rr.Body.String())
	}

	// Delete blocked -> 409
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/projects/"+projID.String(), nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", rr.Code)
	}

	// Get missing -> 404
	req = httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+projID.String(), nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rr.Code)
	}
}
