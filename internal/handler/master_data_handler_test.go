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

type mockMasterDataService struct {
	listCategoriesFn func(ctx context.Context, filter domain.CategoryFilter) ([]domain.Category, int, error)
	getCategoryFn    func(ctx context.Context, id uuid.UUID) (domain.Category, error)
	createCategoryFn func(ctx context.Context, input domain.CreateCategoryInput) (domain.Category, error)
	updateCategoryFn func(ctx context.Context, id uuid.UUID, input domain.UpdateCategoryInput) (domain.Category, error)
	listVendorsFn    func(ctx context.Context, filter domain.VendorFilter) ([]domain.Vendor, int, error)
	getVendorFn      func(ctx context.Context, id uuid.UUID) (domain.Vendor, error)
	createVendorFn   func(ctx context.Context, input domain.CreateVendorInput) (domain.Vendor, error)
	updateVendorFn   func(ctx context.Context, id uuid.UUID, input domain.UpdateVendorInput) (domain.Vendor, error)
	deleteVendorFn   func(ctx context.Context, id uuid.UUID) error
	listClientsFn    func(ctx context.Context, filter domain.ClientFilter) ([]domain.Client, int, error)
	getClientFn      func(ctx context.Context, id uuid.UUID) (domain.Client, error)
	createClientFn   func(ctx context.Context, input domain.CreateClientInput) (domain.Client, error)
	updateClientFn   func(ctx context.Context, id uuid.UUID, input domain.UpdateClientInput) (domain.Client, error)
	deleteClientFn   func(ctx context.Context, id uuid.UUID) error
}

func (m *mockMasterDataService) ListCategories(ctx context.Context, f domain.CategoryFilter) ([]domain.Category, int, error) {
	return m.listCategoriesFn(ctx, f)
}
func (m *mockMasterDataService) GetCategory(ctx context.Context, id uuid.UUID) (domain.Category, error) {
	return m.getCategoryFn(ctx, id)
}
func (m *mockMasterDataService) CreateCategory(ctx context.Context, in domain.CreateCategoryInput) (domain.Category, error) {
	return m.createCategoryFn(ctx, in)
}
func (m *mockMasterDataService) UpdateCategory(ctx context.Context, id uuid.UUID, in domain.UpdateCategoryInput) (domain.Category, error) {
	return m.updateCategoryFn(ctx, id, in)
}
func (m *mockMasterDataService) ListVendors(ctx context.Context, f domain.VendorFilter) ([]domain.Vendor, int, error) {
	return m.listVendorsFn(ctx, f)
}
func (m *mockMasterDataService) GetVendor(ctx context.Context, id uuid.UUID) (domain.Vendor, error) {
	return m.getVendorFn(ctx, id)
}
func (m *mockMasterDataService) CreateVendor(ctx context.Context, in domain.CreateVendorInput) (domain.Vendor, error) {
	return m.createVendorFn(ctx, in)
}
func (m *mockMasterDataService) UpdateVendor(ctx context.Context, id uuid.UUID, in domain.UpdateVendorInput) (domain.Vendor, error) {
	return m.updateVendorFn(ctx, id, in)
}
func (m *mockMasterDataService) DeleteVendor(ctx context.Context, id uuid.UUID) error {
	return m.deleteVendorFn(ctx, id)
}
func (m *mockMasterDataService) ListClients(ctx context.Context, f domain.ClientFilter) ([]domain.Client, int, error) {
	return m.listClientsFn(ctx, f)
}
func (m *mockMasterDataService) GetClient(ctx context.Context, id uuid.UUID) (domain.Client, error) {
	return m.getClientFn(ctx, id)
}
func (m *mockMasterDataService) CreateClient(ctx context.Context, in domain.CreateClientInput) (domain.Client, error) {
	return m.createClientFn(ctx, in)
}
func (m *mockMasterDataService) UpdateClient(ctx context.Context, id uuid.UUID, in domain.UpdateClientInput) (domain.Client, error) {
	return m.updateClientFn(ctx, id, in)
}
func (m *mockMasterDataService) DeleteClient(ctx context.Context, id uuid.UUID) error {
	return m.deleteClientFn(ctx, id)
}

func setupMasterDataRouter(svc domain.MasterDataService, authenticated bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	authMw := func(c *gin.Context) {
		if !authenticated {
			apierror.Unauthorized(c, "Unauthorized.")
			return
		}
		c.Next()
	}
	h := NewMasterDataHandler(svc, discardLogger())
	h.RegisterRoutes(r.Group("/api/v1"), authMw)
	return r
}

func TestMasterDataHandler_Unauthenticated(t *testing.T) {
	r := setupMasterDataRouter(&mockMasterDataService{}, false)
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/categories"},
		{http.MethodPost, "/api/v1/vendors"},
		{http.MethodDelete, "/api/v1/clients/" + uuid.New().String()},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s: expected 401, got %d", tc.method, tc.path, rr.Code)
		}
	}
}

func TestMasterDataHandler_CategoriesCRUD(t *testing.T) {
	catID := uuid.New()
	svc := &mockMasterDataService{
		listCategoriesFn: func(ctx context.Context, f domain.CategoryFilter) ([]domain.Category, int, error) {
			return []domain.Category{{CategoryID: catID, Name: "Venue", IsActive: true}}, 1, nil
		},
		createCategoryFn: func(ctx context.Context, in domain.CreateCategoryInput) (domain.Category, error) {
			if in.Name == "Dup" {
				return domain.Category{}, fmt.Errorf("%w: duplicate", domain.ErrConflict)
			}
			return domain.Category{CategoryID: catID, Name: in.Name, IsActive: true}, nil
		},
		getCategoryFn: func(ctx context.Context, id uuid.UUID) (domain.Category, error) {
			return domain.Category{}, domain.ErrNotFound
		},
	}

	r := setupMasterDataRouter(svc, true)

	// List
	req := httptest.NewRequest(http.MethodGet, "/api/v1/categories?active=true", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var listResp PaginatedResponse[domain.Category]
	if err := json.Unmarshal(rr.Body.Bytes(), &listResp); err != nil || listResp.Total != 1 {
		t.Fatalf("unexpected list response: %+v, err=%v", listResp, err)
	}

	// Duplicate 409
	req = httptest.NewRequest(http.MethodPost, "/api/v1/categories", bytes.NewBufferString(`{"name":"Dup"}`))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", rr.Code)
	}

	// Validation error 400
	req = httptest.NewRequest(http.MethodPost, "/api/v1/categories", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}

	// Not found 404
	req = httptest.NewRequest(http.MethodGet, "/api/v1/categories/"+uuid.New().String(), nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rr.Code)
	}
}

func TestMasterDataHandler_VendorAndClientDeleteConflict(t *testing.T) {
	svc := &mockMasterDataService{
		deleteVendorFn: func(ctx context.Context, id uuid.UUID) error {
			return fmt.Errorf("%w: referenced", domain.ErrConflict)
		},
		deleteClientFn: func(ctx context.Context, id uuid.UUID) error {
			return nil
		},
	}
	r := setupMasterDataRouter(svc, true)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/vendors/"+uuid.New().String(), nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", rr.Code)
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/v1/clients/"+uuid.New().String(), nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rr.Code)
	}
}
